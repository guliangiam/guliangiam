#!/usr/bin/env python3
"""OpenAPI operation coverage for the HTTP E2E run.

Reads the request log produced by ``api-e2e.mjs`` and reports which operations
declared in ``openapi/openapi.yaml`` were exercised. Coverage is measured on the
operation (method + path template), independent of the status code: a case that
proves the 403 path still exercises that operation.

Usage:
  python3 tests/e2e/http/openapi-coverage.py \
      --results .trae/documents/2026-12-20-http-e2e/http-e2e-results.json \
      --out .trae/documents/2026-12-20-http-e2e/openapi-coverage.json
"""

from __future__ import annotations

import argparse
import json
import re
from collections import defaultdict
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[3]
SPEC = ROOT / "openapi" / "openapi.yaml"


def load_operations(spec_path: Path) -> list[dict]:
    spec = yaml.safe_load(spec_path.read_text(encoding="utf-8"))
    operations = []
    for path, item in (spec.get("paths") or {}).items():
        for method, operation in item.items():
            if method.lower() not in {"get", "post", "put", "patch", "delete", "head", "options"}:
                continue
            operations.append(
                {
                    "method": method.upper(),
                    "path": path,
                    "operationId": (operation or {}).get("operationId") or "",
                    "tags": (operation or {}).get("tags") or [],
                    "regex": template_to_regex(path),
                }
            )
    return operations


def template_to_regex(path: str) -> re.Pattern[str]:
    pieces = re.split(r"(\{[^}]+\})", path)
    pattern = "".join("[^/]+" if piece.startswith("{") else re.escape(piece) for piece in pieces)
    return re.compile(f"^{pattern}$")


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--results",
        required=True,
        action="append",
        help="results JSON; repeat the flag to merge several runs",
    )
    parser.add_argument("--out", required=True)
    args = parser.parse_args()

    calls: list[dict] = []
    runs: list[str] = []
    for path in args.results:
        payload = json.loads(Path(path).read_text(encoding="utf-8"))
        calls.extend(payload.get("calls") or [])
        runs.append(payload.get("runId") or path)
    operations = load_operations(SPEC)

    covered: dict[tuple[str, str], dict] = {}
    for call in calls:
        for operation in operations:
            if operation["method"] != call["method"]:
                continue
            if not operation["regex"].match(call["path"]):
                continue
            key = (operation["method"], operation["path"])
            entry = covered.setdefault(
                key,
                {
                    "method": operation["method"],
                    "path": operation["path"],
                    "operationId": operation["operationId"],
                    "tags": operation["tags"],
                    "hits": 0,
                    "statuses": set(),
                },
            )
            entry["hits"] += 1
            entry["statuses"].add(call["status"])
            break

    by_tag = defaultdict(lambda: {"total": 0, "covered": 0})
    for operation in operations:
        tags = operation["tags"] or ["(untagged)"]
        key = (operation["method"], operation["path"])
        for tag in tags:
            by_tag[tag]["total"] += 1
            if key in covered:
                by_tag[tag]["covered"] += 1

    uncovered = [
        {"method": o["method"], "path": o["path"], "operationId": o["operationId"], "tags": o["tags"]}
        for o in operations
        if (o["method"], o["path"]) not in covered
    ]

    report = {
        "spec": str(SPEC.relative_to(ROOT)),
        "totalOperations": len(operations),
        "coveredOperations": len(covered),
        "coveragePercent": round(len(covered) / len(operations) * 100, 2) if operations else 0.0,
        "operationsInRun": len(calls),
        "runs": runs,
        "byTag": {
            tag: {
                "total": value["total"],
                "covered": value["covered"],
                "percent": round(value["covered"] / value["total"] * 100, 2) if value["total"] else 0.0,
            }
            for tag, value in sorted(by_tag.items())
        },
        "covered": [
            {
                "method": entry["method"],
                "path": entry["path"],
                "operationId": entry["operationId"],
                "hits": entry["hits"],
                "statuses": sorted(entry["statuses"]),
            }
            for entry in sorted(covered.values(), key=lambda row: (row["path"], row["method"]))
        ],
        "uncovered": sorted(uncovered, key=lambda row: (row["path"], row["method"])),
    }

    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)
    out_path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    print(
        f"OpenAPI operation 覆盖率：{report['coveredOperations']}/{report['totalOperations']}"
        f" = {report['coveragePercent']}%（本次请求 {report['operationsInRun']} 次）"
    )
    print(f"报告写入 {out_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

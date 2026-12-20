#!/usr/bin/env python3
"""Build a JSON manifest of OpenAPI operations for the surface sweep.

The sweep (``coverage-sweep.mjs``) needs, per operation: method, path template,
path parameters and a minimal request body template. Generating that here keeps
the YAML/$ref handling in one place instead of re-implementing it in JS.

Usage:
  python3 tests/e2e/http/build-operation-manifest.py --out /tmp/ops.json
"""

from __future__ import annotations

import argparse
import json
import uuid
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[3]
SPEC = ROOT / "openapi" / "openapi.yaml"

METHODS = {"get", "post", "put", "patch", "delete", "head", "options"}
SKIP_BODY = {"HEAD", "GET", "DELETE"}


def sample_scalar(name: str, schema: dict, run_id: str):
    enum = schema.get("enum")
    if enum:
        return enum[0]
    kind = schema.get("type")
    fmt = schema.get("format") or ""
    if kind == "string":
        fmt_any = schema.get("format") or ""
        if fmt_any == "uuid" or name.lower().endswith("id"):
            return str(uuid.uuid4())
        if fmt_any == "date-time":
            return "2026-01-01T00:00:00Z"
        if fmt_any == "date":
            return "2026-01-01"
        if fmt_any == "email" or "email" in name.lower():
            return "sweep@example.com"
        if "url" in name.lower() or "uri" in name.lower():
            return "https://example.com/hook"
        if "password" in name.lower():
            return "Sweep@2026!pass"
        if "slug" in name.lower():
            return run_id
        if "phone" in name.lower() or "mobile" in name.lower():
            return "+8613800000000"
        return f"e2e-{run_id}"
    if kind == "integer":
        return schema.get("minimum", 1)
    if kind == "number":
        return schema.get("minimum", 1)
    if kind == "boolean":
        return False
    if kind == "array":
        return []
    return None


def resolve(schema: dict, components: dict) -> dict:
    seen = 0
    while isinstance(schema, dict) and "$ref" in schema and seen < 8:
        name = schema["$ref"].split("/")[-1]
        schema = (components.get(name) or {})
        seen += 1
    return schema or {}


def build_body(schema: dict, components: dict, run_id: str, depth: int = 0):
    schema = resolve(schema, components)
    if depth > 4 or not schema:
        return None
    kind = schema.get("type")
    if kind == "object" or "properties" in schema:
        required = schema.get("required") or []
        props = schema.get("properties") or {}
        if not required:
            # Prefer a couple of known names so create endpoints still validate.
            required = [key for key in ("name", "displayName") if key in props][:1]
        body = {}
        for key in required:
            value = build_body(props.get(key) or {}, components, run_id, depth + 1)
            body[key] = value if value is not None else sample_scalar(key, props.get(key) or {}, run_id)
        return body
    if kind == "array":
        return []
    return sample_scalar("", schema, run_id)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", required=True)
    parser.add_argument("--run-id", default="sweep")
    args = parser.parse_args()

    spec = yaml.safe_load(SPEC.read_text(encoding="utf-8"))
    components = (spec.get("components") or {}).get("schemas") or {}
    operations = []
    for path, item in (spec.get("paths") or {}).items():
        shared_params = []
        for method, operation in item.items():
            if method.lower() not in METHODS:
                continue
            operation = operation or {}
            params = []
            query_params = []
            for param in (item.get("parameters") or []) + (operation.get("parameters") or []):
                param = resolve(param, components)
                if param.get("in") == "path":
                    params.append(
                        {
                            "name": param.get("name"),
                            "schema": resolve(param.get("schema") or {}, components),
                        }
                    )
                elif param.get("in") == "query":
                    query_params.append(param.get("name"))
            body = None
            if method.upper() not in SKIP_BODY:
                request_body = operation.get("requestBody") or {}
                content = (request_body.get("content") or {}).get("application/json") or {}
                if content.get("schema"):
                    body = build_body(content["schema"], components, args.run_id)
            operations.append(
                {
                    "method": method.upper(),
                    "path": path,
                    "operationId": operation.get("operationId") or "",
                    "tags": operation.get("tags") or [],
                    "pathParams": params,
                    "body": body,
                }
            )
    out = Path(args.out)
    out.write_text(json.dumps(operations, ensure_ascii=False, indent=1), encoding="utf-8")
    print(f"{len(operations)} operations -> {out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

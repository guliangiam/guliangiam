#!/usr/bin/env python3
"""Inventory forms, actions, help and placeholder copy across the console.

This is deliberately an evidence inventory, not a blanket correctness gate.
Regex counts locate review units; they do not prove that a dynamic handler is
broken.  The JSON/Markdown outputs are used to ensure every page module and
every candidate is classified during a full interaction review.

Usage:
  python3 scripts/audit_frontend_interactions.py \
    --json .trae/documents/2026-12-06-ui-inventory.json \
    --markdown .trae/documents/2026-12-06-ui-inventory.md
"""

from __future__ import annotations

import argparse
import json
import re
from collections import Counter
from pathlib import Path
from typing import Any

from frontend_common import ROOT, parse_router, resolve_module

WEB_SRC = ROOT / "web/src"
LOCALES = WEB_SRC / "shared/i18n/locales"

UNFINISHED_RE = re.compile(
    # Code variables commonly use lowercase `todo`; only uppercase workflow
    # markers are candidates after comments have been stripped.
    r"\bTODO\b|\bFIXME\b|\bTBD\b|"
    r"(?i:lorem\s+ipsum|placeholder\s+text)|"
    r"待补充|待完善|敬请期待|暂未实现|示例文本"
)
EMPTY_HANDLER_RE = re.compile(
    r"(?:on(?:Click|Finish|Submit|Change|Ok|Confirm|PressEnter)\s*=\s*"
    r"(?:\{\s*\(\s*\)\s*=>\s*\{\s*\}\s*\}"
    r'|\{\s*\(\s*\)\s*=>\s*undefined\s*\}'
    r'|"\s*"))'
)
# Preview surfaces and read-only subtables intentionally accept no-op handlers.
# These are reviewed file-level exemptions, not global suppression: any other
# empty handler in the same file is still reported.
EMPTY_HANDLER_EXEMPTIONS: dict[str, set[int]] = {
    "web/src/pages/applications/SignupPreviewFrame.tsx": {137},
    "web/src/pages/applications/tabs/LoginPreviewPanel.tsx": {509},
    "web/src/pages/roles/RoleDetailPage.tsx": {156, 169, 185},
}
STATIC_PLACEHOLDER_RE = re.compile(r"\bplaceholder\s*=\s*\"([^\"]*)\"")
I18N_PLACEHOLDER_RE = re.compile(
    r"\bplaceholder\s*=\s*\{\s*(?:t|tc|tr)\(\s*[\"']([^\"']+)[\"']"
)
HELP_COMPONENT_RE = re.compile(r"<(?:HelpTip|HelpLabel|FieldHelp)\b")
BUTTON_RE = re.compile(r"<Button\b")
FORM_ITEM_RE = re.compile(r"<Form\.Item\b")
TOOLTIP_RE = re.compile(r"<Tooltip\b")
MUTATION_RE = re.compile(r"use(?:Mutation|Update|Create|Delete|Remove)")
ON_FINISH_RE = re.compile(r"\bonFinish\s*=")
QUERY_INVALIDATION_RE = re.compile(r"invalidateQueries|setQueryData|refetch\(")


def strip_comments(source: str) -> str:
    # Good enough for marker scans: avoid reporting TODO words in comments.
    # Preserve newlines so every reported line number still matches the file.
    source = re.sub(
        r"/\*.*?\*/",
        lambda match: "\n" * match.group(0).count("\n"),
        source,
        flags=re.DOTALL,
    )
    return re.sub(r"//[^\n]*", "", source)


def load_i18n() -> dict[str, Any]:
    bundles: dict[str, Any] = {}
    for lang_dir in LOCALES.iterdir():
        if not lang_dir.is_dir():
            continue
        merged: dict[str, Any] = {}
        for path in sorted(lang_dir.glob("*.json")):
            try:
                value = json.loads(path.read_text(encoding="utf-8"))
            except json.JSONDecodeError:
                continue
            if isinstance(value, dict):
                merged.update(value)
        bundles[lang_dir.name] = merged
    return bundles


def dotted(value: dict[str, Any], key: str) -> Any:
    current: Any = value
    for part in key.split("."):
        if not isinstance(current, dict) or part not in current:
            return None
        current = current[part]
    return current


def route_map() -> dict[str, list[str]]:
    routes, lazy_imports, static_imports, _ = parse_router()
    result: dict[str, list[str]] = {}
    for path, component in routes.items():
        spec = lazy_imports.get(component) or static_imports.get(component)
        if not spec:
            continue
        module = resolve_module(spec)
        if module is None:
            continue
        rel = module.relative_to(ROOT).as_posix()
        result.setdefault(rel, []).append(path)
    return result


def classify_placeholder(value: str) -> str:
    if UNFINISHED_RE.search(value):
        return "unfinished"
    if not value.strip():
        return "empty"
    if re.search(r"https?://|example\.com|e\.g\.|例如|示例[:：]|^[A-Z0-9_]+$", value, re.I):
        return "format-example"
    return "field-guidance"


def scan_file(path: Path, routes: list[str], i18n: dict[str, Any]) -> dict[str, Any]:
    raw = path.read_text(encoding="utf-8")
    source = strip_comments(raw)
    rel = path.relative_to(ROOT).as_posix()
    placeholders: list[dict[str, Any]] = []
    for line_no, line in enumerate(raw.splitlines(), 1):
        for match in STATIC_PLACEHOLDER_RE.finditer(line):
            value = match.group(1)
            placeholders.append(
                {
                    "line": line_no,
                    "kind": "literal",
                    "value": value,
                    "classification": classify_placeholder(value),
                }
            )
        for match in I18N_PLACEHOLDER_RE.finditer(line):
            key = match.group(1)
            zh = dotted(i18n.get("zh-CN", {}), key)
            en = dotted(i18n.get("en", {}), key)
            combined = " ".join(str(v) for v in (zh, en) if isinstance(v, str))
            placeholders.append(
                {
                    "line": line_no,
                    "kind": "i18n",
                    "key": key,
                    "zhCN": zh,
                    "en": en,
                    "classification": classify_placeholder(combined or key),
                }
            )
    markers = []
    for line_no, line in enumerate(source.splitlines(), 1):
        if UNFINISHED_RE.search(line):
            markers.append({"line": line_no, "text": line.strip()[:220]})
    empty_handlers = [
        line_no
        for line_no, line in enumerate(source.splitlines(), 1)
        if EMPTY_HANDLER_RE.search(line)
        and line_no not in EMPTY_HANDLER_EXEMPTIONS.get(rel, set())
    ]
    reviewed_empty_handlers = sorted(
        line_no
        for line_no in EMPTY_HANDLER_EXEMPTIONS.get(rel, set())
        if any(
            line_no == actual
            for actual, line in enumerate(source.splitlines(), 1)
            if EMPTY_HANDLER_RE.search(line)
        )
    )
    return {
        "path": rel,
        "routes": routes,
        "counts": {
            "formItems": len(FORM_ITEM_RE.findall(source)),
            "buttons": len(BUTTON_RE.findall(source)),
            "placeholders": len(re.findall(r"\bplaceholder\s*=", source)),
            "tooltips": len(TOOLTIP_RE.findall(source)),
            "helpComponents": len(HELP_COMPONENT_RE.findall(source)),
            "dataHelpKeys": len(re.findall(r"data-gl-help-key", source)),
            "mutations": len(MUTATION_RE.findall(source)),
            "onFinish": len(ON_FINISH_RE.findall(source)),
            "queryInvalidation": len(QUERY_INVALIDATION_RE.findall(source)),
        },
        "placeholders": placeholders,
        "unfinishedMarkers": markers,
        "emptyHandlerLines": empty_handlers,
        "reviewedEmptyHandlerLines": reviewed_empty_handlers,
        "review": {
            "status": "pending",
            "notes": "",
        },
    }


def build_inventory() -> dict[str, Any]:
    i18n = load_i18n()
    routes = route_map()
    files = [
        path
        for path in WEB_SRC.rglob("*.tsx")
        if not path.name.endswith((".test.tsx", ".stories.tsx"))
    ]
    records = [scan_file(path, routes.get(path.relative_to(ROOT).as_posix(), []), i18n) for path in sorted(files)]
    totals = Counter()
    for record in records:
        totals.update(record["counts"])
        totals["files"] += 1
    classifications = Counter(
        item["classification"] for record in records for item in record["placeholders"]
    )
    return {
        "schemaVersion": 1,
        "head": _git_head(),
        "totals": dict(totals),
        "placeholderClassifications": dict(classifications),
        "routedModules": sum(bool(record["routes"]) for record in records),
        "records": records,
    }


def _git_head() -> str:
    import subprocess

    try:
        return subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    except (OSError, subprocess.CalledProcessError):
        return "unknown"


def render_markdown(data: dict[str, Any]) -> str:
    totals = data["totals"]
    lines = [
        "# Frontend interaction inventory",
        "",
        f"- HEAD: `{data['head']}`",
        f"- Files: {totals.get('files', 0)}; routed modules: {data['routedModules']}",
        f"- Form.Item: {totals.get('formItems', 0)}; Button: {totals.get('buttons', 0)}; "
        f"placeholder attrs: {totals.get('placeholders', 0)}",
        f"- Help components: {totals.get('helpComponents', 0)}; explicit data-help keys: "
        f"{totals.get('dataHelpKeys', 0)}; Tooltip: {totals.get('tooltips', 0)}",
        f"- Placeholder classifications: `{json.dumps(data['placeholderClassifications'], ensure_ascii=False)}`",
        "",
        "## Candidates requiring triage",
        "",
        "| File | Lines | Reason |",
        "| --- | --- | --- |",
    ]
    rows = 0
    for record in data["records"]:
        reasons = []
        if record["unfinishedMarkers"]:
            reasons.append("unfinished marker")
        if record["emptyHandlerLines"]:
            reasons.append("empty handler")
        unfinished = [p for p in record["placeholders"] if p["classification"] in {"unfinished", "empty"}]
        if unfinished:
            reasons.append("placeholder text")
        if not reasons:
            continue
        rows += 1
        line_numbers = [str(x["line"]) for x in record["unfinishedMarkers"]]
        line_numbers += [str(x) for x in record["emptyHandlerLines"]]
        line_numbers += [str(x["line"]) for x in unfinished]
        lines.append(f"| `{record['path']}` | {', '.join(sorted(set(line_numbers)))} | {'; '.join(reasons)} |")
    if rows == 0:
        lines.append("| - | - | No unclassified unfinished/empty-handler candidates |")
    reviewed = [
        f"{record['path']}:{line}"
        for record in data["records"]
        for line in record["reviewedEmptyHandlerLines"]
    ]
    if reviewed:
        lines.extend(["", "### Reviewed intentional no-op handlers", ""])
        lines.extend(f"- `{item}` — preview or read-only subtable; not a write action." for item in reviewed)
    lines.extend(
        [
            "",
            "## Review status",
            "",
            "Every record in the JSON output starts as `pending`. Static counts are review "
            "inputs, not proof of a defect. A reviewed record must set status/notes with "
            "request/DTO/cache evidence or a concrete finding ID.",
            "",
        ]
    )
    return "\n".join(lines)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--json", type=Path)
    parser.add_argument("--markdown", type=Path)
    args = parser.parse_args()
    data = build_inventory()
    if args.json:
        args.json.parent.mkdir(parents=True, exist_ok=True)
        args.json.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    markdown = render_markdown(data)
    if args.markdown:
        args.markdown.parent.mkdir(parents=True, exist_ok=True)
        args.markdown.write_text(markdown, encoding="utf-8")
    print(json.dumps({"totals": data["totals"], "placeholders": data["placeholderClassifications"]}, ensure_ascii=False))
    if not args.json and not args.markdown:
        print(markdown)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

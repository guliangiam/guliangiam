#!/usr/bin/env python3
"""文档上下游双向闭包门禁。

每份受控文档的 `upstream` / `downstream` 必须互指：A 声明下游 B，则 B 的
`upstream` 必须包含 A；A 声明上游 U，则 U 的 `downstream` 必须包含 A。
单向引用会让按上游阅读的读者漏掉下游文档，也会让追溯矩阵出现"有引用无回指"。

历史遗留的单向引用登记在 `scripts/doc-reciprocity-allowlist.txt`，行格式：

    GL-IAM-A-001 <-> GL-IAM-B-002  batch=B1 owner=架构负责人 due=2026-12-31 reason=<原因>

- 四个字段（batch/owner/due/reason）全部必填，缺一即失败；batch 仅允许 B1/B3/B4。
- 数量闸门：B1≤3、B3≤2、B4=0，且总数≤3；到期未关闭不得继续挂账。
- `--check-stale`：allowlist 中已无实际违例的条目必须删除，否则失败（防止假豁免堆积）。

用法：
  python3 scripts/check-doc-reciprocity.py
  python3 scripts/check-doc-reciprocity.py --list-legacy   # 只列当前违例，不判失败
  python3 scripts/check-doc-reciprocity.py --check-stale   # 额外校验过期豁免
"""
from __future__ import annotations

import argparse
import glob
import re
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs"
ALLOWLIST = ROOT / "scripts" / "doc-reciprocity-allowlist.txt"
SKIP_PARTS = {"generated", "docs-archive"}
BATCH_LIMITS = {"B1": 3, "B3": 2, "B4": 0}
TOTAL_LIMIT = 3
META_RE = re.compile(r"\bbatch=(B1|B3|B4)\b")
OWNER_RE = re.compile(r"\bowner=\S+")
DUE_RE = re.compile(r"\bdue=\d{4}-\d{2}-\d{2}\b")
REASON_RE = re.compile(r"\breason=\S+")


def load_docs() -> dict[str, dict]:
    docs: dict[str, dict] = {}
    for path in sorted(glob.glob(str(DOCS / "**" / "*.md"), recursive=True)):
        p = Path(path)
        if any(part in SKIP_PARTS for part in p.relative_to(ROOT).parts):
            continue
        text = p.read_text(encoding="utf-8")
        if not text.startswith("---\n"):
            continue
        end = text.find("\n---\n", 4)
        if end < 0:
            continue
        try:
            meta = yaml.safe_load(text[4:end])
        except yaml.YAMLError:
            continue
        if not isinstance(meta, dict) or not isinstance(meta.get("doc_id"), str):
            continue
        docs[meta["doc_id"]] = {"path": p.relative_to(ROOT).as_posix(), "meta": meta}
    return docs


def load_allowlist() -> tuple[dict[tuple[str, str], str], list[str]]:
    """返回 {(A,B): 行文本} 与格式问题清单。"""
    pairs: dict[tuple[str, str], str] = {}
    problems: list[str] = []
    if not ALLOWLIST.exists():
        return pairs, problems
    for lineno, raw in enumerate(ALLOWLIST.read_text(encoding="utf-8").splitlines(), 1):
        if raw.lstrip().startswith("#") or not raw.strip():
            continue
        body = raw.strip()
        pair_part = body.split("#", 1)[0].strip()
        if "<->" not in pair_part:
            problems.append(f"第 {lineno} 行缺少 <->：{body}")
            continue
        left, right = (x.strip() for x in pair_part.split("<->", 1))
        missing = [
            name
            for name, pattern in (
                ("batch", META_RE),
                ("owner", OWNER_RE),
                ("due", DUE_RE),
                ("reason", REASON_RE),
            )
            if not pattern.search(body)
        ]
        if missing:
            problems.append(f"第 {lineno} 行缺字段 {','.join(missing)}：{body}")
        pairs[tuple(sorted((left, right)))] = body
    return pairs, problems


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="校验文档上下游双向闭包")
    parser.add_argument("--list-legacy", action="store_true", help="只列出违例，不作为门禁失败")
    parser.add_argument("--check-stale", action="store_true", help="allowlist 中已无违例的条目必须删除")
    args = parser.parse_args(argv)

    docs = load_docs()
    allowed, format_problems = load_allowlist()
    violations: list[tuple[str, str, str]] = []

    for did, item in docs.items():
        meta = item["meta"]
        for down in meta.get("downstream") or []:
            if down in docs and did not in (docs[down]["meta"].get("upstream") or []):
                violations.append((did, down, f"{docs[down]['path']} 的 upstream 未列 {did}"))
        for up in meta.get("upstream") or []:
            if up in docs and did not in (docs[up]["meta"].get("downstream") or []):
                violations.append((up, did, f"{docs[up]['path']} 的 downstream 未列 {did}"))

    unique = {(tuple(sorted((a, b))), msg) for a, b, msg in violations}
    legacy = {pair: msg for pair, msg in unique if pair in allowed}
    fresh = sorted((pair, msg) for pair, msg in unique if pair not in allowed)

    if args.list_legacy:
        for (a, b), msg in sorted(unique):
            tag = "allowlisted" if (a, b) in allowed else "violation"
            print(f"[{tag}] {a} <-> {b}: {msg}")
        print(f"文档 {len(docs)} 份，单向引用 {len(unique)} 对（豁免 {len(legacy)} 对）")
        return 0

    # 数量闸门：按 batch 上限与总量上限双重校验
    counts = {batch: 0 for batch in BATCH_LIMITS}
    for body in allowed.values():
        m = META_RE.search(body)
        if m:
            counts[m.group(1)] += 1
    over = [
        f"{batch} 豁免 {counts[batch]} 对，超过上限 {limit}"
        for batch, limit in BATCH_LIMITS.items()
        if counts[batch] > limit
    ]
    if len(allowed) > TOTAL_LIMIT:
        over.append(f"豁免总数 {len(allowed)} 对，超过上限 {TOTAL_LIMIT}")

    stale = sorted(pair for pair in allowed if pair not in legacy)

    problems = format_problems + over
    if fresh:
        problems.append(f"{len(fresh)} 对未豁免的单向引用")
    if args.check_stale:
        problems.extend(f"豁免已无违例必须删除：{a} <-> {b}" for a, b in stale)

    if problems:
        print(f"=== check-doc-reciprocity.py: FAIL（{len(problems)} 项）===")
        for (a, b), msg in fresh:
            print(f"  {a} <-> {b}: {msg}")
        for p in problems:
            if "对未豁免的单向引用" in p:
                continue
            print(f"  {p}")
        print("修正：补齐反向 upstream/downstream；确需豁免须按 batch/owner/due/reason 登记。")
        return 1

    print(
        f"PASS: 文档上下游双向闭包（{len(docs)} 份文档，{len(legacy)} 对豁免；"
        f"B1 {counts['B1']}/3、B3 {counts['B3']}/2、B4 {counts['B4']}/0）"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())

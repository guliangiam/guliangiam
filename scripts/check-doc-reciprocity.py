#!/usr/bin/env python3
"""文档上下游双向闭包门禁。

每份受控文档的 `upstream` / `downstream` 必须互指：A 声明下游 B，则 B 的
`upstream` 必须包含 A；A 声明上游 U，则 U 的 `downstream` 必须包含 A。
单向引用会让按上游阅读的读者漏掉下游文档，也会让追溯矩阵出现"有引用无回指"。

历史遗留的单向引用登记在 `scripts/doc-reciprocity-allowlist.txt`，每行
`A <-> B  # 原因`，按无序对匹配。新增单向引用不得直接进 allowlist：
必须先修文档；确需豁免时在 PR 说明原因与关闭批次。

用法：
  python3 scripts/check-doc-reciprocity.py
  python3 scripts/check-doc-reciprocity.py --list-legacy   # 只列当前违例
"""
from __future__ import annotations

import argparse
import glob
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs"
ALLOWLIST = ROOT / "scripts" / "doc-reciprocity-allowlist.txt"
SKIP_PARTS = {"generated", "docs-archive"}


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


def load_allowlist() -> set[tuple[str, str]]:
    pairs: set[tuple[str, str]] = set()
    if not ALLOWLIST.exists():
        return pairs
    for line in ALLOWLIST.read_text(encoding="utf-8").splitlines():
        line = line.split("#", 1)[0].strip()
        if not line or "<->" not in line:
            continue
        left, right = (x.strip() for x in line.split("<->", 1))
        pairs.add(tuple(sorted((left, right))))
    return pairs


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="校验文档上下游双向闭包")
    parser.add_argument("--list-legacy", action="store_true", help="只列出违例，不作为门禁失败")
    args = parser.parse_args(argv)

    docs = load_docs()
    allowed = load_allowlist()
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

    if fresh:
        print(f"=== check-doc-reciprocity.py: FAIL（{len(fresh)} 对未豁免）===")
        for (a, b), msg in fresh:
            print(f"  {a} <-> {b}: {msg}")
        print("修正：补齐反向 upstream/downstream；确需豁免须写入 scripts/doc-reciprocity-allowlist.txt 并注明原因。")
        return 1

    print(f"PASS: 文档上下游双向闭包（{len(docs)} 份文档，{len(legacy)} 对历史豁免）")
    return 0


if __name__ == "__main__":
    sys.exit(main())

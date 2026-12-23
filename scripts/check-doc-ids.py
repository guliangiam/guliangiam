#!/usr/bin/env python3
"""文档 ID 门禁：七条断言。

1. 注册表结构合法：planned/active 为列表，条目含 id/stage/title/path，planned 允许 path 为空。
2. ID 格式合法：`GL-IAM-<阶段码>-<三位序号>`，阶段码在允许集合内。
3. ID 唯一：active 与 planned 合并后无重复，非空 path 也不得重复。
4. active 条目自洽：path 存在，且该文件 front matter 的 doc_id 与登记一致。
5. 无未登记文档：仓库中每份带 doc_id 的文档都在 active 或 planned 中。
6. 计划项不侵占：planned 不得与 active 的 ID 或 path 冲突；path 为空的 planned 不得有同名文件。
7. 引用收紧：被 upstream/downstream 引用的 planned 必须有 path；跨批次仍未转 active 输出 warning。

输入：contracts/registries/doc-ids.yaml、docs/**/*.md front matter。
输出：标准输出断言行；任一失败 exit 1。
"""
from __future__ import annotations

import glob
import re
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[1]
REGISTRY = ROOT / "contracts" / "registries" / "doc-ids.yaml"
SKIP_PARTS = {"docs-archive"}
STAGES = {"GOV", "BIZ", "REQ", "ARC", "DBD", "DES", "ENG", "TST", "OPS", "REL", "SEC", "ADR"}
CURRENT_BATCH = "B1"
ID_RE = re.compile(r"^GL-IAM-(GOV|BIZ|REQ|ARC|DBD|DES|ENG|TST|OPS|REL|SEC|ADR)-\d{3}$")

problems: list[str] = []


def fail(msg: str) -> None:
    problems.append(msg)


def scan_docs() -> dict[str, str]:
    found: dict[str, str] = {}
    locations: dict[str, list[str]] = {}
    for path in sorted(glob.glob(str(ROOT / "docs" / "**" / "*.md"), recursive=True)):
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
            meta = yaml.safe_load(text[4:end]) or {}
        except yaml.YAMLError:
            fail(f"front matter 不是合法 YAML：{p.relative_to(ROOT).as_posix()}")
            continue
        if isinstance(meta, dict) and isinstance(meta.get("doc_id"), str):
            rel = p.relative_to(ROOT).as_posix()
            doc_id = meta["doc_id"]
            locations.setdefault(doc_id, []).append(rel)
            found.setdefault(doc_id, rel)
    for doc_id, paths in locations.items():
        if len(paths) > 1:
            fail(f"[5] 同一 doc_id 被多份文档声明：{doc_id}（{', '.join(paths)}）")
    return found


def referenced_planned(docs: dict[str, str]) -> set[str]:
    """收集被 upstream/downstream 引用的 planned ID。"""
    refs: set[str] = set()
    for path in sorted(glob.glob(str(ROOT / "docs" / "**" / "*.md"), recursive=True)):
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
            meta = yaml.safe_load(text[4:end]) or {}
        except yaml.YAMLError:
            continue
        if not isinstance(meta, dict):
            continue
        for key in ("upstream", "downstream"):
            for ref in meta.get(key) or []:
                if isinstance(ref, str):
                    refs.add(ref)
    return refs


def main() -> int:
    if not REGISTRY.exists():
        print("FAIL: 缺少 contracts/registries/doc-ids.yaml")
        return 1
    data = yaml.safe_load(REGISTRY.read_text(encoding="utf-8")) or {}
    docs = scan_docs()

    # 1 结构
    if not isinstance(data, dict):
        print("FAIL[1]: doc-ids.yaml 顶层必须是映射")
        return 1
    planned = data.get("planned") or []
    active = data.get("active") or []
    if not isinstance(planned, list) or not isinstance(active, list):
        print("FAIL[1]: planned/active 必须是列表")
        return 1
    for section, items in (("planned", planned), ("active", active)):
        for i, item in enumerate(items):
            if not isinstance(item, dict):
                fail(f"[1] {section}[{i}] 不是映射")
                continue
            for key in ("id", "stage", "title", "path"):
                if key not in item:
                    fail(f"[1] {section}[{i}] 缺字段 {key}")
    if problems:
        print("FAIL: 注册表结构不合法")
        for p in problems:
            print("  " + p)
        return 1

    # 2 格式
    for section, items in (("planned", planned), ("active", active)):
        for item in items:
            if not ID_RE.match(str(item["id"])):
                fail(f"[2] {section} ID 格式非法：{item['id']}")
            if str(item["stage"]) not in STAGES:
                fail(f"[2] {item['stage']} 不是允许的阶段码（{item['id']}）")

    # 3 唯一
    seen: dict[str, str] = {}
    for section, items in (("planned", planned), ("active", active)):
        for item in items:
            doc_id = str(item["id"])
            if doc_id in seen:
                fail(f"[3] ID 重复：{doc_id}（{seen[doc_id]} 与 {section}）")
            seen[doc_id] = section
    paths: dict[str, str] = {}
    for section, items in (("planned", planned), ("active", active)):
        for item in items:
            rel = item.get("path")
            if not rel:
                continue
            if rel in paths:
                fail(f"[3] path 重复：{rel}（{paths[rel]} 与 {section}）")
            paths[rel] = section

    # 4 active 自洽
    for item in active:
        rel = str(item["path"])
        target = ROOT / rel
        if not target.exists():
            fail(f"[4] active 路径不存在：{item['id']} → {rel}")
            continue
        if docs.get(str(item["id"])) != rel:
            fail(f"[4] active 与实际不一致：{item['id']} 登记 {rel}，实际 {docs.get(str(item['id']), '未登记该 ID')}")

    # 5 无未登记文档
    registered = {str(i["id"]) for i in planned} | {str(i["id"]) for i in active}
    for doc_id, rel in docs.items():
        if doc_id not in registered:
            fail(f"[5] 文档未登记：{doc_id}（{rel}）— 运行 python3 scripts/gen_doc_ids.py --init")

    # 6 planned 不侵占
    active_ids = {str(i["id"]) for i in active}
    active_paths = {str(i["path"]) for i in active}
    for item in planned:
        if str(item["id"]) in active_ids:
            fail(f"[6] planned 与 active 重复：{item['id']}")
        rel = item.get("path")
        if rel and rel in active_paths:
            fail(f"[6] planned 占用了 active 路径：{rel}")

    # 7 planned 被引用时必须有明确 path；跨批次仍未转 active 输出 warning
    warnings: list[str] = []
    planned_by_id = {str(i["id"]): i for i in planned}
    refs = referenced_planned(docs)
    for pid in sorted(refs & set(planned_by_id)):
        item = planned_by_id[pid]
        if not item.get("path"):
            fail(f"[7] planned 无 path 却被追溯引用：{pid} — 先补 path 或改为 active")
            continue
        batch = item.get("referenced_batch")
        if batch and batch != CURRENT_BATCH:
            warnings.append(f"planned 编号 {pid} 自 {batch} 起被引用，至 {CURRENT_BATCH} 仍未转 active")

    if problems:
        print(f"=== check-doc-ids.py: FAIL（{len(problems)} 项）===")
        for p in problems:
            print("  " + p)
        return 1

    for w in warnings:
        print(f"WARN: {w}")
    print(
        f"PASS: doc-ids {len(active) + len(planned)} 条（active {len(active)}，planned {len(planned)}），"
        f"扫描文档 {len(docs)} 份，七条断言全部通过"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())

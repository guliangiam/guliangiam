#!/usr/bin/env python3
"""文档 ID 注册表生成器（contracts/registries/doc-ids.yaml）。

顺序：先登记 planned（架构预留/待合并），再 --init 回填 active（仓库现存文档）。
- --init：读取现存 planned，按仓库实际 front matter 重建 active 并写回。
- --check：只在内存生成并与文件逐字节比较，不写盘；不一致即失败。
- 默认（无参数）：等价于 --init。

输入：docs/**/*.md 的 YAML front matter（doc_id/title）。
输出：contracts/registries/doc-ids.yaml（唯一身份事实源）。
"""
from __future__ import annotations

import argparse
import datetime
import glob
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[1]
REGISTRY = ROOT / "contracts" / "registries" / "doc-ids.yaml"
SKIP_PARTS = {"docs-archive"}

HEADER = """# 文档 ID 注册表（唯一身份事实源）
#
# 本文件由 scripts/gen_doc_ids.py 维护：
#   python3 scripts/gen_doc_ids.py --init   # 首次登记 / 新增文档后回填 active
#   python3 scripts/gen_doc_ids.py --check  # 零差异校验（门禁使用）
#
# 规则：
# - active：仓库中已存在且 front matter 带 doc_id 的文档；path 必须存在且 ID 必须一致。
# - planned：架构预留或已落笔待合并的编号；path 可为空，note 必须写明来源与解冻条件。
# - ID 不复用、不改义；path 变化保留同一条目并更新 path，不新增同 ID 条目。
# - 阶段码集合：GOV/BIZ/REQ/ARC/DBD/DES/ENG/TST/OPS/REL/SEC/ADR。
"""


def scan_docs() -> dict[str, dict]:
    found: dict[str, dict] = {}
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
        doc_id = meta.get("doc_id")
        if not isinstance(doc_id, str):
            continue
        found[doc_id] = {
            "id": doc_id,
            "stage": doc_id.split("-")[2],
            "title": str(meta.get("title", "")).strip(),
            "path": p.relative_to(ROOT).as_posix(),
        }
    return found


def load_registry() -> dict:
    if not REGISTRY.exists():
        return {"version": 1, "updated": datetime.date.today().isoformat(), "planned": []}
    data = yaml.safe_load(REGISTRY.read_text(encoding="utf-8")) or {}
    if not isinstance(data, dict):
        raise SystemExit("FAIL: doc-ids.yaml 顶层必须是映射")
    data.setdefault("planned", [])
    return data


def render(data: dict, docs: dict[str, dict]) -> str:
    planned = data.get("planned") or []
    planned_ids = {str(item.get("id")) for item in planned if isinstance(item, dict)}
    active = [docs[k] for k in sorted(docs) if k not in planned_ids]
    payload = {
        "version": data.get("version", 1),
        "updated": str(data.get("updated") or datetime.date.today().isoformat()),
        "planned": planned,
        "active": active,
    }
    body = yaml.safe_dump(payload, allow_unicode=True, sort_keys=False, default_flow_style=False)
    return HEADER + body


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="生成/校验文档 ID 注册表")
    parser.add_argument("--init", action="store_true", help="回填 active 并写盘")
    parser.add_argument("--check", action="store_true", help="只校验零差异，不写盘")
    args = parser.parse_args(argv)

    docs = scan_docs()
    data = load_registry()
    expected = render(data, docs)

    if args.check:
        if not REGISTRY.exists():
            print("FAIL: 缺少 contracts/registries/doc-ids.yaml — 运行 python3 scripts/gen_doc_ids.py --init")
            return 1
        actual = REGISTRY.read_text(encoding="utf-8")
        if actual != expected:
            print("FAIL: doc-ids.yaml 与仓库实际 doc_id 不一致 — 运行 python3 scripts/gen_doc_ids.py --init")
            return 1
        planned_ids = {str(p.get("id")) for p in data.get("planned", []) if isinstance(p, dict)}
        active_count = len([k for k in docs if k not in planned_ids])
        print(f"PASS: doc-ids.yaml 零差异（active {active_count} 条，planned {len(planned_ids)} 条）")
        return 0

    REGISTRY.write_text(expected, encoding="utf-8")
    print(f"GEN  {REGISTRY.relative_to(ROOT)}（active 回填 {len(docs)} 份文档）")
    return 0


if __name__ == "__main__":
    sys.exit(main())

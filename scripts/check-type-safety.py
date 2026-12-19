#!/usr/bin/env python3
"""check-type-safety.py — 动态类型允许清单与棘轮门禁（DES-011 §5）

为什么存在
----------
本仓库的 `any` 绝大多数出现在 JSON 列、第三方响应解析与元数据透传，一次性清零既
不可能也没必要；但没有上限时，新代码会不断新增 `any`，类型安全只会持续退化。本
门禁把 `contracts/registries/type-safety.yaml` 作为唯一允许清单：每个代码分区登记
`any` 与 `map[string]any` 的实测值与上限，超上限、或出现未登记分区，一律失败。

统计口径（必须与注册表一致）
----------------------------
- 只统计非测试 `.go` 文件；测试里的 `any` 不进入产品契约。
- 跳过整行注释（`//`）与块注释（`/* ... */`）内的出现。
- `any` 计入 `any` 与 `interface{}` 两种写法；`map[string]any` 单独计数（它是设计
  明确要求归零的形态）。
- 按目录分区聚合：`internal/<layer>` 取前两级，`cmd`、`internal/bootstrap` 各自成区。

用法
----
    python3 scripts/check-type-safety.py           # 门禁模式
    python3 scripts/check-type-safety.py --print   # 打印当前实测值（登记/更新用）

退出码 0 = 未超基线；1 = 超基线或出现未登记分区。
输入：internal/**/*.go、cmd/**/*.go、contracts/registries/type-safety.yaml
输出：PASS/FAIL + 超限分区
消费方：CI、verify-docs.sh（RUN_CODE_CHECKS=1）
"""

from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parent.parent
REGISTRY = ROOT / "contracts" / "registries" / "type-safety.yaml"
SCAN_DIRS = ("internal", "cmd")

ANY_RE = re.compile(r"\bany\b")
INTERFACE_RE = re.compile(r"\binterface\s*\{\s*\}")
MAP_STRING_ANY_RE = re.compile(r"map\[\s*string\s*\]\s*(?:any|interface\s*\{\s*\})")


def strip_comments(source: str) -> str:
    """移除块注释与整行注释，保留行尾注释以外的代码内容。

    行尾注释不整体删除：`x := f() // 说明` 中 `//` 之前仍是代码。块注释必须先于
    行注释处理，否则 `/* ... // ... */` 会留下半个注释体。
    """
    without_blocks = re.sub(r"/\*.*?\*/", "", source, flags=re.DOTALL)
    lines = []
    for line in without_blocks.splitlines():
        if line.lstrip().startswith("//"):
            continue
        lines.append(line)
    return "\n".join(lines)


def partition_of(relative: Path) -> str:
    parts = relative.parts
    if parts[0] == "cmd":
        return "cmd"
    if parts[0] == "internal" and len(parts) >= 2:
        if parts[1] == "bootstrap":
            return "internal/bootstrap"
        return f"internal/{parts[1]}"
    return parts[0]


def measure() -> dict[str, dict[str, int]]:
    counts: dict[str, dict[str, int]] = {}
    for base in SCAN_DIRS:
        for path in sorted((ROOT / base).rglob("*.go")):
            if path.name.endswith("_test.go"):
                continue
            relative = path.relative_to(ROOT)
            partition = partition_of(relative)
            text = strip_comments(path.read_text(encoding="utf-8"))
            bucket = counts.setdefault(partition, {"any": 0, "map_string_any": 0})
            bucket["any"] += len(ANY_RE.findall(text)) + len(INTERFACE_RE.findall(text))
            bucket["map_string_any"] += len(MAP_STRING_ANY_RE.findall(text))
    return counts


def load_registry() -> dict[str, dict]:
    with open(REGISTRY, encoding="utf-8") as handle:
        data = yaml.safe_load(handle)
    packages = {}
    for entry in data.get("partitions") or []:
        packages[str(entry["partition"])] = entry
    return packages


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--print", dest="print_only", action="store_true")
    args = parser.parse_args()

    measured = measure()
    if args.print_only:
        for partition in sorted(measured):
            bucket = measured[partition]
            print(f"{partition}: any={bucket['any']} map_string_any={bucket['map_string_any']}")
        return 0

    if not REGISTRY.exists():
        print(f"FAIL: {REGISTRY.relative_to(ROOT)} is missing", file=sys.stderr)
        return 1
    registered = load_registry()

    violations = []
    for partition, bucket in sorted(measured.items()):
        entry = registered.get(partition)
        if entry is None:
            if bucket["any"] or bucket["map_string_any"]:
                violations.append(
                    f"{partition}: {bucket['any']} any / {bucket['map_string_any']} map[string]any "
                    "used by an unregistered partition"
                )
            continue
        for field in ("any", "map_string_any"):
            ceiling = int(entry.get(f"{field}_ceiling", 0))
            if bucket[field] > ceiling:
                violations.append(
                    f"{partition}: {field} = {bucket[field]} exceeds ceiling {ceiling}"
                )

    if violations:
        print(f"type-safety gate FAILED ({len(violations)} violation(s)):")
        for item in violations:
            print(f"  - {item}")
        print("新增动态类型前请先落结构体或 json.RawMessage；确需放宽须改注册表并说明理由。")
        return 1

    total_any = sum(bucket["any"] for bucket in measured.values())
    total_map = sum(bucket["map_string_any"] for bucket in measured.values())
    print(
        f"type-safety gate OK: {len(measured)} partition(s), "
        f"{total_any} any / {total_map} map[string]any within the registered ceilings"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())

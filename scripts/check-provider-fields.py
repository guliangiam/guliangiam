#!/usr/bin/env python3
"""提供商字段能力注册表门禁（DES-016 §5.1 / §12 UXP12）。

为什么需要
-----------
统一新建入口要求「七分区固定、字段能力单源」。事实源有两处且必须等价：

  1. `contracts/registries/provider-fields.yaml` — 契约声明；
  2. `web/src/shared/lib/provider-fields.ts` — 运行时投影，页面与 hook 只读它。

类别全集另由 `web/src/shared/hooks/useProviderCategories.ts` 的
`PROVIDER_CATEGORY_CATALOG` 定义。三者任一漂移都会让某个类别在新建页
落到「无分区/无凭据清理」的静默分支，因此这里逐项比对：

  * 分区顺序必须是设计规定的七项；
  * 每个族必须声明全部七个分区的可用性；
  * 每个 category 必须且只能出现在一个族里；
  * YAML 的类别集合与投影、与类别目录完全一致；
  * YAML 的凭据清理清单与投影完全一致。

任一不符即非零退出。
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parent.parent
REGISTRY = ROOT / "contracts/registries/provider-fields.yaml"
PROJECTION = ROOT / "web/src/shared/lib/provider-fields.ts"
CATEGORY_CATALOG = ROOT / "web/src/shared/hooks/useProviderCategories.ts"

SECTION_ORDER = [
    "basic",
    "credentials",
    "dynamic",
    "policy",
    "user-mapping",
    "auth-switches",
    "test",
]

FAMILY_KEYS = {
    "identity",
    "captcha",
    "faceid",
    "notification",
    "messaging",
    "storage",
    "other",
}


def fail(message: str) -> None:
    print(f"FAIL: {message}", file=sys.stderr)


def catalog_categories() -> set[str]:
    source = CATEGORY_CATALOG.read_text(encoding="utf-8")
    start = source.find("PROVIDER_CATEGORY_CATALOG")
    end = source.find("const toCategoryOption")
    if start < 0 or end < 0:
        raise SystemExit("FAIL: 无法定位 PROVIDER_CATEGORY_CATALOG")
    block = source[start:end]
    return set(re.findall(r'value:\s*"([^"]+)"', block))


def project_families() -> dict[str, dict[str, object]]:
    source = PROJECTION.read_text(encoding="utf-8")
    start = source.find("export const PROVIDER_FIELD_FAMILIES")
    end = source.find("const FAMILY_BY_CATEGORY")
    if start < 0 or end < 0:
        raise SystemExit("FAIL: 无法定位 PROVIDER_FIELD_FAMILIES 投影")
    block = source[start:end]

    families: dict[str, dict[str, object]] = {}
    for chunk in block.split('family: "')[1:]:
        name = chunk.split('"', 1)[0]
        categories = re.search(r"categories:\s*\[([^\]]*)\]", chunk)
        credentials = re.search(
            r"credentials:\s*\{\s*clientId:\s*(true|false),\s*clientSecret:\s*(true|false)\s*\}",
            chunk,
        )
        user_mapping = re.search(r"userMapping:\s*(true|false)", chunk)
        auth_switches = re.search(r"authSwitches:\s*(true|false)", chunk)
        cleared = re.search(r"clearedCredentialFields:\s*\[(.*?)\]", chunk, re.S)
        if not (categories and credentials and user_mapping and auth_switches and cleared):
            raise SystemExit(f"FAIL: 投影中族 {name} 缺少必需字段")
        families[name] = {
            "categories": [item.strip().strip('"') for item in categories.group(1).split(",")],
            "credentials": credentials.group(1) == "true" or credentials.group(2) == "true",
            "userMapping": user_mapping.group(1) == "true",
            "authSwitches": auth_switches.group(1) == "true",
            "cleared": [item.strip().strip('"') for item in cleared.group(1).split(",") if item.strip()],
        }
    return families


def main() -> int:
    registry = yaml.safe_load(REGISTRY.read_text(encoding="utf-8"))
    errors: list[str] = []

    if registry.get("sections_order") != SECTION_ORDER:
        errors.append(f"sections_order 必须是 {SECTION_ORDER}，实际 {registry.get('sections_order')}")

    families = registry.get("families") or []
    declared_families = {family.get("family") for family in families}
    if declared_families != FAMILY_KEYS:
        errors.append(f"族集合不一致：缺 {sorted(FAMILY_KEYS - declared_families)}，多 {sorted(declared_families - FAMILY_KEYS)}")

    seen: dict[str, str] = {}
    for family in families:
        name = family.get("family", "?")
        categories = family.get("categories") or []
        if not categories:
            errors.append(f"族 {name} 未声明任何 category")
        for category in categories:
            if category in seen:
                errors.append(f"category {category} 同时出现在 {seen[category]} 与 {name}")
            seen[category] = name
        sections = family.get("sections") or {}
        if sorted(sections) != sorted(SECTION_ORDER):
            errors.append(f"族 {name} 的分区集合必须是七项，实际 {sorted(sections)}")
        if not family.get("cleared_credentials"):
            errors.append(f"族 {name} 未声明 cleared_credentials")

    catalog = catalog_categories()
    if set(seen) != catalog:
        errors.append(
            f"YAML 类别集合与类别目录不一致：缺 {sorted(catalog - set(seen))}，多 {sorted(set(seen) - catalog)}"
        )

    projection = project_families()
    if set(projection) != FAMILY_KEYS:
        errors.append(f"投影族集合不一致：{sorted(projection)}")

    by_family = {family.get("family"): family for family in families}
    for name, projected in projection.items():
        declared = by_family.get(name)
        if not declared:
            continue
        declared_categories = set(declared.get("categories") or [])
        if declared_categories != set(projected["categories"]):  # type: ignore[arg-type]
            errors.append(
                f"族 {name} 的 category 与投影不一致："
                f"{sorted(declared_categories)} vs {sorted(projected['categories'])}"  # type: ignore[arg-type]
            )
        sections = declared.get("sections") or {}
        projected_sections = {
            "credentials": projected["credentials"],
            "user-mapping": projected["userMapping"],
            "auth-switches": projected["authSwitches"],
        }
        for key, value in projected_sections.items():
            if bool(sections.get(key)) != bool(value):
                errors.append(f"族 {name} 的分区 {key} 在 YAML 与投影中不一致")

        declared_cleared = [str(item) for item in declared.get("cleared_credentials") or []]
        if declared_cleared != projected["cleared"]:  # type: ignore[comparison-overlap]
            errors.append(f"族 {name} 的 cleared_credentials 与投影不一致")

    if errors:
        for error in errors:
            fail(error)
        return 1

    print(
        f"OK: provider-fields registry covers {len(seen)} categories in "
        f"{len(families)} families, {len(SECTION_ORDER)} sections"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())

#!/usr/bin/env python3
"""Provider 双注册表交叉引用门禁（GAP-P-02）。

Why this exists
---------------
`contracts/registries/provider-fields.yaml` 的每个 family 用 `kinds:` 声明该
UI 字段族覆盖的类别令牌（历史 schema 中还可能出现 `kind_ref:` 标量引用）；
`contracts/registries/provider-kinds.yaml` 则是运行期可路由 kind 的唯一映射源
（identity 闭集 + messaging/captcha/faceid 等子系统 + goth_types）。两个注册表
各自有门禁（check-provider-fields.py / check-provider-kinds.py），但长期没有
跨文件引用校验，导致 9 个字段族令牌在 kind 注册表中无落点（GAP-P-02 / 评审
报告 F4）。

本脚本只做**静态交叉引用与棘轮基线**，不替业务裁决令牌语义：

* 可解析：令牌出现在 provider-kinds.yaml 的 `kinds[].kind` 或 `goth_types`。
* 已登记基线：未解析令牌必须在 `scripts/provider-cross-ref-baseline.txt`
  登记（token|family|classification|reason），分类取值：
  - cross_domain_channel：跨域通知/投递通道（有独立通道实现/注册表）；
  - ui_family_token：UI 字段族伞令牌，不对应单一运行期 kind；
  - umbrella_token：同族具体 kind 已登记，伞名仅用于字段分组；
  - pending_registry：真实厂商 kind，后续应补登 provider-kinds.yaml。
* 新增未解析令牌（不在基线）→ 立即 FAIL（棘轮只减不增）。
* 基线令牌已可解析或已从 fields 移除 → 默认 WARN 提示清理；`--strict` 下 FAIL。

人工裁决（JD-14/J-16）完成前，基线是显式债务台账而非豁免：每条都必须写清
分类与证据；裁决后应把令牌补进目标注册表或在 fields schema 中声明为
family_token/cross_registry_ref，并删除对应基线条目。
"""

from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parent.parent
SCRIPTS = Path(__file__).resolve().parent
FIELDS_REGISTRY = ROOT / "contracts/registries/provider-fields.yaml"
KINDS_REGISTRY = ROOT / "contracts/registries/provider-kinds.yaml"
BASELINE_PATH = SCRIPTS / "provider-cross-ref-baseline.txt"

VALID_CLASSIFICATIONS = {
    "cross_domain_channel",
    "ui_family_token",
    "umbrella_token",
    "pending_registry",
}

# 递归收集这些键下的标量引用（兼容历史/未来的显式 ref 写法）。
REF_KEYS = {"kind_ref", "kindRef"}


def load_yaml(path: Path) -> dict[str, Any]:
    if not path.exists():
        print(f"FAIL: 缺少注册表 {path.relative_to(ROOT)}")
        sys.exit(1)
    data = yaml.safe_load(path.read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        print(f"FAIL: {path.relative_to(ROOT)} 顶层不是映射")
        sys.exit(1)
    return data


def collect_field_refs(fields_doc: dict[str, Any]) -> dict[str, set[str]]:
    """返回 token -> 出现该 token 的 family 集合。"""
    refs: dict[str, set[str]] = {}

    def add(token: Any, family: str) -> None:
        if isinstance(token, str) and token.strip():
            refs.setdefault(token.strip(), set()).add(family)

    def walk(node: Any, family: str) -> None:
        if isinstance(node, dict):
            for key, value in node.items():
                if key in REF_KEYS:
                    if isinstance(value, str):
                        add(value, family)
                    elif isinstance(value, list):
                        for item in value:
                            add(item, family)
                else:
                    walk(value, family)
        elif isinstance(node, list):
            for item in node:
                walk(item, family)

    for family_entry in fields_doc.get("families") or []:
        if not isinstance(family_entry, dict):
            continue
        family = str(family_entry.get("family") or "<unknown>")
        for token in family_entry.get("kinds") or []:
            add(token, family)
        walk(family_entry, family)
    return refs


def build_kind_universe(kinds_doc: dict[str, Any]) -> set[str]:
    universe: set[str] = set()
    for entry in kinds_doc.get("kinds") or []:
        if isinstance(entry, dict) and entry.get("kind"):
            universe.add(str(entry["kind"]))
        elif isinstance(entry, str):
            universe.add(entry)
    for token in kinds_doc.get("goth_types") or []:
        if isinstance(token, str):
            universe.add(token)
    return universe


def parse_baseline(path: Path) -> dict[str, dict[str, str]]:
    """解析棘轮基线；格式错误（列数/分类/重复）直接 FAIL。"""
    if not path.exists():
        return {}
    entries: dict[str, dict[str, str]] = {}
    for lineno, raw in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        parts = [part.strip() for part in line.split("|")]
        if len(parts) != 4:
            print(f"FAIL: 基线 {path.name}:{lineno} 应为 4 列 token|family|classification|reason")
            sys.exit(1)
        token, family, classification, reason = parts
        if not token or not family or not reason:
            print(f"FAIL: 基线 {path.name}:{lineno} 存在空字段")
            sys.exit(1)
        if classification not in VALID_CLASSIFICATIONS:
            print(
                f"FAIL: 基线 {path.name}:{lineno} 分类 {classification!r} 非法，"
                f"允许 {sorted(VALID_CLASSIFICATIONS)}"
            )
            sys.exit(1)
        if token in entries:
            print(f"FAIL: 基线 {path.name}:{lineno} token {token!r} 重复登记")
            sys.exit(1)
        entries[token] = {
            "family": family,
            "classification": classification,
            "reason": reason,
        }
    return entries


def evaluate(
    refs: dict[str, set[str]],
    universe: set[str],
    baseline: dict[str, dict[str, str]],
) -> dict[str, list[str]]:
    """纯函数判定，便于单测构造夹具。"""
    unresolved = sorted(set(refs) - universe)
    new_unresolved = [token for token in unresolved if token not in baseline]

    # 基线 token 已重新可解析：债务已偿还，条目应删除。
    resolved_baseline = sorted(token for token in baseline if token in universe)
    # 基线 token 已从 fields 注册表消失：引用面缩减，条目应删除。
    orphan_baseline = sorted(token for token in baseline if token not in refs)

    family_mismatch: list[str] = []
    for token, meta in baseline.items():
        if token in refs and meta["family"] != "<any>":
            if meta["family"] not in refs[token]:
                families = ",".join(sorted(refs[token]))
                family_mismatch.append(
                    f"{token}: 基线 family={meta['family']} 实际出现于 {families}"
                )

    return {
        "unresolved": unresolved,
        "new_unresolved": new_unresolved,
        "resolved_baseline": resolved_baseline,
        "orphan_baseline": orphan_baseline,
        "family_mismatch": family_mismatch,
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Provider 双注册表交叉引用门禁（GAP-P-02）")
    parser.add_argument(
        "--strict",
        action="store_true",
        help="基线陈旧（已可解析/已无引用/family 不符）也判失败",
    )
    args = parser.parse_args(argv)

    fields_doc = load_yaml(FIELDS_REGISTRY)
    kinds_doc = load_yaml(KINDS_REGISTRY)
    refs = collect_field_refs(fields_doc)
    universe = build_kind_universe(kinds_doc)
    baseline = parse_baseline(BASELINE_PATH)

    if not refs:
        print("FAIL: provider-fields.yaml 未解析出任何 family kind 引用")
        return 1

    result = evaluate(refs, universe, baseline)

    for token in result["new_unresolved"]:
        families = ",".join(sorted(refs[token]))
        print(
            f"FAIL: 未登记的跨注册表引用 {token!r}（family={families}）："
            "需补登 provider-kinds.yaml、在 fields schema 声明 family_token，"
            "或加入 provider-cross-ref-baseline.txt 并写明分类/理由（GAP-P-02）"
        )

    stale = result["resolved_baseline"] + result["orphan_baseline"] + result["family_mismatch"]
    for token in result["resolved_baseline"]:
        print(f"WARN: 基线 token {token!r} 已可在 provider-kinds.yaml 解析，请删除对应基线行")
    for token in result["orphan_baseline"]:
        print(f"WARN: 基线 token {token!r} 已不再被 provider-fields.yaml 引用，请删除对应基线行")
    for detail in result["family_mismatch"]:
        print(f"WARN: {detail}")

    if result["new_unresolved"]:
        print(
            f"FAIL: provider 交叉引用存在 {len(result['new_unresolved'])} 个新增未解析令牌"
            f"（存量基线 {len(baseline)} 条，只减不增）"
        )
        return 1
    if args.strict and stale:
        print(f"FAIL: --strict 下存在 {len(stale)} 条陈旧/不一致基线，请清理")
        return 1

    print(
        f"PASS: provider 交叉引用一致（字段族引用 {len(refs)} 个，kind 宇宙 {len(universe)} 个，"
        f"未解析 {len(result['unresolved'])} 个全部在棘轮基线内；陈旧基线 {len(stale)} 条）"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())

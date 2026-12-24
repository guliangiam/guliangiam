#!/usr/bin/env python3
"""后端路由 Permission 声明 ↔ permissions.yaml 叶子核对门禁（GAP-G-05）。

Why this exists
---------------
路由声明（各模块 ``routes.go`` 的 ``route.Definition.Permission``）与
``contracts/registries/permissions.yaml`` 的嵌套叶子长期不同形：

* 路由多用 ``resource:action`` 冒号串（如 ``privacy:read``）；
* permissions.yaml 是「域 → 资源组 → actions」嵌套结构，叶子带
  ``casbin_resource`` / ``frontend_prefix`` / ``scenario``；
* 另有 ``public`` 标记、Protocol surface 的协议标记（``scim.*`` / ``cas.*``）、
  N-04 的遗留点分键（``messages.email``）以及大量尚未登记进 permissions.yaml
  的域级前缀（商业/网关/目录/运维等）。

注意：运行期 PEP 只按 HTTP method + 路径首段裁决（见
check-route-resource-derivation.py 与 auth_rbac_models.go），本脚本**不判定
授权是否生效**，只回答「声明的权限串能否在权限注册表找到同形叶子」，产出
GAP-G-05 要求的四类台账：

A. mapped            ：冒号串的 resource（叶子键/casbin_resource/
                       frontend_prefix）与 action 均命中叶子；
B. public/protocol   ：空/``public`` 标记或 Protocol surface；
C. legacy_dotted     ：无冒号的点分键（N-04 遗留 ``messages.*``、协议标记等）；
D. unregistered/drift：冒号串无法解析到叶子（注册表覆盖缺口或疑似拼写漂移）。

存量 C/D 类字符串登记在 ``scripts/route-permission-baseline.txt`` 棘轮基线
（只减不增）；新出现的未登记权限串立即 FAIL。基线是待 JD-14 专项人工分类的
债务台账，不是授权豁免：真缺失项应补 permissions.yaml 或修路由声明，随后删除
对应基线行。``--strict`` 下陈旧基线（已可解析/已消失）也判失败。
"""

from __future__ import annotations

import argparse
import importlib.util
import sys
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parent.parent
SCRIPTS = Path(__file__).resolve().parent
PERMISSIONS_YAML = ROOT / "contracts/registries/permissions.yaml"
BASELINE_PATH = SCRIPTS / "route-permission-baseline.txt"
ROUTE_DERIVATION_SCRIPT = SCRIPTS / "check-route-resource-derivation.py"

VALID_KINDS = {"legacy_dotted", "unregistered_or_drift"}
DEFAULT_REASON = "存量权限注册表覆盖缺口/声明漂移（GAP-G-05 棘轮基线）；待 JD-14 专项分类后补 permissions.yaml 或修路由"


def load_route_module():
    """复用 check-route-resource-derivation.py 的 routes.go 解析器（同源不复制）。"""
    spec = importlib.util.spec_from_file_location("check_route_resource_derivation", ROUTE_DERIVATION_SCRIPT)
    if spec is None or spec.loader is None:
        print("FAIL: 无法加载 check-route-resource-derivation.py")
        sys.exit(2)
    module = importlib.util.module_from_spec(spec)
    # dataclass 在 Python 3.13 解析注解时需要模块已在 sys.modules 中。
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def load_permission_leaves(path: Path) -> list[dict[str, Any]]:
    if not path.exists():
        print(f"FAIL: 缺少 {path.relative_to(ROOT)}")
        sys.exit(2)
    doc = yaml.safe_load(path.read_text(encoding="utf-8")) or {}
    leaves: list[dict[str, Any]] = []
    for domain, groups in doc.items():
        if not isinstance(groups, dict):
            continue
        for leaf_key, leaf in groups.items():
            if not isinstance(leaf, dict) or not isinstance(leaf.get("actions"), list):
                continue
            identities = {
                str(leaf_key),
                str(leaf.get("casbin_resource") or ""),
                str(leaf.get("frontend_prefix") or ""),
            } - {""}
            leaves.append(
                {
                    "domain": str(domain),
                    "leaf": str(leaf_key),
                    "identities": identities,
                    "actions": {str(action) for action in leaf["actions"]},
                    "status": leaf.get("status"),
                }
            )
    return leaves


def classify_permission(permission: str, surface: str, leaves: list[dict[str, Any]]) -> str:
    """返回 A/B/C/D 分类代码（不含基线判定）。"""
    if not permission or permission == "public":
        return "public"
    if "Protocol" in (surface or ""):
        return "protocol"
    if ":" not in permission:
        return "legacy_dotted"
    resource, action = permission.split(":", 1)
    for leaf in leaves:
        if resource in leaf["identities"] and action in leaf["actions"]:
            return "mapped"
    return "unregistered_or_drift"


def build_inventory(routes, leaves) -> dict[str, dict[str, Any]]:
    """按权限串去重汇总。

    同一权限串可能出现在多条路由上（例如协议标记同时被 Protocol surface 与
    普通 surface 的路由复用），因此保留全部用法分类计数；只要存在任一 C/D 类
    用法，该权限串就必须进基线，避免被最后处理的路由分类覆盖。
    """
    inventory: dict[str, dict[str, Any]] = {}
    for route in routes:
        permission = route.permission or ""
        key = permission if permission else "<empty>"
        category = classify_permission(permission, route.surface or "", leaves)
        entry = inventory.setdefault(
            key,
            {
                "categories": {},
                "usages": 0,
                "methods": set(),
                "patterns": set(),
                "files": set(),
            },
        )
        entry["categories"][category] = entry["categories"].get(category, 0) + 1
        entry["usages"] += 1
        entry["methods"].add(route.method)
        entry["patterns"].add(route.pattern)
        entry["files"].add(route.file)
    return inventory


def deviation_kind(entry: dict[str, Any]) -> str | None:
    """返回该权限串需要基线的 C/D 分类（冒号/点分互斥，至多一个）。"""
    for kind in ("unregistered_or_drift", "legacy_dotted"):
        if kind in entry["categories"]:
            return kind
    return None


def parse_baseline(path: Path) -> dict[str, dict[str, str]]:
    if not path.exists():
        return {}
    entries: dict[str, dict[str, str]] = {}
    for lineno, raw in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        parts = [part.strip() for part in line.split("|")]
        if len(parts) != 3:
            print(f"FAIL: 基线 {path.name}:{lineno} 应为 permission|kind|reason 三列")
            sys.exit(2)
        permission, kind, reason = parts
        if not permission or not reason:
            print(f"FAIL: 基线 {path.name}:{lineno} 存在空字段")
            sys.exit(2)
        if kind not in VALID_KINDS:
            print(f"FAIL: 基线 {path.name}:{lineno} kind={kind!r} 非法，允许 {sorted(VALID_KINDS)}")
            sys.exit(2)
        if permission in entries:
            print(f"FAIL: 基线 {path.name}:{lineno} 权限串 {permission!r} 重复")
            sys.exit(2)
        entries[permission] = {"kind": kind, "reason": reason}
    return entries


def evaluate(inventory: dict[str, dict[str, Any]], baseline: dict[str, dict[str, str]]):
    deviations = {
        permission: kind
        for permission, entry in inventory.items()
        if (kind := deviation_kind(entry)) is not None
    }
    new_unbaselined = sorted(p for p in deviations if p not in baseline)

    wrong_kind: list[str] = []
    for permission, meta in baseline.items():
        actual = deviations.get(permission)
        if actual is None:
            continue
        if actual != meta["kind"]:
            wrong_kind.append(
                f"{permission}: 基线 kind={meta['kind']}，实际分类={actual}"
            )

    resolved_or_removed = sorted(p for p in baseline if p not in deviations)
    return deviations, new_unbaselined, wrong_kind, resolved_or_removed


def write_baseline(path: Path, deviations: dict[str, str], existing: dict[str, dict[str, str]]) -> None:
    lines = [
        "# 后端路由权限串 ↔ permissions.yaml 存量基线（GAP-G-05）：只减不增。",
        "# 格式：permission|kind|reason；kind = unregistered_or_drift | legacy_dotted。",
        "# 新权限串必须能在 permissions.yaml 解析，或先经 JD-14 分类裁决再登记；补登注册表/",
        "# 修正路由声明后删除对应行。本基线是债务台账，不是 PEP 授权豁免（PEP 按 method+path 裁决）。",
    ]
    for permission in sorted(deviations):
        category = deviations[permission]
        reason = existing.get(permission, {}).get("reason", DEFAULT_REASON)
        lines.append(f"{permission}|{category}|{reason}")
    path.write_text("\n".join(lines) + "\n", encoding="utf-8")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="后端路由权限声明 ↔ permissions.yaml 核对（GAP-G-05）")
    parser.add_argument("--strict", action="store_true", help="陈旧/错分基线也判失败")
    parser.add_argument("--verbose", action="store_true", help="打印 C/D 类明细")
    parser.add_argument("--update-baseline", action="store_true", help="按当前 C/D 类重写基线（保留既有 reason）")
    args = parser.parse_args(argv)

    route_module = load_route_module()
    routes = route_module.load_routes()
    leaves = load_permission_leaves(PERMISSIONS_YAML)
    inventory = build_inventory(routes, leaves)
    baseline = parse_baseline(BASELINE_PATH)

    if args.update_baseline:
        deviations = {
            permission: kind
            for permission, entry in inventory.items()
            if (kind := deviation_kind(entry)) is not None
        }
        write_baseline(BASELINE_PATH, deviations, baseline)
        print(f"PASS: 已写入 {len(deviations)} 条权限串基线到 {BASELINE_PATH.relative_to(ROOT)}")
        return 0

    deviations, new_unbaselined, wrong_kind, stale = evaluate(inventory, baseline)

    # 台账计数按路由用法（同一权限串多路由复用按用法累计）。
    usage_counts = {"mapped": 0, "public": 0, "protocol": 0, "legacy_dotted": 0, "unregistered_or_drift": 0}
    string_counts = dict(usage_counts)
    for entry in inventory.values():
        for category, count in entry["categories"].items():
            usage_counts[category] = usage_counts.get(category, 0) + count
        dominant = deviation_kind(entry) or max(entry["categories"], key=entry["categories"].get)
        string_counts[dominant] = string_counts.get(dominant, 0) + 1

    if args.verbose:
        for permission in sorted(deviations):
            entry = inventory[permission]
            methods = ",".join(sorted(entry["methods"]))
            sample = sorted(entry["patterns"])[0]
            print(
                f"  {deviations[permission]:24s} {permission} [{methods} {sample}]"
                f"（{entry['usages']} 处）"
            )

    for permission in new_unbaselined:
        entry = inventory[permission]
        sample = sorted(entry["patterns"])[0]
        print(
            f"FAIL: 未登记且未入基线的权限串 {permission!r}（{deviations[permission]}，"
            f"{entry['usages']} 处，例：{sample}）：补 permissions.yaml、修路由声明，"
            "或分类后加入 route-permission-baseline.txt（GAP-G-05）"
        )
    for detail in wrong_kind:
        print(f"FAIL: 基线分类与实际不符：{detail}")
    for permission in stale:
        print(f"WARN: 基线权限串 {permission!r} 已可解析或已移除，请删除对应基线行")

    blocking = bool(new_unbaselined) or bool(wrong_kind) or (args.strict and bool(stale))
    if blocking:
        print(
            f"FAIL: 权限串核对存在未收敛项（未入基线 {len(new_unbaselined)}、错分 {len(wrong_kind)}、"
            f"陈旧 {len(stale)}）"
        )
        return 1

    print(
        "PASS: 后端路由权限串台账（按权限串去重）"
        f"[A 映射 {string_counts['mapped']} / B public {string_counts['public']}、"
        f"protocol {string_counts['protocol']} / C 遗留点分 {string_counts['legacy_dotted']} / "
        f"D 未注册或漂移 {string_counts['unregistered_or_drift']}]；"
        f"路由用法 {sum(usage_counts.values())} 处；C/D 共 {len(deviations)} 串全部在棘轮基线"
        f"（陈旧 {len(stale)}）"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())

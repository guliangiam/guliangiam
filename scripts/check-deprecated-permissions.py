#!/usr/bin/env python3
"""门禁：permissions.yaml 的 deprecated 权限键必须可追溯到替代键与作用域。

DES-016 权限键收敛要求旧键（captcha-providers / face-id-providers /
notification-providers）在兼容窗口内保留为别名，但必须登记：
  - status: deprecated
  - deprecated_since: YYYY-MM-DD
  - replaced_by: 已注册的统一键
  - kind_scope: 该旧键允许覆盖的 provider kind

同时把注册表与运行期事实（PEP 的旧键 → kind 映射表）逐项比对：注册表写了
kind_scope 但 Go 侧没生效（或反之）都会让「旧键跨 kind → 403」形同虚设。

DES-016 phase 1 追加断言：`/permissions/me` 的投影（`permissions_query.go`）必须
同时下发统一键与旧键。只保留旧 action、不下发 `provider-configs:*` 时，路由已切
统一键但通配策略只能展开旧 action，前端会把供应商配置的写/删按钮整片隐藏。

退出码：0 = 通过；1 = 违规（可直接用于 CI）。
"""

from __future__ import annotations

import datetime
import re
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parent.parent
REGISTRY = ROOT / "contracts" / "registries" / "permissions.yaml"
PEP_SOURCE = ROOT / "internal" / "transport" / "http" / "api" / "v1" / "auth" / "provider_config_permissions.go"
QUERY_SOURCE = ROOT / "internal" / "app" / "auth" / "permissions_query.go"
CONSTANTS_SOURCE = ROOT / "internal" / "app" / "auth" / "constants.go"

DATE_PATTERN = re.compile(r"^\d{4}-\d{2}-\d{2}$")
GO_TABLE_PATTERN = re.compile(
    r'"([a-z0-9][a-z0-9-]*(?:-providers)?)"\s*:\s*"([a-z0-9][a-z0-9-]*)"'
)

errors: list[str] = []


def fail(message: str) -> None:
    errors.append(message)


def load_registry() -> dict[str, dict[str, dict]]:
    """返回 {domain: {resource: spec}}，并把单键条目平铺便于查找。"""
    data = yaml.safe_load(REGISTRY.read_text(encoding="utf-8")) or {}
    flat: dict[str, tuple[str, dict]] = {}
    for domain, resources in data.items():
        if not isinstance(resources, dict):
            continue
        for resource, spec in resources.items():
            if isinstance(spec, dict):
                flat[resource] = (domain, spec)
    return flat  # type: ignore[return-value]


def load_pep_scope_table() -> dict[str, str]:
    """从 Go PEP 源解析 providerConfigLegacyKindScopes 的旧键 → kind。"""
    source = PEP_SOURCE.read_text(encoding="utf-8")
    start = source.find("providerConfigLegacyKindScopes = map[string]string{")
    if start < 0:
        fail(f"{PEP_SOURCE.relative_to(ROOT)}: 未找到 providerConfigLegacyKindScopes 映射表")
        return {}
    end = source.find("}", start)
    body = source[start:end]
    table: dict[str, str] = {}
    for resource, kind in GO_TABLE_PATTERN.findall(body):
        table[resource] = kind
    if not table:
        fail(f"{PEP_SOURCE.relative_to(ROOT)}: providerConfigLegacyKindScopes 为空")
    return table


def load_action_prefix_map() -> set[str]:
    """从 resourceToActionKey 解析前端 action 前缀集合（值侧，含常量解析）。"""
    source = QUERY_SOURCE.read_text(encoding="utf-8")
    start = source.find("var resourceToActionKey = map[string]string{")
    if start < 0:
        fail(f"{QUERY_SOURCE.relative_to(ROOT)}: 未找到 resourceToActionKey 映射表")
        return set()
    end = source.find("\n}", start)
    body = source[start:end]
    tokens = set(re.findall(r':\s*"?([a-zA-Z0-9][a-zA-Z0-9-]*)"?,', body))
    # 值侧既可能是字面量（"provider-config"）也可能是同名常量
    # （resourceProviderConfigs）；常量需回查 constants.go 才能拿到真实前缀。
    constants = dict(
        re.findall(
            r'^\s*(\w+)\s*=\s*"([^"]+)"',
            CONSTANTS_SOURCE.read_text(encoding="utf-8"),
            re.MULTILINE,
        )
    )
    prefixes = {constants.get(token, token) for token in tokens}
    if not prefixes:
        fail(f"{QUERY_SOURCE.relative_to(ROOT)}: resourceToActionKey 为空")
    return prefixes


def check_replacement_projection(deprecated: dict[str, dict]) -> None:
    """phase 1：统一键必须在 /permissions/me 投影里与旧键并存。"""
    query_source = QUERY_SOURCE.read_text(encoding="utf-8")
    constants = CONSTANTS_SOURCE.read_text(encoding="utf-8")
    prefixes = load_action_prefix_map()

    for resource, spec in deprecated.items():
        replaced_by = spec.get("replaced_by")
        if not replaced_by:
            continue
        actions = set(spec.get("actions") or [])
        for action in actions:
            if f'"{replaced_by}:{action}"' not in query_source:
                fail(
                    f"{resource}: 统一键 {replaced_by}:{action} 未出现在 permissions_query.go 的 action 投影中"
                    f"（兼容窗口内必须与旧键并行下发）"
                )
        if replaced_by not in prefixes:
            fail(
                f"{resource}: 统一键 {replaced_by} 未出现在 resourceToActionKey 的前端前缀里"
                f"（通配策略展开不会产出 {replaced_by}:* action）"
            )
        if f'"{replaced_by}"' not in constants:
            fail(f"{resource}: 统一键 {replaced_by} 未在 constants.go 声明资源常量")

        legacy_prefix = spec.get("frontend_prefix")
        if legacy_prefix and legacy_prefix not in prefixes:
            fail(
                f"{resource}: 旧键前端前缀 {legacy_prefix} 已从 resourceToActionKey 移除，"
                f"但兼容窗口内旧 action 仍需继续签发"
            )


def main() -> int:
    entries = load_registry()
    pep_scopes = load_pep_scope_table()
    deprecated: dict[str, dict] = {}

    for resource, (_domain, spec) in entries.items():
        status = spec.get("status")
        if status is None:
            continue
        if status != "deprecated":
            fail(f"{resource}: status 只允许 deprecated（当前 {status!r}）")
            continue
        deprecated[resource] = spec

        replaced_by = spec.get("replaced_by")
        kind_scope = spec.get("kind_scope")
        since = spec.get("deprecated_since")

        if not replaced_by:
            fail(f"{resource}: deprecated 条目缺 replaced_by")
        elif replaced_by not in entries:
            fail(f"{resource}: replaced_by={replaced_by!r} 未在注册表中登记")
        else:
            replacement_actions = set(entries[replaced_by][1].get("actions") or [])
            missing = set(spec.get("actions") or []) - replacement_actions
            if missing:
                fail(f"{resource}: 替代键 {replaced_by} 缺少动作 {sorted(missing)}（旧键动作必须被完全覆盖）")

        if not kind_scope:
            fail(f"{resource}: deprecated 条目缺 kind_scope")
        elif resource in pep_scopes and pep_scopes[resource] != kind_scope:
            fail(f"{resource}: kind_scope={kind_scope!r} 与 PEP 运行期表 {pep_scopes[resource]!r} 不一致")

        if not since:
            fail(f"{resource}: deprecated 条目缺 deprecated_since")
        elif not DATE_PATTERN.match(str(since)):
            fail(f"{resource}: deprecated_since={since!r} 必须是 YYYY-MM-DD")
        else:
            parsed = datetime.date.fromisoformat(str(since))
            if parsed > datetime.date.today():
                fail(f"{resource}: deprecated_since={since} 晚于今天")

    for resource, kind in pep_scopes.items():
        if resource not in deprecated:
            fail(f"PEP 兼容表 {resource!r} 在注册表中不是 deprecated 条目（kind={kind}）")

    check_replacement_projection(deprecated)

    if errors:
        print("FAIL: permissions.yaml deprecated 契约不成立", file=sys.stderr)
        for message in errors:
            print(f"  - {message}", file=sys.stderr)
        return 1

    summary = ", ".join(f"{resource}→{spec.get('replaced_by')}[{spec.get('kind_scope')}]" for resource, spec in deprecated.items())
    print(f"OK: {len(deprecated)} 个 deprecated 权限键均已登记 replaced_by/kind_scope/deprecated_since 且与 PEP 表一致（{summary}）")
    print(f"OK: 统一键 action 投影与旧前缀并存（{len(deprecated)} 项替换键全部在 permissions_query.go 中下发）")
    return 0


if __name__ == "__main__":
    sys.exit(main())

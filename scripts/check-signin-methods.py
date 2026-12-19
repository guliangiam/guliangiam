#!/usr/bin/env python3
"""登录方式闭集门禁（DES-015 §4.5 / §12.4，Q-AUTH-07 裁决）。

为什么需要
-----------
登录方式既不在 Schema 里（方言无法同源），也不能由前后端各自维护清单：一旦某处漏登
一个方法，判定会静默走错分支——例如把 webauthn 当口令（SSO-only 与 MFA 同时偏离），
或把种子里的展示值当成未知值（四态直接 fail-close 到「口令不可用」）。

事实源与消费方：
  1. `contracts/registries/signin-methods.yaml` —— 唯一闭集声明；
  2. `internal/domain/applications/signin_methods_generated.go` —— Go 常量与属性表；
  3. `web/src/shared/lib/signin-methods.generated.ts` —— TS 联合类型与属性表；
  4. `web/src/shared/lib/auth-signin-items.ts` 的 `LoginMethodKey` —— 前端 Tab 键。

逐项校验：
  * 每个方法显式声明 password_based / local_credential / tab，规范键为 camelCase；
  * 归一化后的别名全局无歧义（同一别名不得指向两个规范键）；
  * 两份生成物必须与注册表零差异（调用生成器 --check），且包含全部键与别名；
  * 前端 Tab 键必须是规范键子集（不允许硬编码未登记的方法）；
  * 种子里的 `signin_methods` 取值必须全部可映射（否则升级即 fail-close）。

任一不符即非零退出。
"""

from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parent.parent
REGISTRY = ROOT / "contracts/registries/signin-methods.yaml"
GENERATOR = ROOT / "scripts/gen_signin_methods.py"
GO_OUT = ROOT / "internal/domain/applications/signin_methods_generated.go"
TS_OUT = ROOT / "web/src/shared/lib/signin-methods.generated.ts"
FRONTEND_TABS = ROOT / "web/src/shared/lib/auth-signin-items.ts"
SEED = ROOT / "db/seeds/V1__guliangiam_seed_init.sql"


def fail(message: str) -> None:
    print(f"FAIL: {message}", file=sys.stderr)


def normalized_aliases(entry: dict) -> set[str]:
    key = str(entry.get("key") or "").strip()
    aliases = {key.lower()} | {
        str(alias).strip().lower() for alias in entry.get("legacy_aliases") or []
    }
    return {alias for alias in aliases if alias}


def frontend_tab_keys() -> set[str]:
    source = FRONTEND_TABS.read_text(encoding="utf-8")
    start = source.find("export type LoginMethodKey")
    end = source.find(";", start)
    if start < 0 or end < 0:
        raise SystemExit("FAIL: 无法定位 auth-signin-items.ts 的 LoginMethodKey 联合类型")
    return set(re.findall(r'"([^"]+)"', source[start:end]))


def seed_signin_methods() -> list[str]:
    """只读 app_signin_config 的 INSERT 块：其余 ARRAY['...']::text[] 是种子里的
    角色/策略数据，与登录方式闭集无关。"""
    if not SEED.exists():
        return []
    values: list[str] = []
    source = SEED.read_text(encoding="utf-8")
    for statement in source.split(";"):
        if "app_signin_config" not in statement or "ARRAY[" not in statement:
            continue
        for match in re.finditer(r"ARRAY\[(.*?)\]\s*::\s*text\[\]", statement, re.S):
            values.extend(re.findall(r"'((?:[^']|'')*)'", match.group(1)))
    return [value.replace("''", "'") for value in values]


def main() -> int:
    registry = yaml.safe_load(REGISTRY.read_text(encoding="utf-8")) or {}
    methods = registry.get("methods") or []
    errors: list[str] = []

    if not methods:
        fail("signin-methods.yaml: methods 不能为空")
        return 1

    canonical: set[str] = set()
    alias_owner: dict[str, str] = {}
    for entry in methods:
        if not isinstance(entry, dict):
            errors.append("每个 method 必须是映射")
            continue
        key = str(entry.get("key") or "").strip()
        if not key:
            errors.append("存在空 key")
            continue
        if key != key.strip() or not key[:1].islower() or "_" in key:
            errors.append(f"{key}: 规范键必须是前端 camelCase（首字符小写、无下划线）")
        if key in canonical:
            errors.append(f"{key}: 规范键重复")
        canonical.add(key)
        for flag in ("password_based", "local_credential", "tab"):
            if not isinstance(entry.get(flag), bool):
                errors.append(f"{key}: 必须显式声明布尔 {flag}（不允许缺省继承）")
        if not entry.get("legacy_aliases"):
            errors.append(f"{key}: 未声明 legacy_aliases")
        for alias in normalized_aliases(entry):
            owner = alias_owner.get(alias)
            if owner and owner != key:
                errors.append(f"别名 {alias!r} 同时归属 {owner} 与 {key}")
            alias_owner[alias] = key

    # 生成物零差异：生成器是唯一写入方，手改或漏跑都会在这里暴露。
    result = subprocess.run(
        [sys.executable, str(GENERATOR), "--check"],
        cwd=ROOT,
        capture_output=True,
        text=True,
    )
    if result.returncode != 0:
        errors.append(
            "生成物与注册表不一致：运行 python3 scripts/gen_signin_methods.py"
            + (f"（{result.stdout.strip()}）" if result.stdout.strip() else "")
        )

    go_source = GO_OUT.read_text(encoding="utf-8") if GO_OUT.exists() else ""
    ts_source = TS_OUT.read_text(encoding="utf-8") if TS_OUT.exists() else ""
    if not go_source:
        errors.append("缺少 Go 生成物 internal/domain/applications/signin_methods_generated.go")
    if not ts_source:
        errors.append("缺少 TS 生成物 web/src/shared/lib/signin-methods.generated.ts")

    for key in sorted(canonical):
        if go_source and f'= "{key}"' not in go_source:
            errors.append(f"Go 生成物缺少规范键常量 {key}")
        if ts_source and f'"{key}"' not in ts_source:
            errors.append(f"TS 生成物缺少规范键 {key}")
    for alias, key in sorted(alias_owner.items()):
        if go_source and not re.search(
            rf'"{re.escape(alias)}"\s*:\s*SigninMethod', go_source
        ):
            errors.append(f"Go 别名表缺少 {alias!r} → {key}")
        if ts_source and not re.search(
            rf'(?:"{re.escape(alias)}"|(?<![A-Za-z0-9_$]){re.escape(alias)})\s*:\s*"{re.escape(key)}"',
            ts_source,
        ):
            errors.append(f"TS 别名表缺少 {alias!r} → {key}")

    tabs = frontend_tab_keys()
    ui_only = {str(item).strip() for item in registry.get("ui_only_methods") or []}
    unknown_tabs = sorted(tabs - canonical - ui_only)
    if unknown_tabs:
        errors.append(
            f"前端 LoginMethodKey 含未登记键：{unknown_tabs}（规范键之外只允许 ui_only_methods 声明的子模式）"
        )

    seed_values = seed_signin_methods()
    unmapped = sorted({value for value in seed_values if value.strip().lower() not in alias_owner})
    if unmapped:
        errors.append(f"种子 signin_methods 取值无法映射到规范键：{unmapped}")

    if errors:
        for error in errors:
            fail(error)
        return 1

    print(
        f"OK: signin-methods registry covers {len(canonical)} methods / "
        f"{len(alias_owner)} aliases; frontend tab keys {sorted(tabs)}; "
        f"seed values {len(seed_values)} all mapped"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())

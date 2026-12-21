#!/usr/bin/env python3
"""门禁：携带 revision 的请求 DTO 必须由 `*WithRevision` handler 处理。

DES-014 的并发契约要求「客户端回传 revision → 服务端回填新 revision」。只要
请求 DTO 接受了 revision，响应就必须把写入后的 revision 返回给调用方，否则
前端无法刷新基线，乐观锁形同虚设。实现约定是 handler 走 `XxxWithRevision`
（返回新 revision）而不是只返回 error 的旧方法。

扫描范围：internal/transport/http/** 的非测试 Go 文件。
判定规则：
  1. 结构体字段含 `json:"revision"` → 该结构体是 revision DTO；
  2. 同包内以该 DTO 作为入参的 handler 方法（`func (h Handler) ...`）：
     - 方法名以 `WithRevision` 结尾，或
     - 方法体内调用了 `*WithRevision(`。
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SCAN_ROOT = ROOT / "internal" / "transport" / "http"

STRUCT_PATTERN = re.compile(r"type\s+(\w+)\s+struct\s*\{", re.MULTILINE)
METHOD_PATTERN = re.compile(
    r"func\s+\((?P<receiver>\w+)\s+\*?(?P<type>\w+)\)\s+(?P<name>\w+)\s*\((?P<args>[^)]*)\)(?P<returns>[^{]*)\{",
    re.MULTILINE,
)
REVISION_FIELD = re.compile(r'json:"revision[,"]')

# 存量基线（冻结清单）：这些 handler 的 Patch DTO 早已接受 revision，但响应
# 直接返回完整资源（含 revision），因此不强制改造成 *WithRevision。基线只允许
# 收缩：新增的 revision DTO handler 必须走 *WithRevision 或直接回填 revision。
BASELINE: set[tuple[str, str]] = {
    ("internal/transport/http/api/v1/actions/handler.go", "UpdateActionStatus"),
    ("internal/transport/http/api/v1/adapters/handler.go", "Patch"),
    ("internal/transport/http/api/v1/agents/handler.go", "Patch"),
    ("internal/transport/http/api/v1/coupons/handler.go", "Patch"),
    ("internal/transport/http/api/v1/enforcers/handler.go", "Patch"),
    ("internal/transport/http/api/v1/entries/handler.go", "Patch"),
    ("internal/transport/http/api/v1/forms/handler.go", "Patch"),
    ("internal/transport/http/api/v1/identitypools/handler.go", "SetAccountStatus"),
    ("internal/transport/http/api/v1/identitypools/handler.go", "RotateAccountSecret"),
    ("internal/transport/http/api/v1/identitypools/handler.go", "DeleteAccount"),
    ("internal/transport/http/api/v1/keys/handler.go", "Patch"),
    ("internal/transport/http/api/v1/ldaps/handler.go", "Patch"),
    ("internal/transport/http/api/v1/mcpservers/handler.go", "Patch"),
    ("internal/transport/http/api/v1/models/handler.go", "Patch"),
    ("internal/transport/http/api/v1/orders/handler.go", "Patch"),
    ("internal/transport/http/api/v1/payments/handler.go", "Patch"),
    ("internal/transport/http/api/v1/payments/handler.go", "InvoicePayment"),
    ("internal/transport/http/api/v1/plans/handler.go", "Patch"),
    ("internal/transport/http/api/v1/pricings/handler.go", "Patch"),
    ("internal/transport/http/api/v1/privacy/handler.go", "Transition"),
    ("internal/transport/http/api/v1/products/handler.go", "Patch"),
    ("internal/transport/http/api/v1/radiusaccountings/handler.go", "Patch"),
    ("internal/transport/http/api/v1/risk/handler.go", "ReviewDecision"),
    ("internal/transport/http/api/v1/risk/handler.go", "SubmitAppeal"),
    ("internal/transport/http/api/v1/risk/handler.go", "ResolveAppeal"),
    ("internal/transport/http/api/v1/risk/handler.go", "TransitionGovernance"),
    ("internal/transport/http/api/v1/subscriptions/handler.go", "Patch"),
    ("internal/transport/http/api/v1/syncers/handler.go", "Patch"),
    ("internal/transport/http/api/v1/tickets/handler.go", "Patch"),
    ("internal/transport/http/api/v1/transactions/handler.go", "Patch"),
    ("internal/transport/http/api/v1/webhooks/handler.go", "Patch"),
}


def struct_blocks(source: str) -> list[tuple[str, str]]:
    """返回 [(结构体名, 结构体正文)]。"""
    blocks: list[tuple[str, str]] = []
    for match in STRUCT_PATTERN.finditer(source):
        depth = 1
        index = match.end()
        while index < len(source) and depth > 0:
            char = source[index]
            if char == "{":
                depth += 1
            elif char == "}":
                depth -= 1
            index += 1
        blocks.append((match.group(1), source[match.end() : index - 1]))
    return blocks


def method_bodies(source: str) -> list[tuple[str, str, str, str]]:
    """返回 [(方法名, 参数表, 返回类型, 方法体)]。"""
    methods: list[tuple[str, str, str, str]] = []
    for match in METHOD_PATTERN.finditer(source):
        depth = 1
        index = match.end()
        while index < len(source) and depth > 0:
            char = source[index]
            if char == "{":
                depth += 1
            elif char == "}":
                depth -= 1
            index += 1
        methods.append(
            (
                match.group("name"),
                match.group("args"),
                (match.group("returns") or "").strip(),
                source[match.end() : index - 1],
            )
        )
    return methods


def main() -> int:
    violations: list[str] = []
    checked = 0

    for path in sorted(SCAN_ROOT.rglob("*.go")):
        if path.name.endswith("_test.go"):
            continue
        source = path.read_text(encoding="utf-8")
        if "revision" not in source:
            continue
        revision_dtos = {name for name, body in struct_blocks(source) if REVISION_FIELD.search(body)}
        if not revision_dtos:
            continue
        for name, args, returns, body in method_bodies(source):
            if not any(dto in args for dto in revision_dtos):
                continue
            checked += 1
            # 直接核验：handler 自己就是 WithRevision，或调用了某个 *WithRevision。
            if name.endswith("WithRevision") or re.search(r"\w+WithRevision\(", body):
                continue
            # 允许把新 revision 直接返回（返回类型含 int64）而非走 WithRevision 包装，
            # 前提是方法体确实回填了 revision 值。
            if "int64" in returns and "revision" in body:
                continue
            violations.append(
                (
                    str(path.relative_to(ROOT)),
                    name,
                    args,
                )
            )

    unexpected = [item for item in violations if (item[0], item[1]) not in BASELINE]
    baselined = len(violations) - len(unexpected)

    if unexpected:
        print("FAIL: revision DTO 的 handler 未回填 revision", file=sys.stderr)
        for path, name, args in unexpected:
            print(
                f"  - {path}: handler {name}({args}) 接受 revision DTO 但未走 *WithRevision，"
                "也未返回写入后的 revision",
                file=sys.stderr,
            )
        return 1

    print(
        f"OK: {checked} 个 revision DTO handler 均走 *WithRevision 或直接回填 revision"
        f"（存量基线 {baselined} 条，只允许收缩）"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())

#!/usr/bin/env python3
"""核查并修复 `casbin_rules` 中的错位策略行（OPEN-API-126 / E2E F6）。

Why this exists
---------------
F6 的写入缺陷把策略类型当成规则首列落库：`ptype='p'` 但 `v0='p'`，真正的
sub 被挤到 v1、动作列被挤出，读路径按域对齐后永远匹配不到这条授权。代码侧
写入已改为按命名策略（`AddNamedPolicy` / `AddNamedGroupingPolicy`）写
`v0..v3`，但**已经写错的历史行不会随发布消失**：它们既不对应任何有效策略，
也无法用现有 API 精确删除（API 按修复后的形状匹配），只会持续占用策略空间，
并在主体恰好叫 `p`/`g` 时给出无意义的放行。

F1 指标 `guliangiam_casbin_policy_load_skipped_rows_total` 只统计
`unknown_ptype` 与 `trimmed_tail`；F6 形状的错位行 ptype 合法、列数也正好是
模型元数，加载期不会告警。因此存量必须靠本脚本的 SQL 核查发现，不能靠指标。

判定口径（与 OPEN-API-126 一致）
--------------------------------
    ptype ~ '^p[0-9]*$' AND (v0 IN ('p','g') OR v0 ~ '^[pg][0-9]+$')

即「p 系列 ptype + v0 本身就是 p/g 类型名」，覆盖 `p`、`p2`、`g2` 等 shifted
形状。默认只读：输出计数、样例与授权指纹，发现即 exit 1，可直接做门禁。

修复口径
--------
`--repair` 是破坏性动作，因此三重约束：①强制 `pg_dump` 数据段 + 同库快照表
备份，任一失败即中止；②必须按提示输入确认串（非交互用 `--confirm` 精确匹配）；
③修复后必须用 `--expect` 做 `Enforce` 验收，否则以 exit 3 报告「已删除但未验
收」。脚本**不推断**域/动作，不会自行重建授权——正确的授权必须先用 API 重存，
脚本只负责删除错位行并验证重存结果；删除前不改动任何非错位行，删除后比对
「非错位行指纹」必须与修复前一致，否则判失败并提示 `--restore-from`。

g 段重存说明（数据库工程师结论）：旧版写入只可能落在 p 段，但 `pType` 可以传
`g`，形成 `ptype='p'` 且 `v0='g'` 的行——本判定式的 `v0 IN ('p','g')` 已覆盖，
不需要额外的 g 段开关。重存时用 `pType:"g"` 经 API 写回，脚本只删除错位行，
不会把 `g` 行改写成 `p` 行。

Usage:
    python3 scripts/dev/check-casbin-misaligned-policies.py \
        --dsn "$DATABASE_URL" [--sample 20] [--json]

    # 修复（先备份、再确认、最后 Enforce 验收；g 行重存用 pType:"g"）
    python3 scripts/dev/check-casbin-misaligned-policies.py \
        --dsn "$DATABASE_URL" --repair \
        --backup-dir /var/backups/casbin-o126 \
        --api-base http://127.0.0.1:8001 --enforcer-id <uuid> \
        --organization built-in \
        --session-cookie "session_id=..." --csrf-token "..." \
        --expect "alice,built-in,users,read=allow"

Exit code:
    0 = 无错位行；`--repair` 已完成且 Enforce 验收通过；未配置 DSN 时的门禁跳过
    1 = 只读核查发现错位行（门禁失败）
    2 = 参数/环境/备份/确认失败，未做任何修改
    3 = 已删除错位行但缺少或未通过 Enforce 验收（需人工处置，可 --restore-from）

未配置 DSN 时默认以 `[SKIP]` 退出 0（verify-docs 本地无库仍可运行）；设置
`REQUIRE_CASBIN_ALIGNMENT_CHECK=1` 转为 exit 2，供 CI 强制要求真实核查。
DSN 优先级：`--dsn` > `DATABASE_URL` > `SQL_CHECK_DSN` > `POSTGRES_DSN`。

输入：`DATABASE_URL`/`--dsn` 指向的 PostgreSQL（表 `guliangiam.casbin_rules`）
输出：计数/样例/指纹（默认文本，`--json` 为机器可读）；修复时输出备份路径与
      Enforce 逐条结果
--check 行为：默认即只读核查；发现错位行 exit 1
消费方：数据库工程师核查记录、OPEN-API-126 闭环证据、运维巡检
"""

from __future__ import annotations

import argparse
import datetime as _dt
import json
import os
import shutil
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request
import uuid
from dataclasses import dataclass, field
from typing import Any, Iterable, Sequence

SCHEMA = "guliangiam"
TABLE = "casbin_rules"
QUALIFIED_TABLE = f'"{SCHEMA}".{TABLE}'

# 错位口径：p 系列 ptype + v0 自身就是 p/g 类型名（F6 shifted 形状）。
MISALIGNED_PREDICATE = "ptype ~ '^p[0-9]*$' AND (v0 IN ('p','g') OR v0 ~ '^[pg][0-9]+$')"

# 授权指纹覆盖 v0..v5，按 id 排序，保证跨次运行稳定可 diff。
FINGERPRINT_COLUMNS = "ptype || '|' || v0 || '|' || v1 || '|' || v2 || '|' || v3 || '|' || coalesce(v4, '') || '|' || coalesce(v5, '')"

EXIT_OK = 0
EXIT_FOUND = 1
EXIT_REFUSED = 2
EXIT_UNVERIFIED = 3


class ScriptError(RuntimeError):
    """参数、环境或备份失败：任何情况下都不得留下部分修复。"""


# ---------------------------------------------------------------------------
# 纯函数（单元测试覆盖，不依赖数据库）
# ---------------------------------------------------------------------------


def db_name_from_dsn(dsn: str) -> str:
    """从 DSN 里取出库名；无法解析时返回空串（由调用方判为不可信）。"""
    if not dsn:
        return ""
    parsed = urllib.parse.urlparse(dsn)
    path = (parsed.path or "").lstrip("/")
    return urllib.parse.unquote(path)


def is_isolated_db(name: str) -> bool:
    """库名必须带 _verify/_integration 后缀，避免误伤开发库或共享库。"""
    return "_verify" in name or "_integration" in name


def count_sql() -> str:
    return f"SELECT count(*) FROM {QUALIFIED_TABLE} WHERE {MISALIGNED_PREDICATE}"


def sample_sql(limit: int) -> str:
    return (
        "SELECT id::text, ptype, v0, v1, v2, v3, coalesce(v4, ''), coalesce(v5, '') "
        f"FROM {QUALIFIED_TABLE} WHERE {MISALIGNED_PREDICATE} ORDER BY id LIMIT {int(limit)}"
    )


def ptype_counts_sql() -> str:
    return f"SELECT ptype, count(*) FROM {QUALIFIED_TABLE} GROUP BY ptype ORDER BY ptype"


def table_count_sql() -> str:
    return f"SELECT count(*) FROM {QUALIFIED_TABLE}"


def fingerprint_sql(exclude_misaligned: bool) -> str:
    """整表或「排除错位行」的授权指纹：后者用于证明修复未动其他授权。"""
    where = f" WHERE NOT ({MISALIGNED_PREDICATE})" if exclude_misaligned else ""
    return (
        f"SELECT coalesce(md5(string_agg({FINGERPRINT_COLUMNS}, E'\\n' ORDER BY id)), '') "
        f"FROM {QUALIFIED_TABLE}{where}"
    )


def delete_sql() -> str:
    return f"DELETE FROM {QUALIFIED_TABLE} WHERE {MISALIGNED_PREDICATE}"


def confirmation_token(db_name: str, rows: int) -> str:
    """交互确认串：带库名与行数，避免在错误的库上确认。"""
    return f"REPAIR {db_name} {rows}"


def confirm_matches(expected: str, provided: str | None) -> bool:
    return provided is not None and provided.strip() == expected


def parse_expect(spec: str) -> dict[str, Any]:
    """把 `sub,dom,obj,act=allow|deny` 解析成 Enforce 请求。"""
    if "=" not in spec:
        raise ScriptError(f"--expect 需形如 sub,dom,obj,act=allow，收到 {spec!r}")
    fields, expected = spec.rsplit("=", 1)
    values = [part.strip() for part in fields.split(",")]
    if len(values) != 4 or any(v == "" for v in values):
        raise ScriptError(f"--expect 需要 4 个非空字段 sub,dom,obj,act，收到 {fields!r}")
    verdict = expected.strip().lower()
    if verdict not in ("allow", "deny"):
        raise ScriptError(f"--expect 的期望值只能是 allow/deny，收到 {expected!r}")
    return {
        "payload": {"pType": "p", "v0": values[0], "v1": values[1], "v2": values[2], "v3": values[3]},
        "expect": verdict == "allow",
        "spec": spec,
    }


def uuid7() -> str:
    """生成 UUIDv7：服务端幂等键只接受 UUIDv7 / ULID。"""
    millis = int(_dt.datetime.now(tz=_dt.timezone.utc).timestamp() * 1000)
    raw = bytearray(millis.to_bytes(6, "big")) + bytearray(os.urandom(10))
    raw[6] = (raw[6] & 0x0F) | 0x70
    raw[8] = (raw[8] & 0x3F) | 0x80
    hexed = raw.hex()
    return f"{hexed[0:8]}-{hexed[8:12]}-{hexed[12:16]}-{hexed[16:20]}-{hexed[20:32]}"


@dataclass
class Audit:
    db_name: str
    misaligned: int = 0
    total_rows: int = 0
    samples: list[list[str]] = field(default_factory=list)
    ptype_counts: list[tuple[str, int]] = field(default_factory=list)
    fingerprint_all: str = ""
    fingerprint_other: str = ""

    def as_dict(self) -> dict[str, Any]:
        return {
            "database": self.db_name,
            "misaligned_rows": self.misaligned,
            "total_rows": self.total_rows,
            "samples": self.samples,
            "ptype_counts": [{"ptype": p, "rows": n} for p, n in self.ptype_counts],
            "fingerprint_all": self.fingerprint_all,
            "fingerprint_other": self.fingerprint_other,
        }

    def render(self) -> str:
        lines = [
            f"database            : {self.db_name}",
            f"table               : {SCHEMA}.{TABLE}",
            f"total_rows          : {self.total_rows}",
            f"misaligned_rows     : {self.misaligned}",
            f"ptype_counts        : " + ", ".join(f"{p}={n}" for p, n in self.ptype_counts),
            f"fingerprint_all     : {self.fingerprint_all}",
            f"fingerprint_other   : {self.fingerprint_other}",
        ]
        if self.samples:
            lines.append("samples (id|ptype|v0|v1|v2|v3|v4|v5):")
            lines.extend("  " + "|".join(row) for row in self.samples)
        return "\n".join(lines)


# ---------------------------------------------------------------------------
# psql / HTTP 执行层
# ---------------------------------------------------------------------------


def _psql(dsn: str, sql: str) -> list[list[str]]:
    if shutil.which("psql") is None:
        raise ScriptError("未找到 psql（需要 PostgreSQL 客户端）")
    completed = subprocess.run(
        ["psql", dsn, "-X", "-q", "-tA", "-F", "\x1f", "-v", "ON_ERROR_STOP=1", "-c", sql],
        capture_output=True,
        text=True,
    )
    if completed.returncode != 0:
        raise ScriptError(f"psql 执行失败: {completed.stderr.strip() or completed.stdout.strip()}")
    rows: list[list[str]] = []
    for line in completed.stdout.splitlines():
        if line == "":
            continue
        rows.append(line.split("\x1f"))
    return rows


def _scalar(dsn: str, sql: str) -> str:
    rows = _psql(dsn, sql)
    return rows[0][0] if rows else ""


def audit(dsn: str, sample_limit: int) -> Audit:
    """只读核查：整段包在 `default_transaction_read_only` 里，杜绝误写。"""
    db_name = db_name_from_dsn(dsn)
    read_only = "SET default_transaction_read_only = on; "
    report = Audit(db_name=db_name)
    report.misaligned = int(_scalar(dsn, read_only + count_sql()) or 0)
    report.total_rows = int(_scalar(dsn, read_only + table_count_sql()) or 0)
    report.ptype_counts = [(row[0], int(row[1])) for row in _psql(dsn, read_only + ptype_counts_sql())]
    report.fingerprint_all = _scalar(dsn, read_only + fingerprint_sql(False))
    report.fingerprint_other = _scalar(dsn, read_only + fingerprint_sql(True))
    if report.misaligned > 0:
        report.samples = _psql(dsn, read_only + sample_sql(sample_limit))
    return report


def _pg_dump_data(dsn: str, destination: str) -> None:
    if shutil.which("pg_dump") is None:
        raise ScriptError("未找到 pg_dump（备份是 --repair 的强制前置）")
    with open(destination, "w", encoding="utf-8") as handle:
        completed = subprocess.run(
            ["pg_dump", dsn, "-t", f"{SCHEMA}.{TABLE}", "--data-only", "--column-inserts"],
            stdout=handle,
            stderr=subprocess.PIPE,
            text=True,
        )
    if completed.returncode != 0:
        raise ScriptError(f"pg_dump 失败: {completed.stderr.strip()}")
    if os.path.getsize(destination) == 0:
        raise ScriptError("pg_dump 产出为空，拒绝继续")


def _snapshot_table(dsn: str, snapshot: str, expected_rows: int) -> None:
    _psql(dsn, f'CREATE TABLE "{SCHEMA}".{snapshot} AS SELECT * FROM {QUALIFIED_TABLE}')
    rows = int(_scalar(dsn, f'SELECT count(*) FROM "{SCHEMA}".{snapshot}') or 0)
    if rows != expected_rows:
        raise ScriptError(f"快照表行数 {rows} 与源表 {expected_rows} 不一致，拒绝继续")


def _delete_misaligned_counted(dsn: str) -> int:
    """单事务删除并返回实际删除行数（DELETE 的 row_count 通过 CTE 回传）。"""
    sql = (
        "BEGIN; WITH deleted AS (" + delete_sql() + " RETURNING 1) "
        "SELECT count(*) FROM deleted; COMMIT;"
    )
    rows = _psql(dsn, sql)
    values = [row[0] for row in rows if row and row[0].isdigit()]
    return int(values[0]) if values else 0


def _restore_from_snapshot(dsn: str, snapshot: str) -> int:
    sql = (
        "BEGIN; WITH restored AS ("
        f'INSERT INTO {QUALIFIED_TABLE} SELECT s.* FROM "{SCHEMA}".{snapshot} s '
        f"WHERE NOT EXISTS (SELECT 1 FROM {QUALIFIED_TABLE} t WHERE t.id = s.id) RETURNING 1) "
        "SELECT count(*) FROM restored; COMMIT;"
    )
    rows = _psql(dsn, sql)
    values = [row[0] for row in rows if row and row[0].isdigit()]
    return int(values[0]) if values else 0


def _post_json(url: str, payload: dict[str, Any], headers: dict[str, str]) -> dict[str, Any]:
    request = urllib.request.Request(
        url,
        data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json", **headers},
        method="POST",
    )
    try:
        with urllib.request.urlopen(request, timeout=15) as response:
            body = response.read().decode("utf-8")
    except urllib.error.HTTPError as error:
        detail = error.read().decode("utf-8", "replace")
        raise ScriptError(f"POST {url} 返回 {error.code}: {detail}") from error
    except urllib.error.URLError as error:
        raise ScriptError(f"POST {url} 失败: {error.reason}") from error
    try:
        return json.loads(body) if body else {}
    except json.JSONDecodeError as error:
        raise ScriptError(f"POST {url} 响应不是 JSON: {body[:200]}") from error


def enforce_acceptance(
    api_base: str,
    enforcer_id: str,
    organization: str,
    expectations: Sequence[dict[str, Any]],
    session_cookie: str | None,
    bearer: str | None,
    csrf_token: str | None,
) -> list[str]:
    """逐条调用管理面 `/enforce`，返回失败描述（空表示全部符合预期）。"""
    failures: list[str] = []
    base = api_base.rstrip("/")
    query = f"?organizationId={urllib.parse.quote(organization)}" if organization else ""
    url = f"{base}/api/v1/enforcers/{urllib.parse.quote(enforcer_id)}/enforce{query}"
    headers: dict[str, str] = {}
    if bearer:
        headers["Authorization"] = f"Bearer {bearer}"
    cookie_header = session_cookie or ""
    # 双提交校验要求 X-CSRF-Token 与 csrf_token Cookie 同时存在且相等；
    # 只发 Header 不发 Cookie 会被网关判 403。
    if csrf_token and "csrf_token=" not in cookie_header:
        cookie_header = f"{cookie_header}; csrf_token={csrf_token}" if cookie_header else f"csrf_token={csrf_token}"
    if cookie_header:
        headers["Cookie"] = cookie_header
    if csrf_token:
        headers["X-CSRF-Token"] = csrf_token
    for item in expectations:
        # 幂等键按请求生成：同一键配不同 body 会被服务判 409（key reused）。
        payload_headers = dict(headers, **{"Idempotency-Key": uuid7()})
        body = _post_json(url, item["payload"], payload_headers)
        allowed = bool(body.get("allow"))
        state = "PASS" if allowed == item["expect"] else "FAIL"
        print(
            f"  [enforce {state}] {item['spec']} -> allow={allowed} "
            f"(expected {'allow' if item['expect'] else 'deny'})"
        )
        if allowed != item["expect"]:
            failures.append(item["spec"])
    return failures


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------


def _parse_args(argv: Sequence[str] | None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="核查/修复 casbin_rules 中 ptype 被写入 v0 的错位策略行（OPEN-API-126）",
    )
    parser.add_argument(
        "--dsn",
        default=(
            os.environ.get("DATABASE_URL")
            or os.environ.get("SQL_CHECK_DSN")
            or os.environ.get("POSTGRES_DSN", "")
        ),
        help="PostgreSQL DSN（默认 DATABASE_URL > SQL_CHECK_DSN > POSTGRES_DSN）",
    )
    parser.add_argument("--sample", type=int, default=20, help="样例行数上限（默认 20）")
    parser.add_argument("--json", action="store_true", help="以 JSON 输出核查结果")
    parser.add_argument("--repair", action="store_true", help="删除错位行（强制备份 + 交互确认 + Enforce 验收）")
    parser.add_argument("--backup-dir", default="", help="备份目录（默认 ./casbin-repair-<UTC 时间戳>）")
    parser.add_argument("--confirm", default=None, help="非交互确认串，必须等于提示给出的内容")
    parser.add_argument("--allow-non-isolated-db", action="store_true", help="允许在库名不含 _verify/_integration 的库上修复")
    parser.add_argument("--api-base", default="", help="管理面基址，例如 http://127.0.0.1:8001")
    parser.add_argument("--enforcer-id", default="", help="执行 Enforce 的 enforcer id")
    parser.add_argument("--organization", default="", help="organizationId 查询参数（slug 或 UUID）")
    parser.add_argument("--session-cookie", default="", help="Cookie 头内容，例如 session_id=...")
    parser.add_argument("--bearer", default="", help="Bearer 令牌（与 cookie 二选一）")
    parser.add_argument("--csrf-token", default="", help="X-CSRF-Token（会话 Cookie 认证时需要）")
    parser.add_argument("--expect", action="append", default=[], help="sub,dom,obj,act=allow|deny，可重复")
    parser.add_argument("--restore-from", default="", help="从快照表恢复（只补缺失 id），用于回滚")
    return parser.parse_args(argv)


def _require_dsn(dsn: str) -> str:
    dsn = (dsn or "").strip()
    if not dsn:
        raise ScriptError("缺少 DSN：请用 --dsn 或 DATABASE_URL 指定 PostgreSQL 连接串")
    return dsn


def _run_restore(dsn: str, snapshot: str) -> int:
    if not snapshot:
        raise ScriptError("--restore-from 需要快照表名")
    restored = _restore_from_snapshot(dsn, snapshot)
    print(f"已从 {SCHEMA}.{snapshot} 恢复 {restored} 行（仅补缺失 id）")
    return EXIT_OK


def _run_repair(args: argparse.Namespace, dsn: str, before: Audit) -> int:
    db_name = before.db_name or "<unknown>"
    if not is_isolated_db(db_name) and not args.allow_non_isolated_db:
        raise ScriptError(
            f"拒绝在库 {db_name!r} 上修复：库名不含 _verify/_integration。"
            "确认目标无误后加 --allow-non-isolated-db"
        )

    stamp = _dt.datetime.now(tz=_dt.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    backup_dir = args.backup_dir or os.path.join(os.getcwd(), f"casbin-repair-{stamp}")
    try:
        os.makedirs(backup_dir, exist_ok=True)
    except OSError as error:
        raise ScriptError(f"无法创建备份目录 {backup_dir}: {error}") from error
    dump_path = os.path.join(backup_dir, f"{TABLE}-{stamp}.sql")
    snapshot = f"{TABLE}_bak_o126_{stamp.lower()}"

    print(f"备份数据段 : {dump_path}")
    _pg_dump_data(dsn, dump_path)
    print(f"备份快照表 : {SCHEMA}.{snapshot}")
    _snapshot_table(dsn, snapshot, before.total_rows)
    print(f"备份完成   : {dump_path}（{os.path.getsize(dump_path)} 字节）+ 快照 {before.total_rows} 行")

    token = confirmation_token(db_name, before.misaligned)
    if sys.stdin.isatty() and not args.confirm:
        print(f"即将删除 {before.misaligned} 行错位策略。输入 {token} 继续：", end="", flush=True)
        provided = sys.stdin.readline()
    else:
        provided = args.confirm
    if not confirm_matches(token, provided):
        raise ScriptError(f"确认串不匹配，未做任何修改。期望：{token}")

    deleted = _delete_misaligned_counted(dsn)
    if deleted != before.misaligned:
        raise ScriptError(f"删除行数 {deleted} 与核查 {before.misaligned} 不一致，请用快照 {snapshot} 复核")

    after = audit(dsn, args.sample)
    print(f"删除完成   : {deleted} 行；复核错位行 = {after.misaligned}")
    if after.misaligned != 0:
        print(f"[FAIL] 仍有 {after.misaligned} 行错位策略，请从 {snapshot} 恢复后排查")
        return EXIT_UNVERIFIED
    if after.fingerprint_other != before.fingerprint_other:
        print(
            "[FAIL] 非错位行授权指纹发生变化，修复越界。"
            f"用 --restore-from {snapshot} 回滚（修复前指纹 {before.fingerprint_other}）"
        )
        return EXIT_UNVERIFIED
    print(f"指纹校验   : 非错位行授权指纹未变（{after.fingerprint_other}）")

    expectations = [parse_expect(spec) for spec in args.expect]
    if not expectations:
        print("[UNVERIFIED] 未提供 --expect，未执行 Enforce 验收；修复结果尚未闭环")
        print(f"  可用 --restore-from {snapshot} 回滚，或补跑带 --expect 的 Enforce 验收")
        return EXIT_UNVERIFIED
    if not args.api_base or not args.enforcer_id:
        print("[UNVERIFIED] 缺少 --api-base/--enforcer-id，无法执行 Enforce 验收")
        return EXIT_UNVERIFIED

    print(f"Enforce 验收: {args.api_base} enforcer={args.enforcer_id}")
    failures = enforce_acceptance(
        api_base=args.api_base,
        enforcer_id=args.enforcer_id,
        organization=args.organization,
        expectations=expectations,
        session_cookie=args.session_cookie or None,
        bearer=args.bearer or None,
        csrf_token=args.csrf_token or None,
    )
    if failures:
        print(f"[FAIL] Enforce 验收未通过：{', '.join(failures)}")
        print(f"  若授权确实丢失，用 --restore-from {snapshot} 回滚后重新经 API 重存")
        return EXIT_UNVERIFIED
    print("修复完成   : 错位行已清除，Enforce 验收通过")
    return EXIT_OK


def main(argv: Sequence[str] | None = None) -> int:
    args = _parse_args(argv)
    try:
        if not (args.dsn or "").strip():
            # 本地/无库 CI 也要能跑 verify-docs：默认跳过并说明原因，而不是把
            # 「环境缺库」伪装成核查失败。需要强制证据时置 REQUIRE_CASBIN_ALIGNMENT_CHECK=1。
            message = "缺少 DSN：请用 --dsn 或 DATABASE_URL 指定 PostgreSQL 连接串"
            if os.environ.get("REQUIRE_CASBIN_ALIGNMENT_CHECK") == "1":
                raise ScriptError(message)
            print(f"[SKIP] {message}（REQUIRE_CASBIN_ALIGNMENT_CHECK=1 可强制失败）", file=sys.stderr)
            return EXIT_OK
        dsn = _require_dsn(args.dsn)
        if args.restore_from:
            return _run_restore(dsn, args.restore_from)

        report = audit(dsn, args.sample)
        if args.json:
            print(json.dumps(report.as_dict(), ensure_ascii=False, indent=2))
        else:
            print(report.render())

        if not args.repair:
            if report.misaligned:
                print(f"[FAIL] 发现 {report.misaligned} 行错位策略（OPEN-API-126）")
                return EXIT_FOUND
            print("[PASS] 未发现错位策略行")
            return EXIT_OK

        if report.misaligned == 0:
            print("[PASS] 无错位行，无需修复")
            return EXIT_OK
        print(f"[REPAIR] 目标库 {report.db_name}，错位行 {report.misaligned}")
        return _run_repair(args, dsn, report)
    except ScriptError as error:
        print(f"[ERROR] {error}", file=sys.stderr, flush=True)
        return EXIT_REFUSED


if __name__ == "__main__":
    sys.exit(main())

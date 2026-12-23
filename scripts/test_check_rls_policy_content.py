"""check-rls-policy-content.py 的单元测试 — 运行时查询失败关闭与逐表 FORCE 齐平。

输入：check-rls-policy-content 模块 + 伪造的 psql 结果 / 临时 SQL 目录
输出：unittest 通过/失败
--check 行为：无 --check；单元测试
消费方：独立测试文件；`python3 scripts/test_check_rls_policy_content.py`
"""

from __future__ import annotations

import importlib.util
import json
import subprocess
import tempfile
import unittest
from pathlib import Path

_MODULE_PATH = Path(__file__).resolve().with_name("check-rls-policy-content.py")
_SPEC = importlib.util.spec_from_file_location("check_rls_policy_content", _MODULE_PATH)
assert _SPEC is not None and _SPEC.loader is not None
gate = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(gate)

GOOD_ROW = "user_credentials|user_credentials_owner_org|((organization_id)::text = current_setting('guliangiam.org_id'::text, true))|"
TRUE_ROW = "orders|orders_allow_all|TRUE|"
FORCE_A = 'ALTER TABLE guliangiam.a ENABLE ROW LEVEL SECURITY;\nALTER TABLE guliangiam.a FORCE ROW LEVEL SECURITY;\n'


def fake_run(returncode=0, stdout="", stderr=""):
    def _run(*args, **kwargs):
        return subprocess.CompletedProcess(args, returncode, stdout, stderr)

    return _run


def raising_run(exc):
    def _run(*args, **kwargs):
        raise exc

    return _run


class CheckDbFailClose(unittest.TestCase):
    def test_query_failure_is_blocked_not_passed(self):
        violations, blocked = gate.check_db("postgres://invalid/db", run=fake_run(1, "", "FATAL: database does not exist"))
        self.assertEqual([], violations)
        self.assertEqual(1, len(blocked))
        self.assertIn("rc=1", blocked[0][2])
        self.assertIn("database does not exist", blocked[0][2])

    def test_empty_result_is_blocked(self):
        violations, blocked = gate.check_db("postgres://db", run=fake_run(0, "   \n", ""))
        self.assertEqual([], violations)
        self.assertEqual(1, len(blocked))

    def test_malformed_rows_are_blocked(self):
        violations, blocked = gate.check_db("postgres://db", run=fake_run(0, "a|b\n", ""))
        self.assertEqual([], violations)
        self.assertEqual(1, len(blocked))

    def test_missing_psql_binary_is_blocked(self):
        violations, blocked = gate.check_db("postgres://db", run=raising_run(FileNotFoundError("psql")))
        self.assertEqual([], violations)
        self.assertEqual(1, len(blocked))

    def test_timeout_is_blocked(self):
        violations, blocked = gate.check_db("postgres://db", run=raising_run(subprocess.TimeoutExpired("psql", 10)))
        self.assertEqual([], violations)
        self.assertEqual(1, len(blocked))

    def test_forever_true_policy_is_still_a_violation(self):
        violations, blocked = gate.check_db("postgres://db", run=fake_run(0, GOOD_ROW + "\n" + TRUE_ROW + "\n", ""))
        self.assertEqual([], blocked)
        self.assertEqual(1, len(violations))
        self.assertIn("orders", violations[0][0])


# 与 db/postgresql/V34__notification_channel_bindings_notification_channel.sql
# 中三条 AS RESTRICTIVE FOR INSERT 策略一致：pg_policies.qual(USING) 为空，
# 真实租户守卫在 with_check。
INSERT_GUARD_PREDICATE = (
    "organization_id IS NOT NULL OR guliangiam.is_super_admin()"
)
INSERT_ONLY_TABLES = (
    "notification_templates",
    "notification_template_versions",
    "notification_suppressions",
)


def _json_policy(table, name, cmd, qual, with_check):
    return json.dumps([{
        "tablename": table,
        "policyname": name,
        "cmd": cmd,
        "qual": qual,
        "with_check": with_check,
    }])


class Pg18NewlineAndInsertPolicyParsing(unittest.TestCase):
    def test_json_insert_only_policies_with_empty_using_pass(self):
        """主路径：JSON 中三条 INSERT-only 策略空 qual + 真实 WITH CHECK。"""
        payload = json.dumps([
            {
                "tablename": table,
                "policyname": "platform_default_insert_guard",
                "cmd": "INSERT",
                "qual": "",
                # PG18 的 pg_get_expr 在 JSON 字符串里留下转义换行
                "with_check": "organization_id IS NOT NULL\nOR guliangiam.is_super_admin()",
            }
            for table in INSERT_ONLY_TABLES
        ])
        violations, blocked = gate.check_db(
            "postgres://db", run=fake_run(0, payload + "\n", "")
        )
        self.assertEqual([], blocked)
        self.assertEqual([], violations)

    def test_delimited_pg18_wrapped_insert_rows_reconstructed(self):
        """回退路径：5 列分隔符输出，表达式被 PG18 折成多个物理行。"""
        raw = (
            # SELECT 策略：qual 跨行
            "notification_templates|platform_default_select|SELECT|"
            "((organization_id)::text =\n"
            "current_setting('guliangiam.org_id'::text, true))|\n"
            # INSERT-only：qual 空（两个连续 |），with_check 跨行
            "notification_templates|platform_default_insert_guard|INSERT||"
            "organization_id IS NOT NULL OR\n"
            "guliangiam.is_super_admin()\n"
            "notification_suppressions|platform_default_insert_guard|INSERT||"
            "organization_id IS NOT NULL OR\n"
            "guliangiam.is_super_admin()\n"
        )
        records, malformed = gate.parse_policy_payload(raw)
        self.assertEqual([], malformed)
        self.assertEqual(3, len(records))
        cmds = {(r["tablename"], r["cmd"]) for r in records}
        self.assertIn(("notification_templates", "SELECT"), cmds)
        self.assertIn(("notification_templates", "INSERT"), cmds)
        self.assertIn(("notification_suppressions", "INSERT"), cmds)

        violations, blocked = gate.check_db(
            "postgres://db", run=fake_run(0, raw, "")
        )
        self.assertEqual([], blocked)
        self.assertEqual([], violations)

    def test_222_physical_lines_parse_to_37_records(self):
        """事故回放：PG18 把 37 条策略折成 222 个非空物理行，不得按行误判。

        每条记录 = 1 个起始行 + 4 个无分隔符续行 + 1 个收尾行 = 6 物理行，
        37*6 == 222。旧解析器会把绝大多数物理行判成结构异常 BLOCKED。
        """
        chunks = []
        physical_lines = 0
        for i in range(37):
            chunks.append(
                f"tbl_{i}|pol_{i}|ALL|((organization_id IS NOT NULL OR"
            )
            chunks.append("guliangiam.is_super_admin()) AND")
            chunks.append("tenant_active = true AND")
            chunks.append("deleted_at IS NULL AND")
            chunks.append("status = 'active' AND")
            chunks.append("1 = 1)|")
            physical_lines += 6
        self.assertEqual(222, physical_lines)
        raw = "\n".join(chunks)
        self.assertEqual(222, len([ln for ln in raw.split("\n") if ln.strip()]))

        records, malformed = gate.parse_policy_payload(raw)
        self.assertEqual([], malformed)
        self.assertEqual(37, len(records))

        violations, blocked = gate.check_db(
            "postgres://db", run=fake_run(0, raw, "")
        )
        self.assertEqual([], blocked)
        # 每条 qual 剥离 super-admin 后仍含真实租户/状态谓词，不是恒真
        self.assertEqual([], violations)

    def test_insert_with_check_true_is_violation(self):
        payload = _json_policy(
            "rls_regression_insert", "allow_all_insert", "INSERT", "", "TRUE"
        )
        violations, blocked = gate.check_db(
            "postgres://db", run=fake_run(0, payload, "")
        )
        self.assertEqual([], blocked)
        self.assertEqual(1, len(violations))
        self.assertIn("rls_regression_insert", violations[0][0])
        self.assertIn("INSERT", violations[0][2])

    def test_insert_without_any_guard_is_violation(self):
        payload = _json_policy(
            "rls_regression_insert", "guardless_insert", "INSERT", "", ""
        )
        violations, blocked = gate.check_db(
            "postgres://db", run=fake_run(0, payload, "")
        )
        self.assertEqual([], blocked)
        self.assertEqual(1, len(violations))
        self.assertIn("缺少", violations[0][2])

    def test_insert_guard_falling_back_to_using_is_accepted(self):
        # PostgreSQL 语义：INSERT 未定义 WITH CHECK 时回退使用 USING 表达式。
        payload = _json_policy(
            "rls_regression_insert", "using_as_check", "INSERT",
            INSERT_GUARD_PREDICATE, "",
        )
        violations, blocked = gate.check_db(
            "postgres://db", run=fake_run(0, payload, "")
        )
        self.assertEqual([], blocked)
        self.assertEqual([], violations)

    def test_non_insert_empty_qual_still_violation(self):
        # 保留旧 fail-closed：SELECT/ALL 策略空 USING qual 即默认允许。
        payload = _json_policy(
            "rls_regression_select", "empty_using", "SELECT", "", ""
        )
        violations, blocked = gate.check_db(
            "postgres://db", run=fake_run(0, payload, "")
        )
        self.assertEqual([], blocked)
        self.assertEqual(1, len(violations))
        self.assertIn("USING qual 为空", violations[0][2])

    def test_all_policy_with_true_with_check_is_violation(self):
        payload = _json_policy(
            "rls_regression_all", "real_using_true_wc", "ALL",
            "organization_id = current_setting('x')", "TRUE",
        )
        violations, blocked = gate.check_db(
            "postgres://db", run=fake_run(0, payload, "")
        )
        self.assertEqual([], blocked)
        self.assertEqual(1, len(violations))
        self.assertIn("WITH CHECK", violations[0][2])

    def test_wrapped_true_qual_still_caught(self):
        # 归一化不能帮助真实恒真策略逃逸：换行包裹的 TRUE 仍须被抓。
        raw = "rls_regression_all|allow_all|ALL|(\n  TRUE\n)|"
        violations, blocked = gate.check_db(
            "postgres://db", run=fake_run(0, raw, "")
        )
        self.assertEqual([], blocked)
        self.assertEqual(1, len(violations))
        self.assertIn("rls_regression_all", violations[0][0])

    def test_malformed_json_is_blocked(self):
        violations, blocked = gate.check_db(
            "postgres://db", run=fake_run(0, '[{"tablename": ', "")
        )
        self.assertEqual([], violations)
        self.assertEqual(1, len(blocked))
        self.assertIn("JSON", blocked[0][2])

    def test_delimited_orphan_continuation_is_blocked(self):
        records, malformed = gate.parse_policy_payload("  just an expression fragment\n")
        self.assertEqual([], records)
        self.assertEqual(1, len(malformed))


class CheckForceParity(unittest.TestCase):
    def test_same_file_missing_force_is_reported(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "V1__init.sql").write_text(FORCE_A + "ALTER TABLE guliangiam.b ENABLE ROW LEVEL SECURITY;\n")
            hits = gate.check_force_parity(str(root))
        self.assertEqual(1, len(hits))
        self.assertIn("b", hits[0][2])

    def test_force_in_later_migration_is_accepted(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "V1__init.sql").write_text("ALTER TABLE guliangiam.b ENABLE ROW LEVEL SECURITY;\n")
            (root / "V2__force.sql").write_text("ALTER TABLE guliangiam.b FORCE ROW LEVEL SECURITY;\n")
            self.assertEqual([], gate.check_force_parity(str(root)))

    def test_quoted_schema_and_case_normalized(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "V1__init.sql").write_text('ALTER TABLE "guliangiam"."C" ENABLE ROW LEVEL SECURITY;\n')
            hits = gate.check_force_parity(str(root))
        self.assertEqual(1, len(hits))
        self.assertIn("c", hits[0][2])


if __name__ == "__main__":
    unittest.main(verbosity=2)

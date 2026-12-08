"""check-rls-policy-content.py 的单元测试 — 运行时查询失败关闭与逐表 FORCE 齐平。

输入：check-rls-policy-content 模块 + 伪造的 psql 结果 / 临时 SQL 目录
输出：unittest 通过/失败
--check 行为：无 --check；单元测试
消费方：独立测试文件；`python3 scripts/test_check_rls_policy_content.py`
"""

from __future__ import annotations

import importlib.util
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

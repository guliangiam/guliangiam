"""check-casbin-misaligned-policies.py 的单元测试 — 口径、DSN 守卫、确认串与报告。

输入：check-casbin-misaligned-policies 模块（纯函数）
输出：unittest 通过/失败
--check 行为：无 --check；单元测试
消费方：独立测试文件；`python3 scripts/test_check_casbin_misaligned_policies.py`
"""

from __future__ import annotations

import importlib.util
import io
import os
import sys
import unittest
from pathlib import Path
from unittest import mock

_MODULE_PATH = Path(__file__).resolve().with_name("dev").joinpath("check-casbin-misaligned-policies.py")
_SPEC = importlib.util.spec_from_file_location("check_casbin_misaligned_policies", _MODULE_PATH)
assert _SPEC is not None and _SPEC.loader is not None
checker = importlib.util.module_from_spec(_SPEC)
sys.modules[_SPEC.name] = checker
_SPEC.loader.exec_module(checker)


class MisalignedPredicateTest(unittest.TestCase):
    def test_predicate_targets_p_series_ptype_and_shifted_v0(self) -> None:
        predicate = checker.MISALIGNED_PREDICATE
        # p 系列 ptype + v0 自身就是 p/g 类型名：覆盖 shifted 形状（F6）。
        self.assertIn("ptype ~ '^p[0-9]*$'", predicate)
        self.assertIn("v0 IN ('p','g')", predicate)
        self.assertIn("v0 ~ '^[pg][0-9]+$'", predicate)

    def test_delete_sql_and_count_sql_share_the_same_predicate(self) -> None:
        self.assertIn(checker.MISALIGNED_PREDICATE, checker.count_sql())
        self.assertIn(checker.MISALIGNED_PREDICATE, checker.delete_sql())
        # 修复只能删除错位行，绝不能变成无条件 DELETE。
        self.assertNotEqual("DELETE FROM", checker.delete_sql().strip())

    def test_sample_sql_bounds_rows(self) -> None:
        sql = checker.sample_sql(7)
        self.assertIn("LIMIT 7", sql)
        self.assertIn(checker.MISALIGNED_PREDICATE, sql)


class FingerprintTest(unittest.TestCase):
    def test_other_fingerprint_excludes_misaligned_rows(self) -> None:
        self.assertIn("WHERE NOT (", checker.fingerprint_sql(True))
        self.assertNotIn("WHERE NOT (", checker.fingerprint_sql(False))

    def test_fingerprint_orders_by_id_for_stability(self) -> None:
        self.assertIn("ORDER BY id", checker.fingerprint_sql(False))
        # v4/v5 可空，指纹必须归一化，否则 NULL 会让 string_agg 退化为整串 NULL。
        self.assertIn("coalesce(v4, '')", checker.fingerprint_sql(False))


class DsnGuardTest(unittest.TestCase):
    def test_db_name_from_dsn(self) -> None:
        dsn = "postgres://user:p%40ss@127.0.0.1:5432/guliangiam_o126_verify?sslmode=disable"
        self.assertEqual("guliangiam_o126_verify", checker.db_name_from_dsn(dsn))

    def test_db_name_from_empty_dsn(self) -> None:
        self.assertEqual("", checker.db_name_from_dsn(""))

    def test_isolation_guard(self) -> None:
        self.assertTrue(checker.is_isolated_db("guliangiam_o126_verify"))
        self.assertTrue(checker.is_isolated_db("guliangiam_o126_integration"))
        self.assertFalse(checker.is_isolated_db("guliangiam"))
        self.assertFalse(checker.is_isolated_db("guliangiam_dev"))


class ConfirmationTest(unittest.TestCase):
    def test_token_carries_database_and_row_count(self) -> None:
        self.assertEqual("REPAIR guliangiam_a_verify 3", checker.confirmation_token("guliangiam_a_verify", 3))

    def test_confirm_requires_exact_match(self) -> None:
        token = checker.confirmation_token("guliangiam_a_verify", 3)
        self.assertTrue(checker.confirm_matches(token, token))
        self.assertTrue(checker.confirm_matches(token, f"  {token}\n"))
        self.assertFalse(checker.confirm_matches(token, None))
        self.assertFalse(checker.confirm_matches(token, "REPAIR guliangiam_a_verify 4"))
        self.assertFalse(checker.confirm_matches(token, "yes"))


class ParseExpectTest(unittest.TestCase):
    def test_parse_allow(self) -> None:
        parsed = checker.parse_expect("alice,built-in,users,read=allow")
        self.assertEqual({"pType": "p", "v0": "alice", "v1": "built-in", "v2": "users", "v3": "read"}, parsed["payload"])
        self.assertTrue(parsed["expect"])

    def test_parse_deny(self) -> None:
        self.assertFalse(checker.parse_expect("alice,built-in,users,delete=deny")["expect"])

    def test_rejects_malformed_specs(self) -> None:
        for spec in ("alice,built-in,users,read", "alice,built-in,read=allow", "alice,built-in,users=allow", "a,b,c,d=maybe"):
            with self.subTest(spec=spec):
                with self.assertRaises(checker.ScriptError):
                    checker.parse_expect(spec)


class UuidTest(unittest.TestCase):
    def test_uuid7_shape(self) -> None:
        value = checker.uuid7()
        self.assertEqual(36, len(value))
        self.assertEqual("7", value[14])
        self.assertIn(value[19], "89ab")


class ReportTest(unittest.TestCase):
    def test_render_and_dict_cover_counts_samples_fingerprints(self) -> None:
        report = checker.Audit(
            db_name="guliangiam_o126_verify",
            misaligned=1,
            total_rows=23,
            samples=[["id-1", "p", "p", "alice", "users", "read", "", ""]],
            ptype_counts=[("g", 1), ("p", 22)],
            fingerprint_all="aaa",
            fingerprint_other="bbb",
        )
        rendered = report.render()
        self.assertIn("misaligned_rows     : 1", rendered)
        self.assertIn("p=22", rendered)
        self.assertIn("id-1|p|p|alice|users|read", rendered)
        self.assertIn("fingerprint_other   : bbb", rendered)
        payload = report.as_dict()
        self.assertEqual(1, payload["misaligned_rows"])
        self.assertEqual([{"ptype": "g", "rows": 1}, {"ptype": "p", "rows": 22}], payload["ptype_counts"])


class MissingDsnGateTest(unittest.TestCase):
    """verify-docs 在没有数据库的环境下必须跳过而不是红灯；CI 可强制要求真实核查。"""

    def test_missing_dsn_skips_with_exit_zero(self) -> None:
        with mock.patch.dict(os.environ, {"DATABASE_URL": ""}, clear=False), mock.patch(
            "sys.stderr", new=io.StringIO()
        ) as err:
            self.assertEqual(checker.EXIT_OK, checker.main([]))
            self.assertIn("[SKIP]", err.getvalue())

    def test_missing_dsn_fails_when_required(self) -> None:
        env = {"DATABASE_URL": "", "REQUIRE_CASBIN_ALIGNMENT_CHECK": "1"}
        with mock.patch.dict(os.environ, env, clear=False), mock.patch("sys.stderr", new=io.StringIO()):
            self.assertEqual(checker.EXIT_REFUSED, checker.main([]))


if __name__ == "__main__":
    unittest.main()

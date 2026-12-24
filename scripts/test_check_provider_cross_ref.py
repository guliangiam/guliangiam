#!/usr/bin/env python3
"""check-provider-cross-ref.py 的纯函数与真实树锁定测试（GAP-P-02）。"""

import importlib.util
import unittest
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parent
MODULE_PATH = SCRIPTS / "check-provider-cross-ref.py"

spec = importlib.util.spec_from_file_location("check_provider_cross_ref", MODULE_PATH)
mod = importlib.util.module_from_spec(spec)
assert spec.loader is not None
spec.loader.exec_module(mod)


def refs_from(pairs):
    refs: dict[str, set[str]] = {}
    for token, family in pairs:
        refs.setdefault(token, set()).add(family)
    return refs


class EvaluateTest(unittest.TestCase):
    def test_all_resolved_passes_without_baseline(self):
        refs = refs_from([("oidc", "identity"), ("smtp", "notification")])
        result = mod.evaluate(refs, {"oidc", "smtp"}, {})
        self.assertEqual(result["new_unresolved"], [])
        self.assertEqual(result["unresolved"], [])

    def test_new_unresolved_is_reported(self):
        refs = refs_from([("oidc", "identity"), ("mystery_vendor", "captcha")])
        result = mod.evaluate(refs, {"oidc"}, {})
        self.assertEqual(result["unresolved"], ["mystery_vendor"])
        self.assertEqual(result["new_unresolved"], ["mystery_vendor"])

    def test_baselined_unresolved_is_not_new(self):
        refs = refs_from([("wecom_app", "notification")])
        baseline = {
            "wecom_app": {
                "family": "notification",
                "classification": "cross_domain_channel",
                "reason": "x",
            }
        }
        result = mod.evaluate(refs, set(), baseline)
        self.assertEqual(result["unresolved"], ["wecom_app"])
        self.assertEqual(result["new_unresolved"], [])

    def test_resolved_baseline_is_stale(self):
        refs = refs_from([("email", "notification")])
        baseline = {"email": {"family": "notification", "classification": "ui_family_token", "reason": "x"}}
        result = mod.evaluate(refs, {"email"}, baseline)
        self.assertEqual(result["resolved_baseline"], ["email"])

    def test_orphan_baseline_is_stale(self):
        refs = refs_from([("oidc", "identity")])
        baseline = {"gone_token": {"family": "notification", "classification": "ui_family_token", "reason": "x"}}
        result = mod.evaluate(refs, {"oidc"}, baseline)
        self.assertEqual(result["orphan_baseline"], ["gone_token"])

    def test_family_mismatch_reported(self):
        refs = refs_from([("email", "captcha")])
        baseline = {"email": {"family": "notification", "classification": "ui_family_token", "reason": "x"}}
        result = mod.evaluate(refs, set(), baseline)
        self.assertEqual(len(result["family_mismatch"]), 1)
        self.assertIn("email", result["family_mismatch"][0])

    def test_collect_field_refs_reads_kinds_and_kind_ref(self):
        doc = {
            "families": [
                {"family": "f1", "kinds": ["a", "b"]},
                {"family": "f2", "nested": {"kind_ref": "c"}},
                {"family": "f3", "nested": [{"kind_ref": ["d", "e"]}]},
            ]
        }
        refs = mod.collect_field_refs(doc)
        self.assertEqual(set(refs), {"a", "b", "c", "d", "e"})
        self.assertEqual(refs["a"], {"f1"})


class BaselineFormatTest(unittest.TestCase):
    def test_parse_real_baseline_is_valid(self):
        entries = mod.parse_baseline(mod.BASELINE_PATH)
        self.assertGreaterEqual(len(entries), 9)
        for token, meta in entries.items():
            self.assertIn(meta["classification"], mod.VALID_CLASSIFICATIONS)
            self.assertTrue(meta["reason"])


class LiveTreeContractTest(unittest.TestCase):
    """锁定真实注册表：GAP-P-02 的 9 个未解析令牌必须全部在基线内，
    且基线之外不得有新增未解析引用。"""

    @classmethod
    def setUpClass(cls):
        cls.fields = mod.load_yaml(mod.FIELDS_REGISTRY)
        cls.kinds = mod.load_yaml(mod.KINDS_REGISTRY)
        cls.refs = mod.collect_field_refs(cls.fields)
        cls.universe = mod.build_kind_universe(cls.kinds)
        cls.baseline = mod.parse_baseline(mod.BASELINE_PATH)
        cls.result = mod.evaluate(cls.refs, cls.universe, cls.baseline)

    def test_no_new_unresolved(self):
        self.assertEqual(
            self.result["new_unresolved"],
            [],
            "新增 provider-fields kind 令牌必须解析到 provider-kinds.yaml 或登记基线",
        )

    def test_known_nine_tokens_locked(self):
        self.assertEqual(
            set(self.result["unresolved"]),
            {
                "oauth",
                "recaptcha_enterprise",
                "netease_yidun",
                "baidu_captcha",
                "go_captcha",
                "wecom_app",
                "wechat_official",
                "email",
                "webhook",
            },
        )

    def test_baseline_families_match_live_refs(self):
        self.assertEqual(self.result["family_mismatch"], [])

    def test_main_exit_zero_in_default_mode(self):
        self.assertEqual(mod.main([]), 0)


if __name__ == "__main__":
    unittest.main()

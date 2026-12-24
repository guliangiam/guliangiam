#!/usr/bin/env python3
"""check-registry-sync.py 动态拼接事件键推导（GAP-D-03 门禁盲区修复）的单元测试。

输入：构造的 Go 源文本/临时包目录 + 注册表集合
输出：unittest 通过/失败
消费方：python3 scripts/test_check_registry_sync_dynamic_events.py
"""

from __future__ import annotations

import importlib.util
import sys
import tempfile
import unittest
from pathlib import Path

_MODULE_PATH = Path(__file__).resolve().with_name("check-registry-sync.py")
_SPEC = importlib.util.spec_from_file_location("check_registry_sync", _MODULE_PATH)
assert _SPEC is not None and _SPEC.loader is not None
mod = importlib.util.module_from_spec(_SPEC)
sys.modules[_SPEC.name] = mod
_SPEC.loader.exec_module(mod)


class ExtractConcatsTest(unittest.TestCase):
    def test_field_context_match(self):
        src = '''
event := AuditEvent{
    EventType: "dsar.request." + current.State,
    Action:    "dsar.request.updated",
}
'''
        self.assertEqual(
            [("dsar.request.", "current.State")],
            mod.extract_dynamic_event_concats(src),
        )

    def test_non_event_concat_without_field_prefix_ignored(self):
        # tracing span 与 schema 限定拼接不是事件字段，不得误判。
        src = 'spanName := "auth." + operation\nquery := "guliangiam." + table'
        self.assertEqual([], mod.extract_dynamic_event_concats(src))

    def test_embed_audit_args_scan_finds_position_concat(self):
        args = 'ctx, "org", actor, "dsar.request." + state, payload'
        self.assertEqual(
            [("dsar.request.", "state")],
            mod.extract_dynamic_concats_in_args(args),
        )


class ParseGoStringSliceTest(unittest.TestCase):
    def test_resolves_constants_and_literals(self):
        with tempfile.TemporaryDirectory() as tmp:
            pkg = Path(tmp)
            (pkg / "states.go").write_text(
                """package privacy

const (
    StateReceived   = "received"
    StateVerifying  string = "verifying"
    StateInProgress = "in_progress"
)

var states = []string{
    StateReceived, StateVerifying, StateInProgress, "fulfilled",
}
""",
                encoding="utf-8",
            )
            values = mod.parse_go_string_slice(pkg, "states")
            self.assertEqual(
                {"received", "verifying", "in_progress", "fulfilled"}, values
            )

    def test_missing_slice_returns_empty(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(set(), mod.parse_go_string_slice(Path(tmp), "nope"))

    def test_test_files_are_excluded(self):
        with tempfile.TemporaryDirectory() as tmp:
            pkg = Path(tmp)
            (pkg / "states.go").write_text(
                'package p\nvar states = []string{"real"}', encoding="utf-8"
            )
            (pkg / "states_test.go").write_text(
                'package p\nvar states = []string{"fake"}', encoding="utf-8"
            )
            self.assertEqual({"real"}, mod.parse_go_string_slice(pkg, "states"))


class EvaluateContractTest(unittest.TestCase):
    def setUp(self):
        self.sites = [
            ("internal/x/svc.go", 10, "dsar.request.", "current.State"),
            ("internal/y/svc.go", 20, "auth.", "op"),
        ]
        self.enums = {
            "dsar.request.": {"received", "verifying", "fulfilled"},
            "auth.": {"login"},
        }

    def test_unmapped_prefix_fails(self):
        verdict = mod.evaluate_dynamic_event_contract(
            self.sites, {"dsar.request.": {"received"}}, set(), set()
        )
        self.assertEqual(1, len(verdict["unmapped"]))
        self.assertIn("auth.", verdict["unmapped"][0])

    def test_unregistered_outside_baseline_is_new(self):
        verdict = mod.evaluate_dynamic_event_contract(
            self.sites,
            self.enums,
            registered={"dsar.request.fulfilled", "auth.login"},
            baseline={"dsar.request.received"},
        )
        # verifying 未登记也未基线 → 新增违规；received 基线放行。
        self.assertEqual(["dsar.request.verifying"], verdict["new_unregistered"])
        self.assertEqual([], verdict["stale_baseline"])

    def test_stale_baseline_detected(self):
        verdict = mod.evaluate_dynamic_event_contract(
            [self.sites[0]],
            {"dsar.request.": {"received"}},
            registered=set(),
            baseline={"dsar.request.received", "dsar.request.removed_state"},
        )
        self.assertIn("dsar.request.removed_state", verdict["stale_baseline"])

    def test_all_registered_is_clean(self):
        verdict = mod.evaluate_dynamic_event_contract(
            self.sites,
            self.enums,
            registered={
                "dsar.request.received",
                "dsar.request.verifying",
                "dsar.request.fulfilled",
                "auth.login",
            },
            baseline=set(),
        )
        self.assertEqual([], verdict["new_unregistered"])
        self.assertEqual([], verdict["stale_baseline"])
        self.assertEqual([], verdict["unmapped"])


class LiveTreeContractTest(unittest.TestCase):
    """锁定真实仓库：DSAR 动态键推导 ↔ events.yaml ↔ 棘轮基线三者一致。"""

    def test_live_dsar_dynamic_keys_contract(self):
        data = mod._load_yaml("contracts/registries/events.yaml")
        domains = data.get("domains") or {}
        registered = {e for values in domains.values() for e in values}

        values = mod.parse_go_string_slice(
            mod.ROOT / "internal/domain/privacy", "states"
        )
        self.assertIn("verifying", values)
        self.assertIn("in_progress", values)

        sites = mod._dynamic_event_sites()
        dsar_sites = [s for s in sites if s[2] == "dsar.request."]
        self.assertEqual(1, len(dsar_sites), "当前应只有一处 DSAR 动态事件拼接")

        verdict = mod.evaluate_dynamic_event_contract(
            dsar_sites,
            {"dsar.request.": values},
            registered,
            set(mod.DYNAMIC_EVENT_UNREGISTERED_BASELINE),
        )
        self.assertEqual([], verdict["unmapped"])
        self.assertEqual([], verdict["new_unregistered"])
        self.assertEqual([], verdict["stale_baseline"])


if __name__ == "__main__":
    unittest.main(verbosity=2)

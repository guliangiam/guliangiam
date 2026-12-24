#!/usr/bin/env python3
"""check-route-permission-registry.py 分类/棘轮逻辑与真实树锁定测试（GAP-G-05）。"""

import importlib.util
import sys
import unittest
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parent
MODULE_PATH = SCRIPTS / "check-route-permission-registry.py"

spec = importlib.util.spec_from_file_location("check_route_permission_registry", MODULE_PATH)
mod = importlib.util.module_from_spec(spec)
assert spec.loader is not None
sys.modules[spec.name] = mod
spec.loader.exec_module(mod)

CRD = mod.load_route_module()


def make_route(permission, surface="Management", method="GET", pattern="/api/v1/x", file="x/routes.go"):
    return CRD.Route(
        method=method,
        pattern=pattern,
        permission=permission,
        surface=surface,
        file=file,
    )


def leaves():
    return [
        {
            "domain": "privacy",
            "leaf": "privacy",
            "identities": {"privacy"},
            "actions": {"read", "write", "erase"},
            "status": None,
        },
        {
            "domain": "iam",
            "leaf": "notifications",
            "identities": {"notifications", "notification"},
            "actions": {"read", "write"},
            "status": None,
        },
    ]


class ClassifyTest(unittest.TestCase):
    def test_mapped_colon_permission(self):
        self.assertEqual(mod.classify_permission("privacy:read", "Management", leaves()), "mapped")
        self.assertEqual(mod.classify_permission("notifications:write", "Management", leaves()), "mapped")

    def test_action_not_in_leaf_is_drift(self):
        self.assertEqual(
            mod.classify_permission("privacy:delete", "Management", leaves()),
            "unregistered_or_drift",
        )

    def test_unknown_resource_is_drift(self):
        self.assertEqual(
            mod.classify_permission("orders:read", "Management", leaves()),
            "unregistered_or_drift",
        )

    def test_public_and_empty(self):
        self.assertEqual(mod.classify_permission("public", "Management", leaves()), "public")
        self.assertEqual(mod.classify_permission("", "Management", leaves()), "public")

    def test_protocol_surface(self):
        self.assertEqual(mod.classify_permission("scim.users", "Protocol", leaves()), "protocol")
        # 非 Protocol surface 的点分键仍是遗留点分。
        self.assertEqual(mod.classify_permission("messages.email", "Management", leaves()), "legacy_dotted")

    def test_dotted_without_protocol_is_legacy(self):
        self.assertEqual(mod.classify_permission("cas.validate", "Management", leaves()), "legacy_dotted")


class InventoryTest(unittest.TestCase):
    def test_mixed_surface_usage_keeps_deviation(self):
        # 回归：同一权限串在 Protocol 与普通 surface 复用时，不得被最后一条
        # 路由的分类覆盖而丢失基线义务。
        routes = [
            make_route("scim.users", surface="Protocol", pattern="/api/v1/scim/Users"),
            make_route("scim.users", surface="Management", pattern="/api/v1/scim-legacy/users"),
        ]
        inventory = mod.build_inventory(routes, leaves())
        entry = inventory["scim.users"]
        self.assertIn("protocol", entry["categories"])
        self.assertIn("legacy_dotted", entry["categories"])
        self.assertEqual(mod.deviation_kind(entry), "legacy_dotted")

    def test_inventory_counts_usages(self):
        routes = [make_route("privacy:read"), make_route("privacy:read", method="POST")]
        inventory = mod.build_inventory(routes, leaves())
        self.assertEqual(inventory["privacy:read"]["usages"], 2)
        self.assertEqual(mod.deviation_kind(inventory["privacy:read"]), None)


class EvaluateTest(unittest.TestCase):
    def test_new_unbaselined_fails(self):
        inventory = {
            "orders:read": {"categories": {"unregistered_or_drift": 3}, "usages": 3},
        }
        deviations, new, wrong, stale = mod.evaluate(inventory, {})
        self.assertEqual(deviations, {"orders:read": "unregistered_or_drift"})
        self.assertEqual(new, ["orders:read"])
        self.assertEqual(wrong, [])
        self.assertEqual(stale, [])

    def test_baselined_deviation_passes(self):
        inventory = {"messages.email": {"categories": {"legacy_dotted": 1}, "usages": 1}}
        baseline = {"messages.email": {"kind": "legacy_dotted", "reason": "x"}}
        deviations, new, wrong, stale = mod.evaluate(inventory, baseline)
        self.assertEqual(new, [])
        self.assertEqual(wrong, [])
        self.assertEqual(stale, [])

    def test_wrong_kind_detected(self):
        inventory = {"messages.email": {"categories": {"legacy_dotted": 1}, "usages": 1}}
        baseline = {"messages.email": {"kind": "unregistered_or_drift", "reason": "x"}}
        _, _, wrong, _ = mod.evaluate(inventory, baseline)
        self.assertEqual(len(wrong), 1)
        self.assertIn("messages.email", wrong[0])

    def test_stale_baseline_detected(self):
        inventory = {"privacy:read": {"categories": {"mapped": 1}, "usages": 1}}
        baseline = {"gone:read": {"kind": "unregistered_or_drift", "reason": "x"}}
        _, _, _, stale = mod.evaluate(inventory, baseline)
        self.assertEqual(stale, ["gone:read"])


class BaselineFileTest(unittest.TestCase):
    def test_real_baseline_well_formed_and_locks_known_legacy_keys(self):
        entries = mod.parse_baseline(mod.BASELINE_PATH)
        self.assertGreaterEqual(len(entries), 70)
        for permission, meta in entries.items():
            self.assertIn(meta["kind"], mod.VALID_KINDS)
            self.assertTrue(meta["reason"])
        for key in ("messages.email", "messages.sms", "messages.notification", "scim.users"):
            self.assertIn(key, entries)


class LiveTreeContractTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.routes = mod.load_route_module().load_routes()
        cls.leaves = mod.load_permission_leaves(mod.PERMISSIONS_YAML)
        cls.inventory = mod.build_inventory(cls.routes, cls.leaves)
        cls.baseline = mod.parse_baseline(mod.BASELINE_PATH)
        cls.deviations, cls.new, cls.wrong, cls.stale = mod.evaluate(cls.inventory, cls.baseline)

    def test_routes_loaded_at_scale(self):
        self.assertGreaterEqual(len(self.routes), 700)

    def test_no_new_or_wrong_baseline(self):
        self.assertEqual(self.new, [])
        self.assertEqual(self.wrong, [])

    def test_baseline_covers_all_deviations(self):
        self.assertEqual(set(self.deviations), set(self.baseline))

    def test_core_privacy_permission_maps(self):
        self.assertEqual(
            mod.classify_permission("privacy:read", "Management", self.leaves),
            "mapped",
        )

    def test_main_default_and_strict_exit_zero(self):
        self.assertEqual(mod.main([]), 0)
        self.assertEqual(mod.main(["--strict"]), 0)


if __name__ == "__main__":
    unittest.main()

import unittest
from pathlib import Path

import yaml

from scripts import gen_registry_md


class StateMachineRenderTest(unittest.TestCase):
    def test_state_machine_domain_renders_every_declared_field(self):
        data = {
            "version": 1,
            "example": {
                "codegen": False,
                "table": "guliangiam.example",
                "column": "status",
                "check_constraint": "ck_example_status",
                "values": ["active", "disabled"],
                "status_states": ["active", "disabled"],
                "status_transitions": {"active": ["disabled"]},
                "terminal": ["disabled"],
                "recovery_edges": {"disabled": ["active"]},
                "invariants": ["disabled rows reject writes"],
                "note": "Enum-only lifecycle",
            },
        }

        rendered = gen_registry_md.render_registry(
            "state-machines.yaml", "State Machine Registry", data
        )
        domain = rendered.split("### example", 1)[1]

        self.assertIn("**codegen:** `false`", domain)
        self.assertIn("| active | disabled |", domain)
        self.assertIn("| disabled | active |", domain)
        self.assertIn("**values:**\n- active\n- disabled", domain)
        self.assertIn("**terminal:**\n- disabled", domain)
        self.assertIn("disabled rows reject writes", domain)
        self.assertIn("**note:** Enum-only lifecycle", domain)

    def test_current_registry_fields_are_not_silently_dropped(self):
        path = Path(gen_registry_md.YAML_DIR) / "state-machines.yaml"
        data = yaml.safe_load(path.read_text())
        rendered = gen_registry_md.render_registry(
            "state-machines.yaml", "State Machine Registry", data
        )

        for name, entry in data.items():
            if name == "version" or not isinstance(entry, dict):
                continue
            domain = rendered.split(f"### {name}\n", 1)[1].split("\n### ", 1)[0]
            for key, value in entry.items():
                if key in ("table", "column", "check_constraint"):
                    self.assertIn(f"**{key}**:", domain, f"{name}.{key}")
                elif key in ("states", "status_states"):
                    for state in value:
                        self.assertIn(f"| {state} |", domain, f"{name}.{key}")
                elif key in ("transitions", "status_transitions", "recovery_edges"):
                    for source, targets in value.items():
                        self.assertIn(f"| {source} |", domain, f"{name}.{key}")
                        for target in targets:
                            self.assertIn(target, domain, f"{name}.{key}")
                else:
                    self.assertIn(f"**{key}:**", domain, f"{name}.{key}")


if __name__ == "__main__":
    unittest.main()

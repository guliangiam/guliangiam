import unittest

from scripts import gen_traceability


class TraceabilityRenderTest(unittest.TestCase):
    def test_open_item_example_uses_registered_anchor_prefix_once(self):
        rendered = gen_traceability.render({}, {})

        self.assertIn("| 开放项 | `[OPEN:xxx-XXX]` | `[OPEN:API-05]` |", rendered)
        self.assertNotIn("`[OPEN:OPEN-API-05]`", rendered)


if __name__ == "__main__":
    unittest.main()

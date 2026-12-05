"""OS metadata must not invalidate an otherwise continuous schema chain."""

from __future__ import annotations

import importlib.util
import tempfile
import unittest
from pathlib import Path

_MODULE_PATH = Path(__file__).resolve().with_name("check-active-schema-history.py")
_SPEC = importlib.util.spec_from_file_location("check_active_schema_history", _MODULE_PATH)
assert _SPEC is not None and _SPEC.loader is not None
check = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(check)


class ActiveHistoryEntriesTests(unittest.TestCase):
    def make_root(self, tmp: str) -> tuple[Path, Path]:
        root = Path(tmp)
        schema = root / "contracts/schema"
        active = schema / "history/active"
        v1 = active / "V1"
        v1.mkdir(parents=True)
        (schema / "20_identity.yaml").write_bytes(b"columns: []\n")
        (v1 / "20_identity.yaml").write_bytes(b"columns: []\n")
        return root, active

    def test_ds_store_is_ignored(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root, active = self.make_root(tmp)
            (active / ".DS_Store").write_bytes(b"finder metadata")
            self.assertEqual(check.check_active_history(root), [])

    def test_other_unexpected_file_is_still_rejected(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root, active = self.make_root(tmp)
            (active / "notes.txt").write_text("unexpected", encoding="utf-8")
            errors = check.check_active_history(root)
            self.assertTrue(any("unexpected file" in error and "notes.txt" in error for error in errors), errors)


if __name__ == "__main__":
    unittest.main()

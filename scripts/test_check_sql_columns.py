"""Unit tests for SQL list/COUNT filter comparison helpers."""

from __future__ import annotations

import importlib.util
import unittest
from pathlib import Path

_MODULE_PATH = Path(__file__).resolve().with_name("check-sql-columns.py")
_SPEC = importlib.util.spec_from_file_location("check_sql_columns", _MODULE_PATH)
assert _SPEC is not None and _SPEC.loader is not None
check = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(check)


class ListCountExpressionTests(unittest.TestCase):
    def test_concatenated_columns_keep_where_clause(self) -> None:
        constants = {"notificationColumns": "id, title, content"}
        expression = (
            "`\nSELECT ` + notificationColumns + `\n"
            "FROM notifications\n"
            "WHERE deleted_at IS NULL AND user_id = $2\n"
            "ORDER BY created_at DESC\nLIMIT $6 OFFSET $7`"
        )
        resolved = check.resolve_go_string_concats(expression, constants)
        where = check.where_clause_of(resolved)
        self.assertEqual(where, "deleted_at IS NULL AND user_id = $2")

    def test_multiple_constants_are_resolved(self) -> None:
        constants = {"cols": "id", "table": "notifications"}
        expression = "`SELECT ` + cols + ` FROM ` + table + ` WHERE id = $1`"
        resolved = check.resolve_go_string_concats(expression, constants)
        self.assertEqual("SELECT id FROM notifications WHERE id = $1", resolved)

    def test_different_filters_remain_detectable(self) -> None:
        list_where = check.where_clause_of("SELECT * FROM t\nWHERE deleted_at IS NULL\nLIMIT 10")
        count_where = check.where_clause_of("SELECT COUNT(*) FROM t\nWHERE deleted_at IS NULL AND is_read = FALSE")
        self.assertNotEqual(list_where, count_where)


if __name__ == "__main__":
    unittest.main()

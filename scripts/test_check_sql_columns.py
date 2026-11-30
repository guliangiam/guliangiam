import importlib.util
import pathlib
import tempfile
import unittest


ROOT = pathlib.Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location(
    "check_sql_columns", ROOT / "scripts" / "check-sql-columns.py"
)
checker = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(checker)


class ListCountConsistencyTest(unittest.TestCase):
    def run_check(self, source):
        with tempfile.TemporaryDirectory() as directory:
            root = pathlib.Path(directory)
            sql_file = root / "internal" / "infra" / "postgres" / "sample" / "sql.go"
            sql_file.parent.mkdir(parents=True)
            sql_file.write_text(source, encoding="utf-8")
            old_root, old_scan = checker.REPO_ROOT, checker.SCAN_DIR
            checker.REPO_ROOT, checker.SCAN_DIR = str(root), str(root / "internal" / "infra" / "postgres")
            try:
                violations, notes = [], []
                checked = checker.check_list_count_consistency(violations, notes)
            finally:
                checker.REPO_ROOT, checker.SCAN_DIR = old_root, old_scan
            return checked, violations

    def test_concatenated_select_fragment_preserves_filters(self):
        source = """package sample

const notificationColumns = `id, organization_id, title`

const (
    queryListNotifications = `
SELECT ` + notificationColumns + `
FROM guliangiam.user_notifications
WHERE organization_id = $1 AND deleted_at IS NULL
ORDER BY created_at DESC
LIMIT $2 OFFSET $3`

    queryCountNotifications = `
SELECT COUNT(*)
FROM guliangiam.user_notifications
WHERE organization_id = $1 AND deleted_at IS NULL`
)
"""
        checked, violations = self.run_check(source)
        self.assertEqual(1, checked)
        self.assertEqual([], violations)

    def test_typed_constant_is_compared(self):
        source = """package sample

const queryListItems string = `SELECT id FROM sample.items WHERE deleted_at IS NULL`
const queryCountItems string = `SELECT COUNT(*) FROM sample.items`
"""
        checked, violations = self.run_check(source)
        self.assertEqual(1, checked)
        self.assertEqual(1, len(violations))
        self.assertIn("filter differently", violations[0])

    def test_unresolvable_constant_is_reported_instead_of_skipped(self):
        source = """package sample

const queryListItems = `SELECT id FROM sample.items WHERE ` + externalFilter + ``
const queryCountItems = `SELECT COUNT(*) FROM sample.items WHERE deleted_at IS NULL`
"""
        checked, violations = self.run_check(source)
        self.assertEqual(1, checked)
        self.assertEqual(1, len(violations))
        self.assertIn("cannot resolve", violations[0])

    def test_cyclic_constants_are_reported(self):
        source = """package sample

const queryListItems = queryCountItems + ` WHERE deleted_at IS NULL`
const queryCountItems = queryListItems
"""
        checked, violations = self.run_check(source)
        self.assertEqual(1, checked)
        self.assertEqual(1, len(violations))
        self.assertIn("cannot resolve", violations[0])

    def test_single_line_filter_drift_is_still_reported(self):
        source = """package sample

const queryListItems = `SELECT id FROM sample.items WHERE deleted_at IS NULL ORDER BY id`
const queryCountItems = `SELECT COUNT(*) FROM sample.items WHERE organization_id = $1`
"""
        checked, violations = self.run_check(source)
        self.assertEqual(1, checked)
        self.assertEqual(1, len(violations))
        self.assertIn("filter differently", violations[0])

    def test_function_fragment_arguments_are_compared(self):
        source = """package sample

const queryListItems = `SELECT id FROM sample.items WHERE ` + keywordFor("$2") + ` ORDER BY id`
const queryCountItems = `SELECT COUNT(*) FROM sample.items WHERE ` + keywordFor("$2")
"""
        checked, violations = self.run_check(source)
        self.assertEqual(1, checked)
        self.assertEqual([], violations)

        source = source.replace('keywordFor("$2")\n', 'keywordFor("$3")\n')
        _, violations = self.run_check(source)
        self.assertEqual(1, len(violations))

    def test_search_prefix_preserves_count_name(self):
        source = """package sample

const querySearchItems = `SELECT id FROM sample.items WHERE deleted_at IS NULL`
const queryCountSearchItems = `SELECT COUNT(*) FROM sample.items`
"""
        checked, violations = self.run_check(source)
        self.assertEqual(1, checked)
        self.assertEqual(1, len(violations))

    def test_exported_query_names_are_compared(self):
        source = """package sample

const QueryListItems = `SELECT id FROM sample.items WHERE deleted_at IS NULL`
const QueryCountItems = `SELECT COUNT(*) FROM sample.items`
"""
        checked, violations = self.run_check(source)
        self.assertEqual(1, checked)
        self.assertEqual(1, len(violations))

    def test_nested_where_and_order_do_not_hide_main_filter(self):
        source = """package sample

const queryListItems = `
WITH candidates AS (SELECT id FROM sample.items WHERE stale = true ORDER BY id)
SELECT id FROM candidates WHERE deleted_at IS NULL AND active = true ORDER BY id`
const queryCountItems = `
WITH candidates AS (SELECT id FROM sample.items WHERE stale = true)
SELECT COUNT(*) FROM candidates WHERE deleted_at IS NULL`
"""
        checked, violations = self.run_check(source)
        self.assertEqual(1, checked)
        self.assertEqual(1, len(violations))
        self.assertIn("active = true", violations[0])

    def test_having_drift_is_reported(self):
        source = """package sample

const queryListItems = `SELECT owner, COUNT(*) FROM sample.items WHERE deleted_at IS NULL GROUP BY owner HAVING COUNT(*) > 1`
const queryCountItems = `SELECT COUNT(*) FROM sample.items WHERE deleted_at IS NULL GROUP BY owner HAVING COUNT(*) > 2`
"""
        _, violations = self.run_check(source)
        self.assertEqual(1, len(violations))

    def test_real_filter_drift_is_still_reported(self):
        source = """package sample

const (
    queryListItems = `
SELECT id FROM sample.items
WHERE deleted_at IS NULL
ORDER BY id`
    queryCountItems = `
SELECT COUNT(*) FROM sample.items`
)
"""
        checked, violations = self.run_check(source)
        self.assertEqual(1, checked)
        self.assertEqual(1, len(violations))
        self.assertIn("filter differently", violations[0])


if __name__ == "__main__":
    unittest.main()

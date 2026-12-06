from __future__ import annotations

import importlib.util
import sys
import unittest
from pathlib import Path

_SCRIPTS = Path(__file__).resolve().parent
sys.path.insert(0, str(_SCRIPTS))
_MODULE_PATH = _SCRIPTS / "audit_frontend_interactions.py"
_SPEC = importlib.util.spec_from_file_location("audit_frontend_interactions", _MODULE_PATH)
assert _SPEC is not None and _SPEC.loader is not None
audit = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(audit)


class PlaceholderClassificationTests(unittest.TestCase):
    def test_real_unfinished_copy_is_flagged(self) -> None:
        for value in ("Placeholder text", "待补充", "TODO", "Lorem ipsum"):
            with self.subTest(value=value):
                self.assertEqual(audit.classify_placeholder(value), "unfinished")

    def test_examples_and_field_guidance_are_not_unfinished(self) -> None:
        self.assertEqual(audit.classify_placeholder("https://id.example.com/callback"), "format-example")
        self.assertEqual(audit.classify_placeholder("例如 CN、US"), "format-example")
        self.assertEqual(audit.classify_placeholder("输入后按回车添加资源"), "field-guidance")

    def test_lowercase_todo_variable_is_not_marker(self) -> None:
        source = "const todo = targets.filter((row) => row.enabled);"
        self.assertIsNone(audit.UNFINISHED_RE.search(audit.strip_comments(source)))
        self.assertIsNotNone(audit.UNFINISHED_RE.search("// TODO: remove"))

    def test_comment_stripping_preserves_source_line_numbers(self) -> None:
        source = "/* first\nsecond\nthird */\nconst value = 1;\n"
        stripped = audit.strip_comments(source)
        self.assertEqual(len(stripped.splitlines()), len(source.splitlines()))
        self.assertEqual(stripped.splitlines()[3], "const value = 1;")


class RouteParsingTests(unittest.TestCase):
    def test_pathless_root_layout_does_not_hide_nested_routes(self) -> None:
        routes, _lazy, _static, _locals = audit.parse_router()
        for route, component in {
            "/login": "LoginPage",
            "/users/new": "UserCreatePage",
            "/organizations": "OrganizationsPage",
            "/ai/providers": "AIProvidersPage",
        }.items():
            with self.subTest(route=route):
                self.assertIn(route, routes)
                self.assertTrue(routes[route])


if __name__ == "__main__":
    unittest.main()

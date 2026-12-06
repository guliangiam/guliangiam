#!/usr/bin/env python3
"""Content safeguards for the authored field-help source and generated bundles."""

from __future__ import annotations

import json
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "web/src/shared/i18n/help/descriptions.json"
LOCALES = ROOT / "web/src/shared/i18n/locales"
AUTHORED_LOCALES = ("en", "zh-CN", "zh-TW")

# These phrases asserted that the generic `name` key was always a generated
# UUID primary key. `name` is also a readable business/resource name on many
# pages, so the generic help must not reintroduce that false invariant.
FORBIDDEN_NAME_ASSERTIONS = re.compile(
    r"UUID\s*(?:主键|主鍵)"
    r"|系统生成|系統生成"
    r"|不可手动指定|不可手動指定"
    r"|Internal UUID primary key"
    r"|system-generated on creation"
    r"|cannot be manually assigned or modified"
    r"|usually cannot be changed after creation",
    re.IGNORECASE,
)
UNFINISHED_CONTENT = re.compile(
    r"\bTODO\b|\bTBD\b|待补充|待補充|Placeholder text",
    re.IGNORECASE,
)
# Generic/IAM help should describe operator behavior, not drift-prone schema
# details. Architecture tabs are intentionally outside this narrow check.
SCHEMA_IMPLEMENTATION_DETAIL = re.compile(
    r"VARCHAR\s*\("
    r"|TEXT\s+NOT\s+NULL"
    r"|INTEGER\s+nullable"
    r"|DECIMAL\s*\(\s*\d+\s*,\s*\d+\s*\)"
    r"|TIMESTAMPTZ"
    r"|uq_[a-z0-9_]+"
    r"|partial unique"
    r"|on_delete"
    r"|RLS\s*(?:谓词|謂詞|predicates?)"
    r"|CASCADE",
    re.IGNORECASE,
)
IAM_SCOPES = {
    "account",
    "applications",
    "groups",
    "organizations",
    "resources",
    "roles",
    "settings",
    "users",
}


def load_source() -> dict[str, dict[str, str]]:
    return json.loads(SOURCE.read_text(encoding="utf-8"))


def flatten(node: dict, prefix: str = "") -> dict[str, str]:
    values: dict[str, str] = {}
    for name, value in node.items():
        path = f"{prefix}.{name}" if prefix else name
        if isinstance(value, dict):
            values.update(flatten(value, path))
        else:
            values[path] = value
    return values


class HelpContentTests(unittest.TestCase):
    def test_source_is_valid_and_has_consistent_authored_locales(self) -> None:
        source = load_source()
        self.assertGreater(len(source), 0)
        for key, translations in source.items():
            with self.subTest(key=key):
                self.assertIsInstance(translations, dict)
                self.assertEqual(set(translations), set(AUTHORED_LOCALES))
                for lang in AUTHORED_LOCALES:
                    value = translations[lang]
                    self.assertIsInstance(value, str)
                    self.assertTrue(value.strip(), f"{key}.{lang} is empty")
                    self.assertIsNone(
                        UNFINISHED_CONTENT.search(value),
                        f"{key}.{lang} contains unfinished placeholder text",
                    )

    def test_concept_name_does_not_assert_a_generated_uuid_primary_key(self) -> None:
        value = load_source()["concept.name"]
        for lang, text in value.items():
            with self.subTest(lang=lang):
                self.assertIsNone(
                    FORBIDDEN_NAME_ASSERTIONS.search(text),
                    f"concept.name.{lang} repeats a false UUID/immutability assertion",
                )

    def test_generic_and_iam_help_avoids_schema_fingerprints(self) -> None:
        source = load_source()
        for key, translations in source.items():
            scope = key.split(".", 1)[0]
            if scope != "concept" and scope not in IAM_SCOPES:
                continue
            for lang, value in translations.items():
                with self.subTest(key=key, lang=lang):
                    match = SCHEMA_IMPLEMENTATION_DETAIL.search(value)
                    self.assertIsNone(
                        match,
                        f"{key}.{lang} contains schema implementation detail: "
                        f"{match.group(0) if match else ''}",
                    )

    def test_required_generated_locales_match_source(self) -> None:
        source = load_source()
        for lang in AUTHORED_LOCALES:
            with self.subTest(lang=lang):
                bundle = flatten(
                    json.loads((LOCALES / lang / "help.json").read_text(encoding="utf-8"))
                )
                for key, translations in source.items():
                    self.assertEqual(
                        bundle.get(key),
                        translations[lang],
                        f"generated {lang}/help.json is stale for {key}; run gen-help-locales.py",
                    )

    def test_every_locale_bundle_matches_generator_contract(self) -> None:
        source = load_source()
        locale_dirs = sorted(path for path in LOCALES.iterdir() if path.is_dir())
        self.assertTrue(locale_dirs)
        for locale_dir in locale_dirs:
            lang = locale_dir.name
            with self.subTest(locale=lang):
                bundle = flatten(
                    json.loads((locale_dir / "help.json").read_text(encoding="utf-8"))
                )
                missing = sorted(set(source) - set(bundle))
                self.assertEqual(missing, [], f"{lang}/help.json is missing keys")
                for key, translations in source.items():
                    expected = translations.get(lang, translations["en"])
                    self.assertEqual(
                        bundle.get(key),
                        expected,
                        f"generated {lang}/help.json is stale for {key}; "
                        "run gen-help-locales.py",
                    )


if __name__ == "__main__":
    unittest.main()

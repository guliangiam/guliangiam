#!/usr/bin/env python3
"""Tests for the extracted ON CONFLICT arbiter-target scanner.

These tests protect the fail-closed attribution rules used by
``scripts/dev/validate_schema_replay.sh``, especially Go constants assembled as
``insertConst + conflictSuffix`` and the provider_configs/providers ambiguity
counterexample.
"""

from __future__ import annotations

import importlib.util
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parent.parent
MODULE_PATH = ROOT / "scripts" / "dev" / "scan_arbiter_targets.py"

_spec = importlib.util.spec_from_file_location("scan_arbiter_targets", MODULE_PATH)
assert _spec and _spec.loader
scanner = importlib.util.module_from_spec(_spec)
sys.modules[_spec.name] = scanner
_spec.loader.exec_module(scanner)


def _write(tmp_path: Path, name: str, content: str) -> Path:
    path = tmp_path / name
    path.write_text(content, encoding="utf-8")
    return path


def test_notificationledger_constant_concatenation_is_attributed(tmp_path: Path) -> None:
    path = _write(
        tmp_path,
        "notificationledger.go",
        r"""
package notificationledger

const (
    queryInsertEvent = `
INSERT INTO guliangiam.notification_events
    (id, organization_id, idempotency_key)
VALUES ($1, $2, $3)
ON CONFLICT (organization_id, idempotency_key) DO NOTHING`

    queryInsertDelivery = `
INSERT INTO guliangiam.notification_deliveries
    (id, organization_id, idempotency_key)
VALUES ($1, $2, $3)`

    queryInsertDeliveryIfAbsent = queryInsertDelivery + `
ON CONFLICT (organization_id, idempotency_key) DO NOTHING`

    queryInsertAttempt = `
INSERT INTO guliangiam.notification_delivery_attempts
    (id, delivery_id, attempt_no)
VALUES ($1, $2, $3)
ON CONFLICT (delivery_id, attempt_no) DO NOTHING`
)
""",
    )

    rows, orphans = scanner.scan([path])

    assert orphans == []
    assert sorted(rows) == sorted(
        [
            (
                "notification_delivery_attempts",
                "attempt_no,delivery_id",
                "false",
                "ON CONFLICT (delivery_id, attempt_no)",
            ),
            (
                "notification_deliveries",
                "idempotency_key,organization_id",
                "false",
                "ON CONFLICT (organization_id, idempotency_key)",
            ),
            (
                "notification_events",
                "idempotency_key,organization_id",
                "false",
                "ON CONFLICT (organization_id, idempotency_key)",
            ),
        ]
    )


def test_provider_configs_multitable_ambiguity_remains_orphan(
    tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    path = _write(
        tmp_path,
        "provider_configs.go",
        r"""
package providers

const (
    insertProvider = `
INSERT INTO guliangiam.providers (id, name)
VALUES ($1, $2)`

    insertProviderConfig = `
INSERT INTO guliangiam.provider_configs (provider_id, config_key, config_value)
VALUES ($1, $2, $3)`

    // The conflict suffix no longer has a resolvable sole INSERT base.
    ambiguousArbiter = missingInsertBase + `
ON CONFLICT (provider_id, config_key) DO NOTHING`
)
""",
    )

    rows, orphans = scanner.scan([path])

    assert rows == []
    assert orphans == [str(path)]
    assert scanner.main([str(path)]) == 3
    captured = capsys.readouterr()
    assert "无法定位表名" in captured.err
    assert "provider_configs.go" in captured.err


def test_empty_result_returns_fail_closed_exit_4(
    tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    path = _write(tmp_path, "no_arbiter.sql", "SELECT 1;\n")

    assert scanner.main([str(path)]) == 4
    captured = capsys.readouterr()
    assert "未解析到任何带表名的 ON CONFLICT" in captured.err


def test_partial_predicate_quoted_schema_and_column_order_are_normalized(
    tmp_path: Path,
) -> None:
    path = _write(
        tmp_path,
        "partial.sql",
        """
INSERT INTO "guliangiam"."widgets" ("id", "organization_id")
VALUES (1, 2)
ON CONFLICT ("organization_id", "id") WHERE deleted_at IS NULL DO NOTHING;
""",
    )

    rows, orphans = scanner.scan([path])

    assert orphans == []
    assert rows == [
        (
            "widgets",
            "id,organization_id",
            "true",
            'ON CONFLICT ("organization_id", "id")',
        )
    ]


def test_sql_comments_do_not_create_false_conflicts(tmp_path: Path) -> None:
    path = _write(
        tmp_path,
        "commented.sql",
        """
-- ON CONFLICT (comment_only_column) DO NOTHING
INSERT INTO guliangiam.widgets (id)
VALUES (1)
ON CONFLICT (id) DO NOTHING;
""",
    )

    rows, orphans = scanner.scan([path])

    assert orphans == []
    assert len(rows) == 1
    assert rows[0][0] == "widgets"
    assert rows[0][1] == "id"


if __name__ == "__main__":
    # CI 的 Gate self-tests 以 `python3 scripts/test_<name>.py` 逐个直接执行。
    # 本文件是 pytest 风格（tmp_path fixture + 裸 assert），没有 unittest.main()
    # 入口；若直接运行而不委托 pytest，进程会在“收集 0 个用例”后静默 exit 0，
    # 形成假绿。这里显式把本文件交给 pytest 执行，失败时以非零码退出。
    raise SystemExit(pytest.main([__file__, "-v"]))

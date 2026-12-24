"""迁移链门禁测试（OPEN-API-122 / ADR-022 决策 8；V35 漏注册回归）。

覆盖两条门禁对「V1 不生成 down」的一致语义：
  - scripts/check-migrations.sh：V1 缺 down 输出 pass；缺 V2+ 增量 down 仍失败；V1 down 一旦物化必须按全量逆运算校验。
  - scripts/dev/check-rollback-independence.sh：V1 down 缺失时打印 forward-only PASS 并以 0 退出；存在时执行删除 schema 验证。

另覆盖 [6/7] 的磁盘文件集合 ↔ migrate.go migrations 切片注册集合对账
（kind/version/name 精确一致），用「删掉 V35 注册行」的负向夹具锁死
「文件与 embed 都在、却漏注册导致真实库少跑迁移」的同型回归。

用例通过符号链接复用仓库真实输入（contracts/db/internal/scripts），只把需要变异的
migrate.go 与 db/rollback 复制成可写副本，避免在仓库内造测试数据。
"""

from __future__ import annotations

import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
MIGRATIONS_GATE = REPO / "scripts" / "check-migrations.sh"
ROLLBACK_GATE = REPO / "scripts" / "dev" / "check-rollback-independence.sh"


def _run_migrations_gate(root: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        ["bash", str(MIGRATIONS_GATE), str(root)],
        capture_output=True,
        text=True,
        timeout=300,
    )


class MigrationsGateV1BaselineTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)
        (self.root / "db").mkdir()
        for rel in ("scripts", "contracts", "db/postgresql", "db/seeds", "internal"):
            os.symlink(REPO / rel, self.root / rel)
        shutil.copytree(REPO / "db" / "rollback", self.root / "db" / "rollback")

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def test_missing_v1_down_is_expected_pass(self) -> None:
        result = _run_migrations_gate(self.root)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("V1 冻结基线为 forward-only", result.stdout)
        self.assertNotIn("VIOLATION", result.stdout)

    def test_missing_incremental_down_still_fails(self) -> None:
        candidates = sorted((self.root / "db" / "rollback").glob("V2__*.down.sql"))
        self.assertTrue(candidates, "fixture 应包含 V2 增量回滚脚本")
        candidates[0].unlink()
        result = _run_migrations_gate(self.root)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("缺少回滚脚本", result.stdout)

    def test_materialized_v1_down_is_validated_not_trusted(self) -> None:
        fake = self.root / "db" / "rollback" / "V1__guliangiam_schema_init.down.sql"
        fake.write_text("DROP SCHEMA IF EXISTS guliangiam CASCADE;\n", encoding="utf-8")
        result = _run_migrations_gate(self.root)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("未删除以下声明表", result.stdout)


class RollbackIndependenceV1Tests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)
        (self.root / "scripts" / "dev").mkdir(parents=True)
        (self.root / "db" / "rollback").mkdir(parents=True)
        self.script = self.root / "scripts" / "dev" / "check-rollback-independence.sh"
        shutil.copy2(ROLLBACK_GATE, self.script)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _run(self, path_prefix: str | None = None) -> subprocess.CompletedProcess[str]:
        env = dict(os.environ)
        env["DATABASE_URL"] = "postgres://stub:stub@127.0.0.1:1/stub"
        env["ALLOW_SCHEMA_RESET"] = "1"
        if path_prefix:
            env["PATH"] = f"{path_prefix}:{env.get('PATH', '')}"
        return subprocess.run(
            ["bash", str(self.script)],
            capture_output=True,
            text=True,
            env=env,
            timeout=120,
        )

    def test_missing_v1_down_prints_forward_only_pass(self) -> None:
        result = self._run()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("PASS: V1 forward-only baseline, rollback by restore", result.stdout)
        self.assertNotIn("FAIL:", result.stdout)

    def test_existing_v1_down_runs_schema_drop_verification(self) -> None:
        bin_dir = self.root / "bin"
        bin_dir.mkdir()
        stub = bin_dir / "psql"
        stub.write_text(
            "#!/usr/bin/env bash\n"
            'for arg in "$@"; do\n'
            '  if [ "$arg" = "-tAc" ]; then echo 0; exit 0; fi\n'
            "done\n"
            "exit 0\n",
            encoding="utf-8",
        )
        stub.chmod(0o755)
        (self.root / "db" / "rollback" / "V1__guliangiam_schema_init.down.sql").write_text(
            "DROP SCHEMA IF EXISTS guliangiam CASCADE;\n", encoding="utf-8"
        )
        result = self._run(path_prefix=str(bin_dir))
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("检测到 down", result.stdout)
        self.assertIn("V1 全量回滚", result.stdout)
        self.assertNotIn("PASS: V1 forward-only baseline, rollback by restore", result.stdout)


class MigrationRegistrationReconciliationTests(unittest.TestCase):
    """[6/7] 磁盘迁移集合必须与 migrate.go 注册集合精确一致（V35 缺口回归）。"""

    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)
        (self.root / "db").mkdir()
        for rel in ("scripts", "contracts", "db/postgresql", "db/seeds"):
            os.symlink(REPO / rel, self.root / rel)
        shutil.copytree(REPO / "db" / "rollback", self.root / "db" / "rollback")

        # internal/ 下除 bootstrap 外全部符号链接回真实树；bootstrap/ 内把
        # migrate.go 复制成可写实体（负向用例要删/插注册行），三个 SQL 目录复制成
        # 真实目录——门禁的 find collect 默认不穿透作为起点的符号链接目录，软链会让
        # 磁盘集合被误判为空；其余条目（其他 Go 文件/子目录）符号链接复用。
        internal = self.root / "internal"
        bootstrap = internal / "bootstrap"
        bootstrap.mkdir(parents=True)
        for entry in (REPO / "internal").iterdir():
            if entry.name == "bootstrap":
                continue
            os.symlink(entry, internal / entry.name)
        copied_dirs = {"schema_sql", "seed_sql", "rollback_sql"}
        for entry in (REPO / "internal" / "bootstrap").iterdir():
            if entry.name == "migrate.go":
                shutil.copy2(entry, bootstrap / entry.name)
            elif entry.is_dir() and entry.name in copied_dirs:
                shutil.copytree(entry, bootstrap / entry.name)
            else:
                os.symlink(entry, bootstrap / entry.name)
        self.migrate_go = bootstrap / "migrate.go"

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _write_migrate_go(self, text: str) -> None:
        self.migrate_go.write_text(text, encoding="utf-8")

    def test_real_chain_registration_set_reconciles(self) -> None:
        result = _run_migrations_gate(self.root)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("磁盘迁移文件集合与 migrate.go 注册集合精确一致", result.stdout)
        self.assertNotIn("VIOLATION", result.stdout)

    def test_unregistered_structure_migration_fails_like_v35(self) -> None:
        lines = self.migrate_go.read_text(encoding="utf-8").splitlines(keepends=True)
        hits = [
            i
            for i, line in enumerate(lines)
            if "Kind: db.KindStructure, Version: 35," in line
        ]
        self.assertEqual(len(hits), 1, "夹具前置：真实链应恰好有一行 structure V35 注册")
        del lines[hits[0]]
        self._write_migrate_go("".join(lines))

        result = _run_migrations_gate(self.root)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(
            "磁盘 structure 迁移 V35__notification_deliveries_notification_suppressions.sql"
            " 未在 internal/bootstrap/migrate.go 的 migrations 切片注册",
            result.stdout,
        )

    def test_registered_ghost_without_disk_file_fails(self) -> None:
        text = self.migrate_go.read_text(encoding="utf-8")
        marker = '\t{Kind: db.KindData, Version: 1,'
        self.assertEqual(text.count(marker), 1, "夹具前置：Data V1 注册锚点应唯一")
        ghost = (
            '\t{Kind: db.KindStructure, Version: 99, '
            'Name: "ghost_registration_fixture", SQL: schemaDDLV35},\n'
        )
        self._write_migrate_go(text.replace(marker, ghost + marker, 1))

        result = _run_migrations_gate(self.root)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("migrate.go 注册了 structure V99", result.stdout)
        self.assertIn("幽灵注册", result.stdout)

    def test_unregistered_data_migration_fails(self) -> None:
        lines = self.migrate_go.read_text(encoding="utf-8").splitlines(keepends=True)
        hits = [
            i
            for i, line in enumerate(lines)
            if "Kind: db.KindData, Version: 2," in line
        ]
        self.assertEqual(len(hits), 1, "夹具前置：真实链应恰好有一行 data V2 注册")
        del lines[hits[0]]
        self._write_migrate_go("".join(lines))

        result = _run_migrations_gate(self.root)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(
            "磁盘 data 迁移 V2__admin_profile_enrich.sql 未在 "
            "internal/bootstrap/migrate.go 的 migrations 切片注册",
            result.stdout,
        )


if __name__ == "__main__":
    unittest.main()

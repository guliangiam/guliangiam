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


class RegistrationReconciliationTests(unittest.TestCase):
    """磁盘迁移集合 ↔ internal/bootstrap/migrate.go 注册集合双向对账。

    覆盖 check-migrations.sh 的 kind/version/name 对账：structure/data 双链，
    以及 db/postgresql↔schema_sql、db/rollback↔rollback_sql、db/seeds↔seed_sql
    镜像；另覆盖远端 #23 独有的「同 kind+version 重复注册」检测。变异用例证明
    漏注册/幽灵文件/重复注册必须让门禁变红。
    """

    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)
        (self.root / "db").mkdir()
        (self.root / "internal").mkdir()
        # 只读大树直接符号链接；会被用例变异的迁移目录复制为可写副本。
        for rel in ("scripts", "contracts", "db/seeds"):
            os.symlink(REPO / rel, self.root / rel)
        shutil.copytree(REPO / "db" / "postgresql", self.root / "db" / "postgresql")
        shutil.copytree(REPO / "db" / "rollback", self.root / "db" / "rollback")

        bootstrap_src = REPO / "internal" / "bootstrap"
        bootstrap_dst = self.root / "internal" / "bootstrap"
        bootstrap_dst.mkdir(parents=True)
        for entry in (REPO / "internal").iterdir():
            if entry.name == "bootstrap":
                continue
            os.symlink(entry, self.root / "internal" / entry.name)
        for entry in bootstrap_src.iterdir():
            # migrate.go 与三个 SQL 目录需要可写（删注册行/放幽灵文件）；
            # 其余 .go 等只读文件符号链接即可。
            if entry.name == "migrate.go" or entry.is_dir():
                if entry.is_dir():
                    shutil.copytree(entry, bootstrap_dst / entry.name)
                else:
                    shutil.copy2(entry, bootstrap_dst / entry.name)
            else:
                os.symlink(entry, bootstrap_dst / entry.name)
        self.migrate_go = bootstrap_dst / "migrate.go"

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _remove_registration_line(self, needle: str) -> None:
        text = self.migrate_go.read_text(encoding="utf-8")
        lines = text.splitlines(keepends=True)
        kept = [line for line in lines if needle not in line]
        self.assertNotEqual(
            len(kept), len(lines), f"fixture migrate.go 未找到注册行：{needle}"
        )
        self.migrate_go.write_text("".join(kept), encoding="utf-8")

    def test_clean_fixture_reconciles_green(self) -> None:
        # 守卫：覆盖式 fixture 本身必须让门禁通过，否则三个变异红用例可能是误报。
        result = _run_migrations_gate(self.root)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("双向一致", result.stdout)

    def test_v35_missing_registration_is_red(self) -> None:
        self._remove_registration_line("Kind: db.KindStructure, Version: 35")
        result = _run_migrations_gate(self.root)
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("V35", result.stdout)
        self.assertIn("未在 Migrations() 注册", result.stdout)

    def test_ghost_v99_migration_files_are_red(self) -> None:
        ghost = "-- ghost registration reconciliation fixture\n"
        (self.root / "internal" / "bootstrap" / "schema_sql" / "V99__ghost.sql").write_text(
            ghost, encoding="utf-8"
        )
        (self.root / "db" / "postgresql" / "V99__ghost.sql").write_text(
            ghost, encoding="utf-8"
        )
        result = _run_migrations_gate(self.root)
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("V99", result.stdout)
        self.assertIn("未在 Migrations() 注册", result.stdout)

    def test_data_v2_missing_registration_is_red(self) -> None:
        self._remove_registration_line("Kind: db.KindData, Version: 2")
        result = _run_migrations_gate(self.root)
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("V2", result.stdout)
        self.assertIn("data 链注册", result.stdout)

    def test_duplicate_same_kind_version_registration_is_red(self) -> None:
        # 远端 #23 独有守卫：同一 kind+version 在 migrations 链中登记两条时，
        # 集合双向对账（以 version+name 为键）无法识别，必须由重复注册检测报红。
        needle = "Kind: db.KindStructure, Version: 35"
        text = self.migrate_go.read_text(encoding="utf-8")
        lines = text.splitlines(keepends=True)
        hits = [i for i, line in enumerate(lines) if needle in line]
        self.assertEqual(len(hits), 1, "夹具前置：真实链应恰好有一行 structure V35 注册")
        # 整条注册在同一物理行（{Kind..., SQL: ..., DownSQL: ...},），原样复制一行
        # 插入其后即得到合法的重复 slice 元素。
        lines.insert(hits[0] + 1, lines[hits[0]])
        self.migrate_go.write_text("".join(lines), encoding="utf-8")

        result = _run_migrations_gate(self.root)
        self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("重复注册", result.stdout)
        self.assertIn("V35", result.stdout)


if __name__ == "__main__":
    unittest.main()

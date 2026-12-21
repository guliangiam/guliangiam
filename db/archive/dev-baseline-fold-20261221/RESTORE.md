# DEV-BASELINE-FOLD-20261221 归档恢复说明

> 本目录是开发期基线折叠（Plan A）的 **C1 archive-only** 证据归档。C1 不修改活动 Schema、迁移、embed 注册、测试期望或发布清单；归档中的旧链与 V35 WIP 均不是活动运行时链。

## 1. 归档基线

- 纪元：`DEV-BASELINE-FOLD-20261221`
- C1 分支：`chore/db-dev-baseline-fold-20261221`
- 折叠前审批基线 / Phase 0 tip：`b615e4a857e72ab697f15a9e6c271272ad1f51ca`
- 远端 `origin/develop` 基线：`1a8d1d948ed8282809cdfba775ed89e681b80424`
- 归档前标签：`pre-dev-baseline-fold-20261221`（注解标签对象 `6a39b8600b34b3208b2009afde5c4499db7f9a66`，指向 `b615e4a`）
- V35 WIP 来源：`4239d49fe4e4d37d745558e7aa6af995ee7cc0d9`（远端 `refs/heads/db/migration-quality-hardening` 的归档时快照）

## 2. 目录布局

```text
dev-baseline-fold-20261221/
├── FOLD-MANIFEST.yaml
├── RESTORE.md
├── SHA256SUMS
├── files/                         # b615e4a 上活动旧链的逐字节副本
│   ├── contracts/schema/          # 14 个顶层声明 + history/active/V1..V34（每版 14 个 YAML）
│   ├── contracts/registries/      # C1 时注册表副本
│   ├── db/postgresql/V1..V34
│   ├── db/rollback/V2..V34
│   ├── db/seeds/V1
│   ├── db/mysql|gaussdb|kingbasees/V1
│   ├── db/generated/{postgresql,mysql,gaussdb,kingbasees}/current.up.sql
│   ├── deploy/release/v1-checksums.sha256
│   └── internal/bootstrap/{schema_sql,rollback_sql,seed_sql}
├── ledger/
│   ├── EXPORT-MISSING.md
│   └── schema_migrations.UNAVAILABLE.csv   # 仅表头；不是真实账本导出
├── evidence/gates/                # C1 门禁 stdout/stderr 与退出码
└── wip-evidence/dba-sandbox-4239d49/v35-unregistered-candidate/
    ├── V35-DELTA-SUMMARY.md/.sha256
    ├── declaration/80_governance.yaml + 限定 patch
    ├── postgresql/ rollback/ bootstrap-schema_sql/ bootstrap-rollback_sql/
    ├── active-V35/                # 14 个冻结快照
    ├── generated-dialects/        # 四方言 current.up.sql 与 MySQL/GaussDB/KingbaseES V1 WIP
    ├── embed/migrate.go.txt + patch       # 原 migrate.go；追加 .txt 防止 Go 工具加载
    ├── test-expectations/                 # 4239 版测试期望（*.go.txt）+ base→4239 patch
    ├── generated-docs/governance.md
    ├── m003-gate-results/         # 历史红基线、4239 复跑绿证据、logs-77-78 索引
    └── git-evidence/              # 来源、对象恢复、diff/name-status/status
```

## 3. 完整性校验

在本目录执行：

```bash
sha256sum -c SHA256SUMS
```

`SHA256SUMS` 覆盖 `files/`、`ledger/`、`wip-evidence/`、`evidence/` 下的全部文件；按设计不覆盖 `FOLD-MANIFEST.yaml`、`RESTORE.md` 与 `SHA256SUMS` 自身。

C1 组装后的逐副本来源校验结果为：`verified_pass=672`、`verified_fail=0`，详见
`evidence/gates/archive-copy-verification.log`。

### 3.1 Go 包加载隔离修正（2026-12-22）

测试负责人复跑 G3 时发现：归档中的 3 个 V35 WIP `.go` 文件会被 `go list ./...` / `go test ./...`
当作当前模块源码加载。修正提交不改写 C1/F1/F2 历史，只把以下文件以 `R100` 重命名为 `.go.txt`；
Git 与 SHA-256 均确认内容逐字节未变：

| 归档内当前路径 | 恢复为原始路径 |
| --- | --- |
| `wip-evidence/dba-sandbox-4239d49/v35-unregistered-candidate/embed/migrate.go.txt` | 同目录 `migrate.go` |
| `wip-evidence/dba-sandbox-4239d49/v35-unregistered-candidate/test-expectations/migrate_bootstrap_admin_test.go.txt` | 同目录 `migrate_bootstrap_admin_test.go` |
| `wip-evidence/dba-sandbox-4239d49/v35-unregistered-candidate/test-expectations/migration_set_test.go.txt` | 同目录 `migration_set_test.go` |

需要恢复 WIP 源码形态时，在对应目录去掉 `.txt` 后缀即可，例如：

```bash
cd wip-evidence/dba-sandbox-4239d49/v35-unregistered-candidate
mv embed/migrate.go.txt embed/migrate.go
mv test-expectations/migrate_bootstrap_admin_test.go.txt test-expectations/migrate_bootstrap_admin_test.go
mv test-expectations/migration_set_test.go.txt test-expectations/migration_set_test.go
```

同名 `.patch` 文件是文本证据，仍保留原始 patch 内容与其中的旧路径字符串；它们不是 `.go` 源文件，
不会被 Go 工具加载。归档内未发现 `go.mod` 或 `go.sum`。

修正前证据（RC=1）：

- `evidence/gates/c1-loader-pre-go-list-all.log`
- `evidence/gates/c1-loader-pre-go-list-archive.log`

关键错误为 embed 文件的 `//go:embed` 相对路径在归档目录中不成立，以及同一测试目录存在
`bootstrap` 与 `db` 两个包名。

修正后证据：

- `evidence/gates/c1-loader-post-go-list-all.log`：`go list ./...` RC=0，573 个包，`db/archive` 命中 0；
- `evidence/gates/c1-loader-post-go-list-archive.log`：`go list ./db/archive/...` RC=0，输出 `matched no packages`；
- `evidence/gates/c1-loader-post-go-test-all.log`：`go test ./... -count=1` RC=0，`db/archive` 命中 0、`FAIL` 行 0；
- `SHA256SUMS.remediation-verify.log`：修正后 739 个载荷条目 `sha256sum -c` 全部 OK。

上述 `go test ./...` 是本沙箱默认 Go 测试套件证据；需要真实 PostgreSQL 的集成用例仍受 DSN/build tag
约束，不能替代测试负责人的真实 PG18 app-DSN 复跑证据。

## 4. 只读检查旧链，不覆盖当前工作树

推荐先复制到临时目录：

```bash
mkdir -p /tmp/dev-baseline-fold-old-chain
cp -a files/. /tmp/dev-baseline-fold-old-chain/
find /tmp/dev-baseline-fold-old-chain -type f | sort
```

也可以直接从 Git 标签读取任一文件：

```bash
git show pre-dev-baseline-fold-20261221:db/postgresql/V34__example.sql
git show pre-dev-baseline-fold-20261221:contracts/schema/80_governance.yaml
```

## 5. 单文件恢复

只有在后续评审明确需要恢复某个旧文件时，才执行单文件复制；不要整目录覆盖 C2/C3 后的新基线：

```bash
cp -a files/<repo-relative-path> <repo-relative-path>
```

或从标签恢复：

```bash
git show pre-dev-baseline-fold-20261221:<repo-relative-path> > <repo-relative-path>
```

恢复后必须重新运行对应生成器与门禁，并由评审确认；C1 本身不执行任何恢复写回。

## 6. V35 WIP 的性质与恢复边界

`wip-evidence/.../v35-unregistered-candidate/` 保存的是 `4239d49` 中**未在 `Migrations()` 注册**的 V35 候选全套证据：

- 7 个 FK 支撑索引新增；
- 1 个被唯一约束最左前缀覆盖的冗余索引删除；
- V35 SQL/回滚、embed 变量、14 个快照、四方言 WIP、测试期望和摘要。

它不是可直接应用到 C2 后活动树的正式迁移。C2 的目标是把最终索引语义合并进折叠后的声明式基线并重新生成；是否保留独立折叠后版本号由 C2/C3 设计与评审决定。禁止把该目录中的 V35 文件直接复制到活动 `db/postgresql/` 或 `internal/bootstrap/` 后宣称 C1 完成。

## 7. 账本导出缺口

C1 沙箱没有可用的共享 dev/CI PostgreSQL 只读 DSN、`psql` 或 `pg_dump`，PostgreSQL MCP profile 为空。因此：

- `ledger/schema_migrations.UNAVAILABLE.csv` 仍只有 `kind,version,name,checksum,applied_at,execution_ms` 表头；
- 它**不是**真实 `guliangiam.schema_migrations` 导出；
- 测试负责人报告其已导出 clean replay ledger；该账本在本轮仅作外部参考，未提供可归档文件或授权只读 DSN，因此没有替换本 CSV，也没有伪造导出；
- 获得授权只读 DSN 或正式 ledger 交付文件后，应按设计 §3.3 导出/归档每个仍需保留的旧库 CSV，必要时补 `pg_dump --data-only --table=guliangiam.schema_migrations` 备份，更新 `ledger/`、`SHA256SUMS` 与评审记录；
- 禁止把 DSN、口令或完整连接串写入归档。

## 8. 撤销 C1

C1 提交只新增 `db/archive/dev-baseline-fold-20261221/`。如需从分支历史撤销该提交，优先使用经过评审的安全方式：

```bash
git revert <c1-archive-commit-sha>
```

不要使用 `git reset --hard`、强制推送或删除 `pre-dev-baseline-fold-20261221` 标签，除非另行获得明确授权。

2026-12-22 的 Go 加载隔离是追加的独立修正提交，仅重命名本归档内 3 个 WIP Go 文件并更新归档元数据/证据；
C1、F1、F2 的提交 SHA 与历史均保持不变。

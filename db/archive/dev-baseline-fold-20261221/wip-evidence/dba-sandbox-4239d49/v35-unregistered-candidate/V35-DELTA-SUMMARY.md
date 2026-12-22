# V35 Delta 与折叠路径只读摘要

- 生成时间：2026-12-21
- 仓库：`/workspace/guliangiam-6cdah8oh`
- 当前分支：`db/migration-quality-hardening`
- 当前 HEAD：`4239d49fe4e4d37d745558e7aa6af995ee7cc0d9`
- 基线：`1a8d1d948ed8282809cdfba775ed89e681b80424`（远端 `refs/heads/develop`）
- 性质：**只读核查与方案整理**。本文件不补注册 V35、不改迁移、不 reset/checkout/commit/删除文件。
- 证据边界：本地为 shallow 仓库，缺 `1a8d1d94` 对象；`1a8d1d94 -> 873c92b` 使用 GitHub Compare 补丁与远端元数据，`873c92b -> 4239d49` 使用本地 Git diff。运行时结论以当前工作树代码和已复跑的定向 Go 测试为准。

---

## 0. 一句话结论

1. **V35 不是新的通知业务表迁移**，而是 M-003 对 V34 通知台账域的索引硬化候选：补 7 个 FK 前导支撑索引、删除 1 个被唯一约束覆盖的冗余普通索引。
2. V35 已生成 SQL、回滚、embed 变量、14 个快照和测试期望，但 `Migrations()` slice **仍未登记 V35**；因此当前运行时链仍是 `structure V1..V34 + data V1/V2 = 36`，而测试期望为 37，定向测试为红。
3. 若架构师批准开发期整体折叠（Plan A），**更干净的目标是把 V35 的最终索引态并入新的 `structure:V1`**，不再保留活动 V35；只有在需要把索引硬化作为可独立评审、可单独回滚的增量时，才把 V1–V34 折叠为新 baseline V1，并将该索引变更重编号为折叠后的 `structure:V2`。
4. 当前 `4239d49` 是混合自动快照：M-001、M-002、M-004、M-003/V35、DBH 测试稳定性修复和环境/生成物更新被放入同一提交；从干净 `origin/develop` 重建时应拆开。

---

## 1. V35 的对象级 Delta（相对 V34）

### 1.1 总览

V35 前向脚本：[db/postgresql/V35__notification_deliveries_notification_suppressions.sql](file:///workspace/guliangiam-6cdah8oh/db/postgresql/V35__notification_deliveries_notification_suppressions.sql)

文件头声明：

```text
新增表 0 张
删表 0 张
0 张表有列变更（ADD/DROP/ALTER）
列改名 0 处
```

逐项核对 `contracts/schema/history/active/V34` 与 `V35` 后，语义 diff 只出现在 `80_governance.yaml`，且只涉及索引声明。

| 维度 | V35 相对 V34 的变化 |
|---|---|
| 新增表 | **0** |
| 删除表 | **0** |
| 新增列 / 删除列 / 改列 / 改名 | **0** |
| 新增约束 | **0**；未新增 FK、CHECK、UNIQUE 或 PK |
| 删除约束 | **0** |
| 新增索引 | **7** |
| 删除索引 | **1**（冗余普通索引，唯一约束索引保留） |
| RLS / Policy | **无变化**；相关表在 V34 已启用并强制 RLS |
| 函数 / 触发器 / 扩展 | **无对象定义变化** |
| 加密列 / sealed 列 | **无变化**；`notification_deliveries.recipient_enc` 等列保持 V34 状态 |
| 数据回填 / DML | **无业务 DML**；前向脚本只有 DDL、索引和宽口径 GRANT |
| 事务形态 | 生成器输出 `BEGIN; ... COMMIT;`；使用普通 `CREATE INDEX IF NOT EXISTS` / `DROP INDEX IF EXISTS`，**不是** `CREATE INDEX CONCURRENTLY` |

> 运维含义：若未来决定保留正式 V35，普通事务内建索引会持有相应锁；是否需要改为 `CONCURRENTLY`、在线 DDL 或维护窗口执行，属于架构师/DBA/发布流程裁决，本摘要不自行改脚本。

### 1.2 新增的 7 个 FK 支撑索引

| # | 表 | 新索引 | 索引列 | 支撑的既有外键 / 说明 |
|---:|---|---|---|---|
| 1 | `notification_template_versions` | `idx_notification_template_versions_organization` | `(organization_id)` | 支撑 `organization_id -> organizations.id` |
| 2 | `notification_deliveries` | `idx_notification_deliveries_user` | `(user_id)` | 支撑 `user_id -> users.id`，`ON DELETE SET NULL` |
| 3 | `notification_deliveries` | `idx_notification_deliveries_provider` | `(provider_id)` | 支撑 `provider_id -> notification_providers.id`，`ON DELETE SET NULL` |
| 4 | `notification_deliveries` | `idx_notification_deliveries_binding` | `(binding_id)` | 支撑 `binding_id -> notification_channel_bindings.id`，`ON DELETE SET NULL` |
| 5 | `notification_deliveries` | `idx_notification_deliveries_template_version` | `(template_version_id)` | 支撑 `template_version_id -> notification_template_versions.id`，`ON DELETE SET NULL` |
| 6 | `notification_deliveries` | `idx_notification_deliveries_fallback` | `(fallback_of)` | 支撑自引用 FK `fallback_of -> notification_deliveries.id`，`ON DELETE SET NULL` |
| 7 | `notification_suppressions` | `idx_notification_suppressions_organization` | `(organization_id)` | 支撑 `organization_id -> organizations.id`，`ON DELETE CASCADE`；该列可为 NULL，不能用 `scope_organization_id` 的唯一索引替代 |

前向 SQL 对应语句：

```sql
CREATE INDEX IF NOT EXISTS idx_notification_deliveries_user
  ON guliangiam.notification_deliveries (user_id);
CREATE INDEX IF NOT EXISTS idx_notification_deliveries_provider
  ON guliangiam.notification_deliveries (provider_id);
CREATE INDEX IF NOT EXISTS idx_notification_deliveries_binding
  ON guliangiam.notification_deliveries (binding_id);
CREATE INDEX IF NOT EXISTS idx_notification_deliveries_template_version
  ON guliangiam.notification_deliveries (template_version_id);
CREATE INDEX IF NOT EXISTS idx_notification_deliveries_fallback
  ON guliangiam.notification_deliveries (fallback_of);
CREATE INDEX IF NOT EXISTS idx_notification_suppressions_organization
  ON guliangiam.notification_suppressions (organization_id);
CREATE INDEX IF NOT EXISTS idx_notification_template_versions_organization
  ON guliangiam.notification_template_versions (organization_id);
```

### 1.3 删除的 1 个冗余索引

V34 在 `notification_delivery_attempts` 上同时存在：

```sql
CONSTRAINT uq_notification_delivery_attempts_delivery_attempt
  UNIQUE (delivery_id, attempt_no);

CREATE INDEX idx_notification_delivery_attempts_delivery
  ON guliangiam.notification_delivery_attempts (delivery_id, attempt_no);
```

唯一约束会创建等价唯一索引，并已覆盖 `(delivery_id, attempt_no)` 的最左前缀；普通索引 `idx_notification_delivery_attempts_delivery` 被判定为冗余。

V35 前向脚本执行：

```sql
DROP INDEX IF EXISTS idx_notification_delivery_attempts_delivery;
```

保留：

```sql
uq_notification_delivery_attempts_delivery_attempt
```

因此 `delivery_id` 外键和 `ON CONFLICT (delivery_id, attempt_no)` 仍可使用唯一约束索引。

### 1.4 回滚脚本的逆运算

回滚文件：[db/rollback/V35__notification_deliveries_notification_suppressions.down.sql](file:///workspace/guliangiam-6cdah8oh/db/rollback/V35__notification_deliveries_notification_suppressions.down.sql)

回滚操作：

1. 重建被删除的冗余普通索引：

   ```sql
   CREATE INDEX IF NOT EXISTS idx_notification_delivery_attempts_delivery
     ON guliangiam.notification_delivery_attempts (delivery_id, attempt_no);
   ```

2. 删除 V35 新增的 7 个索引：
   - `idx_notification_template_versions_organization`
   - `idx_notification_suppressions_organization`
   - `idx_notification_deliveries_fallback`
   - `idx_notification_deliveries_template_version`
   - `idx_notification_deliveries_binding`
   - `idx_notification_deliveries_provider`
   - `idx_notification_deliveries_user`

回滚脚本不显式 `REVOKE` 前向脚本中的宽口径 `GRANT`；这些 GRANT 是对应用角色的幂等授权声明，不是 V35 新建表的专属授权差量。

### 1.5 RLS、加密列与数据语义

- `notification_deliveries`、`notification_delivery_attempts`、`notification_suppressions`、`notification_template_versions` 的 RLS、policy、CHECK、FK 均沿用 V34。
- `recipient_enc TEXT NOT NULL` 等信封加密列没有类型、可空性、默认值或注释变化。
- V35 不包含 seed、回填、租户修复或 V31/V32 类兼容 DML。
- 前向脚本末尾的 GRANT 为生成器常规重授权：

  ```sql
  GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA guliangiam TO guliangiam_app;
  GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA guliangiam TO guliangiam_app;
  ```

---

## 2. V35 与 M-003 的关系

### 2.1 M-003 是治理工单，V35 是其候选落地迁移

过程工单 [M003-M004-REMEDIATION-TICKETS.md](file:///workspace/guliangiam-6cdah8oh/.trae/documents/db-hardening-20261221/M003-M004-REMEDIATION-TICKETS.md#L15-L89) 记载：

- `DBH-M003-A`：`check-fk-coverage.py` 检出 7 个物理 FK 缺少以 FK 列开头的支撑索引。
- `DBH-M003-B`：`check-redundant-index.py` 检出 1 个冗余索引，被 `uq_notification_delivery_attempts_delivery_attempt` 最左前缀覆盖。
- 工单初始状态明确写着“待架构师 / DBA 二次裁决；本轮不实施 Schema、迁移或检查器规则变更”“不新增 V35 迁移”。

当前工作树中的 V35 内容与该工单的 7 增 1 删**逐项对应**；生成日志也记录：

```text
wrote db/generated/postgresql/current.up.sql
wrote db/postgresql/V35__notification_deliveries_notification_suppressions.sql
wrote internal/bootstrap/schema_sql/V35__...sql
wrote db/rollback/V35__...down.sql
frozen contracts/schema/history/active/V35
```

后续只读日志显示：

- `logs/77-m003-fk-coverage-after.exit = 0`
- `logs/78-m003-redundant-index-after.exit = 0`
- 输出：`PASS: 引用完整性分类完整 ... 外键支撑索引缺失 0 列`
- 输出：`PASS: 无冗余索引（D9；共扫描 175 张表）`

### 2.2 定性

- **从内容看**：V35 就是 M-003 的正式版本化迁移候选，而不是另一组无关通知表业务变更。
- **从运行时状态看**：它尚未完成“正式迁移登记”：embed 变量已加，但 `Migrations()` slice 缺 V35 条目，Go 链测试仍失败。
- **从授权状态看**：工单要求另行批准；当前证据只能证明后续工作区生成了候选产物并被自动快照提交，不能证明架构师已完成正式批准或真实 PG replay 验收。因此不能把它当作“已闭合的 M-003 正式迁移”。

---

## 3. V35 / M-003 涉及的全部文件

### 3.1 声明层与活动快照（15 个）

修改：

- [contracts/schema/80_governance.yaml](file:///workspace/guliangiam-6cdah8oh/contracts/schema/80_governance.yaml)

新增 V35 快照目录 `contracts/schema/history/active/V35/` 下 14 个文件：

- `00_infra.yaml`
- `00_platform.yaml`
- `10_tenant.yaml`
- `20_identity.yaml`
- `30_authz.yaml`
- `40_session.yaml`
- `50_protocol.yaml`
- `60_audit.yaml`
- `70_commerce.yaml`
- `75_ai_gateway.yaml`
- `80_governance.yaml`
- `82_support.yaml`
- `85_workload.yaml`
- `90_metering.yaml`

这 14 个文件是生成器冻结的全量快照；逐目录 diff 显示只有 `80_governance.yaml` 有索引语义变化，其余 13 个是版本快照复制。

### 3.2 版本化 SQL 与 embed 镜像（4 个）

新增：

- [db/postgresql/V35__notification_deliveries_notification_suppressions.sql](file:///workspace/guliangiam-6cdah8oh/db/postgresql/V35__notification_deliveries_notification_suppressions.sql)
- [db/rollback/V35__notification_deliveries_notification_suppressions.down.sql](file:///workspace/guliangiam-6cdah8oh/db/rollback/V35__notification_deliveries_notification_suppressions.down.sql)
- [internal/bootstrap/schema_sql/V35__notification_deliveries_notification_suppressions.sql](file:///workspace/guliangiam-6cdah8oh/internal/bootstrap/schema_sql/V35__notification_deliveries_notification_suppressions.sql)
- [internal/bootstrap/rollback_sql/V35__notification_deliveries_notification_suppressions.down.sql](file:///workspace/guliangiam-6cdah8oh/internal/bootstrap/rollback_sql/V35__notification_deliveries_notification_suppressions.down.sql)

### 3.3 四方言 current / V1 生成物（7 个，均为修改）

- [db/generated/postgresql/current.up.sql](file:///workspace/guliangiam-6cdah8oh/db/generated/postgresql/current.up.sql)
- [db/generated/mysql/current.up.sql](file:///workspace/guliangiam-6cdah8oh/db/generated/mysql/current.up.sql)
- [db/generated/gaussdb/current.up.sql](file:///workspace/guliangiam-6cdah8oh/db/generated/gaussdb/current.up.sql)
- [db/generated/kingbasees/current.up.sql](file:///workspace/guliangiam-6cdah8oh/db/generated/kingbasees/current.up.sql)
- [db/mysql/V1__guliangiam_schema_init.sql](file:///workspace/guliangiam-6cdah8oh/db/mysql/V1__guliangiam_schema_init.sql)
- [db/gaussdb/V1__guliangiam_schema_init.sql](file:///workspace/guliangiam-6cdah8oh/db/gaussdb/V1__guliangiam_schema_init.sql)
- [db/kingbasees/V1__guliangiam_schema_init.sql](file:///workspace/guliangiam-6cdah8oh/db/kingbasees/V1__guliangiam_schema_init.sql)

注意：

- `db/postgresql/V1__guliangiam_schema_init.sql` **没有**出现在 `873c92b -> 4239d49` 的 V35/M-003 diff 中；PG 冻结 V1 保持旧基线，V35 以独立版本文件增量存在。
- MySQL/GaussDB/KingbaseES 的 `V1__...sql` 被生成器一并重写为当前全量方言产物，这也是 release manifest 中方言 V1 checksum 漂移的直接来源之一。该生成策略与 release manifest 冻结口径需要折叠设计统一裁决。

### 3.4 生成文档与运行时/测试登记（4 个）

- [docs/generated/database/governance.md](file:///workspace/guliangiam-6cdah8oh/docs/generated/database/governance.md)：索引字典更新。
- [internal/bootstrap/migrate.go](file:///workspace/guliangiam-6cdah8oh/internal/bootstrap/migrate.go#L124-L137)：增加 V35 up/down `//go:embed` 变量；**未增加 `Migrations()` slice 条目**。
- [internal/bootstrap/migrate_bootstrap_admin_test.go](file:///workspace/guliangiam-6cdah8oh/internal/bootstrap/migrate_bootstrap_admin_test.go#L111-L115)：总数期望改为 37、文案改为 V1..V35；但 `want` 表仍只列到 V34。
- [internal/platform/db/migration_set_test.go](file:///workspace/guliangiam-6cdah8oh/internal/platform/db/migration_set_test.go#L33-L37)：structure 数期望从 34 改为 35。

### 3.5 当前未闭合的测试证据

本轮复用的定向实测结果：

```text
TestMigrationsDeclareContiguousStructureChainAndSingleDataBaseline:
FAIL: chain must declare structure V1..V35 + data V1/V2, got 36

TestStructureSchemaFilesAreRegistered:
FAIL: schema file "V35__notification_deliveries_notification_suppressions.sql"
      is not registered in Migrations()

TestEmbeddedMigrationSetPlansCleanly:
FAIL: expected 35, actual 34
```

而 `bash scripts/check-migrations.sh` 仍 RC=0，因为静态门禁检查文件链、快照、配对和 embed 覆盖，不执行运行时 `Migrations()` slice 的注册断言。

---

## 4. 折叠方案对比：并入新 `structure:V1` 还是作为折叠后 `structure:V2`

### 4.1 当前活动链事实

尽管 `contracts/schema/history/active/V35` 和 V35 SQL 已存在，运行时活动链仍是：

```text
structure: V1, V2, ..., V34
data:      V1 (seed), V2 (admin_profile_enrich)
total:     36 migrations
```

`(kind, version)` 是迁移身份的一部分，因此 `structure:V2` 与 `data:V2` 可以共存，不构成版本主键冲突。

### 4.2 方案 A：V35 最终态并入新的 `structure:V1`（开发期整体 rebaseline）

**目标形态**

```text
structure: V1   # 由当前声明最终态重渲染，包含 M-003 的 7 增 1 删
data:      V1   # guliangiam_seed_init
data:      V2   # admin_profile_enrich 冻结历史数据富化
total:     3 migrations
```

**最终活动链影响**

- `contracts/schema/history/active/` 只保留新的 `V1/` 全量快照；该快照必须等于当前 `contracts/schema/*.yaml`。
- 新 V1 不是当前旧的 `db/postgresql/V1__...sql` 原文，而是包含 V2–V35 最终结构对象的重渲染基线。
- V35 活动迁移、回滚和 `active/V35/` 从活动链移除；其内容不丢失，因为索引最终态进入新 V1，旧文件进入归档/Git 历史。
- data V1/V2 链保持不变；不得新增 seed 版本。

**归档范围建议（位置待架构师/文档治理裁决）**

- 旧 `db/postgresql/V1__...sql` 至 `V34__...sql`，以及未完成但需留证的 V35 candidate。
- 旧 `db/rollback/V2__...down.sql` 至 `V34__...down.sql`，以及 V35 down。
- `internal/bootstrap/schema_sql/` 与 `internal/bootstrap/rollback_sql/` 中的镜像。
- `contracts/schema/history/active/V1..V35/` 旧快照。
- 折叠前 release manifest、checksum 清单、`schema_migrations` 导出、Git bundle/归档分支或 tag 信息。
- 建议的仓内归档目录可以是 `db/archive/pre-squash-20261221/` 或正式发布归档 tag；**当前不移动、不删除**，需架构师最终指定。

**Checksum 影响**

需要区分两套 checksum：

1. **运行时迁移账本 checksum**：绑定 `Migrations()` 中每个嵌入 SQL 的内容。
   - 新 V1 内容必然不同于旧 V1，旧开发库启动会因已应用 V1 checksum 不匹配而 fail-closed。
   - 旧库账本中的 V2–V34 在新镜像缺失，也会触发“database contains migration not present in image”拒绝。
   - 不应手工 UPDATE/DELETE `schema_migrations` 强迫启动。
2. **发布清单 `deploy/release/v1-checksums.sha256`**：
   - 当前清单在 P0 时已经漂移：PG V1 manifest 为 `5457ed73...`，实际旧 V1 为 `0fddbf45...`。
   - 折叠后 PG/MySQL/GaussDB/KingbaseES V1 与 `contracts/schema/history/active/V1/` 目录摘要都会再次变化；必须按正式发布流程重算 manifest 并附四方言/真实 PG 证据。
   - 该 manifest 不被 Go 运行时迁移代码读取，因此其漂移影响 release readiness/OPEN-API-57，不影响当前迁移账本执行。

**测试影响**

- `TestMigrationsDeclareContiguousStructureChainAndSingleDataBaseline`：总数期望应从当前 37 改为 **3**，`want` 表改为 structure V1 + data V1/V2。
- `TestEmbeddedMigrationSetPlansCleanly`：structure 期望从 35 改为 **1**。
- `TestStructureSchemaFilesAreRegistered`：`schema_sql/` 中结构文件应只有新 V1，并与 `Migrations()` 一一对应。
- `check-active-schema-history.py`：活动快照应连续从 V1 开始且最新快照等于当前声明；折叠后只有 V1。
- 回滚独立性脚本/测试：旧 V2–V35 的 incremental down 不再属于活动链；基线 forward-only 口径需同步，不能继续断言 34/35 个结构回滚。
- 需复跑：`check-migrations.sh`、`check-generated-zero-diff.sh`、`check-schema-parity.py`、`check-fk-coverage.py`、`check-redundant-index.py`、`check-rls.sh`、`check-encrypted-columns.py`、真实 PG 空库 replay、启动四场景和非 superuser RLS 验收。

**优点**

- 活动链最短，适合尚无生产/staging 持久环境的开发期 rebaseline。
- 不会把未注册、未验收的 V35 半成品身份带入新链。
- M-003 索引最终态与 175 表、RLS、FK、函数、授权一起作为新基线验收。

**代价/风险**

- 旧开发库必须备份后重置重建；不提供原地升级。
- V31/V32 等过程性 DML 无法从最终 DDL 反推，只能保留旧链归档和种子最终语义。
- 需要正式 ADR/CHANGELOG/Runbook、release manifest 和旧链归档证据。

### 4.3 方案 B：V1–V34 折叠为新 baseline V1，M-003 重编号为折叠后 `structure:V2`

**目标形态**

```text
structure: V1   # V1–V34 的结构最终态，但不含 M-003 的 7 增 1 删
structure: V2   # 等价于当前 V35 的索引增量，重编号/重生成
data:      V1   # seed
data:      V2   # admin_profile_enrich
total:     4 migrations
```

**最终活动链影响**

- 活动快照为 `active/V1/` 与 `active/V2/`，版本连续。
- 当前 `V35__...` 文件名和版本号不能直接保留：若新 baseline 后直接出现 V35，会形成 V2–V34 断号，违反连续链校验和 `VerifyMigrationSet` 的概率很高。
- 必须通过生成器/经批准的折叠工具把候选 V35 内容重渲染为新的 `V2__...sql`、down、embed、快照和测试，而不是手改生成物。
- 新 `structure:V2` 与既有 `data:V2` 因 kind 不同可共存。

**归档范围**

- 归档旧 V1–V34 活动迁移、回滚、快照和 checksum 证据。
- 当前旧编号 V35 candidate 可作为“折叠前候选产物”归档；其 SQL 语义被新 structure V2 继承后，活动目录不再保留 V35。
- 新活动链保留 V1 baseline 与 V2 索引增量的完整 up/down。

**Checksum 影响**

- 新 baseline V1 是 V1–V34 最终态，不是当前旧 PG V1，也不是包含 M-003 的当前声明态；其 checksum 需重新生成和钉扎。
- 新 `structure:V2` 的运行时 checksum 覆盖重编号后的 V2 SQL；因文件头版本、名称、注释可能变化，不能假定等于当前 V35 嵌入 SQL 的 checksum。
- 全新库将依次应用 V1、V2、data V1/V2；旧 V1–V34 账本仍会因 checksum/版本集合不一致被拒绝，不能原地加入新链。
- `deploy/release/v1-checksums.sha256` 当前只登记 V1 文件和 V1 快照目录；是否把 structure V2 纳入发布 manifest 属于发布治理扩展，需架构师/发布负责人决定。运行时账本本身会记录 V2 checksum。

**测试影响**

- `TestMigrationsDeclareContiguousStructureChainAndSingleDataBaseline`：总数期望应为 **4**，`want` 为 structure V1、structure V2、data V1、data V2。
- `TestEmbeddedMigrationSetPlansCleanly`：structure 期望为 **2**，data 仍为 2。
- `TestStructureSchemaFilesAreRegistered`：`schema_sql/` 应包含 structure V1/V2 且均注册。
- 回滚测试保留 1 个结构增量 down（V2），baseline V1 仍 forward-only。
- M-003 验收分两层：V1 后可观察到 7 个缺失支撑索引/1 个冗余索引，V2 后 `check-fk-coverage.py` 与 `check-redundant-index.py` 转绿；真实 PG 应补 EXPLAIN/锁/回滚证据。
- 活动快照检查器期望 `active/V1`、`active/V2` 连续，且 V2 快照等于当前声明。

**优点**

- 保留 M-003 作为独立变更的评审、执行、锁分析、回滚和验收边界。
- 折叠 baseline 与索引性能变更解耦，出问题时更容易定位。
- 若已有环境不能整体重置但未来采用 baseline-pin，这种“baseline + 首个增量”的模型更接近长期迁移治理。

**代价/风险**

- 需要把当前已前移到 V35 的声明临时拆成“V34 状态生成 V1，再生成 V2”，生成器/工具链操作更复杂。
- 新 baseline V1 与 V2 的边界必须严格锁定为 M-003 索引差量，避免把其他 WIP 混入。
- 开发库仍需重置；并没有保留旧库原地升级能力。

### 4.4 建议（待架构师裁决）

- **若 Plan A 已明确是开发期一次性 rebaseline、无生产/staging 升级负担**：建议方案 A，把 M-003 最终索引态并入新 `structure:V1`。理由：V35 尚未注册运行时链、未完成正式验收，且本质是索引最终态修正；保留它作为折叠后 V2 会增加一次没有历史环境收益的重编号。
- **若架构师要求 M-003 独立 DBA 评审、在线 DDL/锁与 EXPLAIN 证据、独立回滚边界，或很快需要面向已基线环境留增量**：建议方案 B，将其作为折叠后的 `structure:V2`。
- 两条路径都**不应**在当前 `4239d49` 上直接补一个 V35 slice 注册后宣告完成；先决定折叠策略，再决定 V35 是“并入 V1”还是“重编号为 V2”。

---

## 5. `1a8d1d94 -> 873c92b -> 4239d49` 文件级差异摘要

### 5.1 第一段：`1a8d1d94 -> 873c92b`

GitHub Compare 补丁：7 个文件，约 1,457 行补丁文本。`873c92b` 的原始提交对象记录 parent 为 `1a8d1d94`；提交信息同样是自动化快照 `feat: update workspace`。

| 状态 | 文件 | 分类 | 差异摘要 |
|---|---|---|---|
| M | `.github/workflows/ci.yml` | M-001 | PR required DB 门禁与完整 integration 分层的早期调整；约 +153/-1 |
| M | `.github/workflows/nightly-db.yml` | M-001 | 夜间 DB workflow 配套调整；约 +2/-2 |
| A | `internal/infra/postgres/otel_instrumented_integration_test.go` | M-001 | 从普通测试拆出的真实 PG/OTel integration 测试；约 +245 |
| M | `internal/infra/postgres/otel_instrumented_test.go` | M-001 | 删除/迁移依赖真实 DB 的用例，保留默认可跑单元测试；约 +1/-237 |
| A | `scripts/dev/scan_arbiter_targets.py` | M-002 | 从 shell 提取的 `ON CONFLICT` arbiter 扫描器；约 +392 |
| M | `scripts/dev/validate_schema_replay.sh` | M-002 | 接入独立扫描器，删除内联实现；约 +1/-166 |
| A | `scripts/test_scan_arbiter_targets.py` | M-002 | 扫描器 pytest 回归；约 +180 |

第一段分类计数：

- M-001：4 个文件。
- M-002：3 个文件。
- M-003/V35：0。
- M-004：0。
- 纯环境/无关业务变更：0；但提交本身由自动化快照机制产生。

### 5.2 第二段：`873c92b -> 4239d49`

本地 diff 统计：44 个文件，约 `+11,838 / -66`。

#### A. M-001 / CI / 测试 DSN 契约（5 个）

| 状态 | 文件 | 摘要 |
|---|---|---|
| M | `.env.example` | 新增幂等、keys、resources、RLS/app 角色、Redis 测试 DSN/地址；变量计数 244→254 |
| M | `.github/workflows/ci.yml` | PR required 收敛为 4 个真实 PG `TestDBTX_*`，移除 PR job 中的完整 `./... -tags=integration` |
| A | `.github/workflows/integration-canary.yml` | 新增夜间/手动完整 integration canary，真实 PG18/Redis8、隔离库、非 superuser 角色和 DSN 守卫 |
| M | `contracts/registries/env.yaml` | 登记 10 个测试专用 DSN/Redis 变量及说明 |
| M | `docs/generated/env-registry.md` | env 注册表生成物同步 |

#### B. DBH 集成测试稳定性 / fixture 修复（7 个；不是 M-001/M-002/M-004/V35 本体）

| 状态 | 文件 | 摘要 |
|---|---|---|
| M | `internal/app/organizations/policy_inheritance_pg_test.go` | 密码策略测试值 `minLength` 12→14，与当前种子/策略期望对齐 |
| M | `internal/app/tokens/refresh_concurrency_pg_test.go` | 用 noop Outbox 替代 `nil`，满足 UoW/服务依赖 |
| M | `internal/app/users/custom_attributes_pg_test.go` | 设置测试加密 key `ENCRYPTION_KEY_CURRENT` |
| M | `internal/bootstrap/e2e_trace_test.go` | 运行时 trace 测试改用非 superuser/非 BYPASSRLS app DSN，并钉住运行时 DSN 变量 |
| M | `internal/bootstrap/privacy_ac_integration_test.go` | DSAR 清理前置并保留 `t.Cleanup`，处理中断重跑残留 |
| M | `internal/infra/audit/syslog_test.go` | RFC3164 envelope 正则和边界用例；与数据库迁移无直接关系，属于独立测试稳定性修复 |
| M | `internal/platform/scopeauthorizer/audit_chain_integration_test.go` | 审计链写入前补确定性 organization/user FK fixtures |

这些文件可归入 DBH-IT-* 集成污染/fixture 稳定化工作；其中 `syslog_test.go` 明确属于测试断言健壮性修复，不应混入 M-003 或折叠提交。

#### C. M-004：Schema Evolution Audit 作用域修复（2 个）

| 状态 | 文件 | 摘要 |
|---|---|---|
| M | `scripts/check-schema-evolution-audit.py` | 新增 SQL tokenizer 与 CTE/子查询/表别名/投影别名作用域解析，避免把 CTE 输出别名 `delivery_id` 误判为基表物理列；约 +722 行级别改动 |
| M | `scripts/test_check_schema_evolution_audit.py` | 增加 CTE/别名/真实 notificationledger 回归测试；约 +161 行级别改动 |

#### D. M-003 / V35 / 生成物与半注册测试（30 个）

声明与快照（15 个）：

- M `contracts/schema/80_governance.yaml`
- A `contracts/schema/history/active/V35/00_infra.yaml`
- A `contracts/schema/history/active/V35/00_platform.yaml`
- A `contracts/schema/history/active/V35/10_tenant.yaml`
- A `contracts/schema/history/active/V35/20_identity.yaml`
- A `contracts/schema/history/active/V35/30_authz.yaml`
- A `contracts/schema/history/active/V35/40_session.yaml`
- A `contracts/schema/history/active/V35/50_protocol.yaml`
- A `contracts/schema/history/active/V35/60_audit.yaml`
- A `contracts/schema/history/active/V35/70_commerce.yaml`
- A `contracts/schema/history/active/V35/75_ai_gateway.yaml`
- A `contracts/schema/history/active/V35/80_governance.yaml`
- A `contracts/schema/history/active/V35/82_support.yaml`
- A `contracts/schema/history/active/V35/85_workload.yaml`
- A `contracts/schema/history/active/V35/90_metering.yaml`

SQL/embed（4 个）：

- A `db/postgresql/V35__notification_deliveries_notification_suppressions.sql`
- A `db/rollback/V35__notification_deliveries_notification_suppressions.down.sql`
- A `internal/bootstrap/schema_sql/V35__notification_deliveries_notification_suppressions.sql`
- A `internal/bootstrap/rollback_sql/V35__notification_deliveries_notification_suppressions.down.sql`

四方言 current/V1（7 个）：

- M `db/generated/postgresql/current.up.sql`
- M `db/generated/mysql/current.up.sql`
- M `db/generated/gaussdb/current.up.sql`
- M `db/generated/kingbasees/current.up.sql`
- M `db/mysql/V1__guliangiam_schema_init.sql`
- M `db/gaussdb/V1__guliangiam_schema_init.sql`
- M `db/kingbasees/V1__guliangiam_schema_init.sql`

文档与运行时测试（4 个）：

- M `docs/generated/database/governance.md`
- M `internal/bootstrap/migrate.go`（仅 embed，未注册 slice）
- M `internal/bootstrap/migrate_bootstrap_admin_test.go`（计数/文案期望前移）
- M `internal/platform/db/migration_set_test.go`（structure 计数期望前移）

#### E. 环境快照 / 无法按业务工作项归类的内容

- `4239d49` 的提交元数据和混合打包方式属于自动化环境快照；没有发现 `.git/` 内文件进入 Git diff。
- 44 个被跟踪文件均可归入上述工作流或生成物同步；没有发现新的业务功能路由、DTO、UI 或种子变更。
- 但提交把 **M-001、M-003/V35、M-004、DBH 测试修复和环境变量生成物**混在同一提交，导致复审、回滚和 cherry-pick 边界不清。

### 5.3 累计差异

`1a8d1d94...4239d49` GitHub Compare 视图约 50 个变更文件：

```text
7 + 44 - 1（.github/workflows/ci.yml 在两段都被修改）= 50 个唯一路径
```

---

## 6. 从干净 `origin/develop` 重建折叠分支的最小提交拆分建议（仅建议，不执行）

> 建议未来在**新 clone 或新 worktree** 中基于最新 `origin/develop`（当前为 `1a8d1d94`）重建；当前工作区和 `4239d49` 先作为证据/快照保留。未经明确授权，不对当前分支执行 reset/rebase/checkout/删除/强推。

### 6.1 提交顺序与边界

1. **`test(ci): split required DB TX gate from integration canary`**
   - M-001 最终态：
     - `.github/workflows/ci.yml`
     - `.github/workflows/nightly-db.yml`
     - `.github/workflows/integration-canary.yml`
     - `internal/infra/postgres/otel_instrumented_integration_test.go`
     - `internal/infra/postgres/otel_instrumented_test.go`
     - `contracts/registries/env.yaml`
     - `.env.example`
     - `docs/generated/env-registry.md`
   - 验收：PR required 4 个 `TestDBTX_*` 真实 PG 不 SKIP；canary 可手动触发；env 注册表零差异。

2. **`chore(scripts): extract ON CONFLICT arbiter scanner`**
   - M-002：
     - `scripts/dev/scan_arbiter_targets.py`
     - `scripts/dev/validate_schema_replay.sh`
     - `scripts/test_scan_arbiter_targets.py`
   - 验收：扫描器 pytest、任意 CWD、exit 3/4 语义和 replay 脚本接入。

3. **`fix(scripts): scope CTE aliases in schema evolution audit`**
   - M-004：
     - `scripts/check-schema-evolution-audit.py`
     - `scripts/test_check_schema_evolution_audit.py`
   - 验收：CTE/子查询/别名作用域回归和真实 notificationledger 误报复测。

4. **`test(db): stabilize isolated integration fixtures`**
   - 7 个 DBH 测试稳定性文件；如复审需要，可按 `bootstrap`、`app`、`audit`、`scopeauthorizer` 再拆。
   - 验收：全新隔离库 `-tags=integration -p=1` 逐包取证；不用折叠重置替代污染定性。

5. **Schema 折叠决策二选一**

   **路径 A：整体并入新 V1（推荐用于开发期 rebaseline）**

   一个 BREAKING schema 提交，例如：

   ```text
   chore(schema)!: rebaseline development chain to V1 with notification indexes
   ```

   范围：

   - 以当前声明最终态（含 M-003 索引）重渲染新 PG V1、embed 镜像和四方言 current/V1；
   - 活动历史快照收敛为新 `active/V1/`；
   - 旧 V1–V35 SQL/down/快照移入经裁决的归档位置或仅保留在归档分支/tag/Git 历史；
   - `migrate.go`、链测试、schema/history 门禁、回滚脚本预期、release manifest、ADR/README/CHANGELOG/Runbook/RTM/字典在同一变更中同步；
   - 提交信息明确：开发期旧 V1–V34 dev ledger 不兼容，必须备份后重置重建；无生产原地升级承诺。

   **路径 B：新 V1 baseline + 折叠后 structure V2**

   拆成两个 schema 提交：

   1. `chore(schema)!: rebaseline development chain to V1`
      - 目标快照严格停在 V34 结构状态，不含 M-003 的 7 增 1 删。
   2. `feat(schema): add notification FK support indexes as structure V2`
      - 由声明层/生成器产生新的连续 `structure:V2`、down、`active/V2/`、embed 注册、测试计数和字典；
      - 完成真实 PG replay、EXPLAIN、锁和回滚证据后再合入。

   路径 B 需要先从 `active/V34` 恢复/构造 V34 声明态作为 baseline 输入，不能手改生成物。

### 6.2 重建时不应直接搬运的内容

- 不要把当前 `4239d49` 中的 V35 半注册状态直接 cherry-pick 后只补 slice；应先决定方案 A/B。
- 不要把 release manifest 重算伪装成普通 checksum 修复；它与折叠基线和 OPEN-API-57 发布治理相关。
- 不要把 7 个 DBH 测试修复、M-004 扫描器或 CI canary 文件塞进 schema 折叠提交。
- 不要在未获明确授权时 reset 当前分支、强推远端、删除 `4239d49` 或清理共享目录。

---

## 7. 待架构师 / 父 Agent 确认

1. 折叠采用方案 A（M-003 并入新 `structure:V1`）还是方案 B（新 V1 + 折叠后 `structure:V2`）？
2. 当前半注册 V35 候选文件在重建分支中是作为归档证据、重编号输入，还是按正式 V35 完成注册？
3. 旧 V1–V35 SQL、rollback、history 快照的归档位置、保留期限、bundle/tag 和 sha256 清单由谁维护？
4. `deploy/release/v1-checksums.sha256` 是在折叠提交中正式重算，还是先由独立发布修复处理当前 P0 已存在的漂移？
5. 是否存在已应用 V1–V34 的共享开发/staging/生产库；若有，是否走 baseline-pin 而不是开发库重置？
6. 干净重建分支是否在新 clone/worktree 中执行；当前 `db/migration-quality-hardening` 与远端 `4239d49` 是否保留为快照证据？

---

## 8. 本轮只读核查使用的主要证据

```bash
git branch --show-current
git rev-parse HEAD
git log --oneline -5
git status --porcelain
git rev-parse --is-shallow-repository
git ls-remote origin refs/heads/develop refs/heads/main \
  refs/heads/db/migration-quality-hardening refs/pull/11/head
git cat-file -p 873c92b4db9f4232f6d9b32e35c6dfeb2086fa62
git diff --name-status 873c92b4db9f4232f6d9b32e35c6dfeb2086fa62 \
  4239d49fe4e4d37d745558e7aa6af995ee7cc0d9
diff -ru contracts/schema/history/active/V34 \
  contracts/schema/history/active/V35
go test ./internal/bootstrap \
  -run '^TestMigrationsDeclareContiguousStructureChainAndSingleDataBaseline$' -count=1
go test ./internal/bootstrap \
  -run '^TestStructureSchemaFilesAreRegistered$' -count=1
go test ./internal/platform/db \
  -run '^TestEmbeddedMigrationSetPlansCleanly$' -count=1
bash scripts/check-migrations.sh
python3 scripts/release/check_release_readiness.py
```

本轮写操作仅限用户明确要求的本摘要文件及其共享目录副本；未修改迁移、声明、测试或 Git 历史。

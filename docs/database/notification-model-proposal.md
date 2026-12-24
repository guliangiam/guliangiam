---
doc_id: GL-IAM-DBD-008
title: 通知与多渠道触达数据模型（数据库评审提案稿）
version: 1.3.2
status: in_review
owner: DBA/架构
approver: null
baseline: 9b93ddaf5f7e8c73e0f4da7feeb6aa1353132aca
upstream:
- GL-IAM-DBD-001
- GL-IAM-DBD-003
- GL-IAM-DBD-004
- GL-IAM-DBD-005
- GL-IAM-DES-017
downstream: []
related:
- docs/database/logical-model.md
- docs/database/physical-model.md
- docs/database/persistence-portability.md
- docs/design/infrastructure/notification.md
- docs/adr/ADR-045-notification-channel-orchestration.md
- contracts/schema/00_infra.yaml
- contracts/schema/80_governance.yaml
- contracts/registries/lifecycle.yaml
- contracts/registries/notification-events.yaml
- scripts/gen_schema.py
- scripts/schema_common.py
- scripts/check-rls.sh
- scripts/check-db-conventions.sh
- scripts/check-lifecycle-coverage.py
- scripts/check-encrypted-columns.py
- internal/platform/crypto/reencrypt_job.go
- internal/platform/db/rls.go
- internal/infra/postgres/notifications/sql.go
- internal/infra/mysql/notifications/sql.go
classification: internal
---

# 通知与多渠道触达数据模型（数据库评审提案稿）

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.3.2 | 2026-12-24 | 文档工程师（依据 J-07/JD-04/J-09） | 澄清 1.1.0 行“数据库评审通过（DBA）”的适用范围：仅指 DBA 数据库专项技术评审对 Q1–Q12 结构裁定与 PG18 临时库实测的认可，**不是本文档的受控批准**；本文 status 维持 `in_review`、`approver: null`，未取得产品/安全/架构最终签署。补 2026-12-24 实现现状指针（通知结构已由生成链落为 V34：10 张通知新表与绑定扩展；V35 仅补投递/抑制等二级索引并删冗余索引；两版均在 `migrate.go` 注册，可靠投递内核机制已落地；验证缺口与空装配见 ADR-045 1.1.0 勘误表与 DES-017 §23）；不改 Q1–Q12 技术裁定 | 待评审（无新增签署；07c 仅授权整改） |
| 1.0.0 | 2026-12-20 | 架构负责人 | 首次提出模板、渠道策略、投递台账、尝试明细、抑制与绑定验证的结构提案 | 待评审 |
| 1.1.0 | 2026-12-20 | DBA/架构 | 完成数据库专业评审：逐项裁定 Q1–Q12，修正原提案中在生成链/方言/RLS 上不可执行的表达，补充 `notification_events`、`notification_provider_secrets`、`notification_event_preferences` 三表与生命周期、加密、清理口径；追加 PostgreSQL 18 临时库实测证据 | DBA 数据库专项评审通过（仅 Q1–Q12 数据库结构裁定与临时库实测；非受控文档批准；产品/安全待拍板项见 §11；2026-12-24 措辞澄清，原“数据库评审通过（DBA）”易被误读为文档 approved） |
| 1.2.0 | 2026-12-20 | DBA | 结构落地：补生成器多策略 RLS 能力（P1），把全部通知表写入 `contracts/schema/80_governance.yaml` 并生成 V34 迁移与配对回滚；登记加密列、生命周期、引用完整性裁决；在临时 PostgreSQL 18 库重放全链并验证约束/RLS/外键/索引计划；记录新发现的落库口径与未验证边界（§13） | DBA 自验通过；MySQL 实机与历史回填仍为未验证项 |
| 1.3.0 | 2026-12-21 | DBA | 合并 develop 后重编号：DBD-006→DBD-008，通知结构迁移 V33→V34；保留 develop 的 V33 外键索引迁移与历史快照，V34 仅新增通知表 | 待评审 |
| 1.3.1 | 2026-12-22 | 文档工程师 | 按 W-04 编号裁决清理状态措辞：`approver: null` 与 `in_review` 未提供正式批准证据，标题和摘要中的“定稿”改为“评审提案稿”；不改变 Q1–Q12 技术裁定与已生成 V34 结构事实 | 待评审 |

## 1. 评审结论摘要

本版是**数据库专业评审后的提案稿**，其中 Q1–Q12 是可执行的技术裁定，但文档整体仍为 `in_review`、`approver: null`，不得表述为已经完成产品/安全/DBA 最终批准。它可作为实现输入；仍不是结构事实源。结构事实源是 `contracts/schema/*.yaml`，DDL/迁移/回滚/字典/OpenAPI 均由生成链产出。

`[契约事实]` 1.2.0 起本设计已完成 schema 层落地：全部表写入 `contracts/schema/80_governance.yaml`，结构基线快照冻结为 `contracts/schema/history/active/V34`，生成迁移 `db/postgresql/V34__notification_channel_bindings_notification_channel.sql`（含配对回滚 `db/rollback/V34__notification_channel_bindings_notification_channel.down.sql`）并登记进 `internal/bootstrap/migrate.go`；加密列、生命周期、引用完整性同步登记。**本轮不含业务 handler / worker / 仓储实现**，落地细节与实测证据见 §13。

| 编号 | 判定项 | 定稿结论 | 一句话理由 |
|---|---|---|---|
| Q1 | 平台默认模板的 RLS 表达 | **同表 `organization_id IS NULL` + 一条 permissive 读策略 + 三条 restrictive 写策略**（生成器需增补多策略能力） | 独立平台表会让 `notification_deliveries.template_version_id` 失去可建立的外键；单策略无法同时表达“全员可读、仅系统可写” |
| Q2 | 扩展 `notifications` 还是新建 `notification_deliveries` | **新建 `notification_deliveries`；`notifications` 冻结写入并降级为遗留表** | `provider_id NOT NULL` + `ON DELETE CASCADE` 与目标语义冲突，且 `recipient` 明文列的加密回填必须在应用侧一次性重写；旧表的 `status` 无约束值域会污染新 CHECK |
| Q3 | 唯一键含 NULL 的替代 | **哨兵列 `scope_organization_id` + 普通复合唯一键**；不用表达式唯一键、不用 `NULLS NOT DISTINCT`、不用生成列 | 表达式唯一键只在 PG 成立（生成器 `pg_columns` 无 MySQL 等价），`NULLS NOT DISTINCT` 无 MySQL 等价；哨兵列在双方言都是普通 DDL |
| Q4 | 模板不可变性是否用触发器 | **不采用触发器**；用状态机 CHECK + 部分唯一索引 + checksum 校验作业 | `triggers:` 仅 PG 渲染，MySQL 无对应能力，会造成“PG 强约束、MySQL 静默不约束”的方言分裂 |
| Q5 | 策略是否支持 `event_type='*'` 分类级默认 | **支持**，用显式字符串常量 `*`（全域）与 `类别.*`（分类级），唯一键 `(organization_id, event_type)` 天然去重 | 哨兵是**非空字符串**参与唯一键，不存在 NULL 语义问题；解析优先级在应用层固定 |
| Q6 | `is_required` 是否保留 | **删除该列**；必达语义只保留在事件级（注册表 `mandatory` + 租户 `mandatory_escalate`） | “渠道必填即整体失败”与“站内信是兜底终点”互斥，同一语义存在两处事实源必然漂移 |
| Q7 | 保留天数与清理批大小 | **台账 `sent`/`suppressed` 90 天、尝试明细 30 天、死信 ≥365 天**；批 5000 行/批、≤20 批/轮、批间 200ms | `lifecycle.yaml` 现无该分组，需随实现新增四组并保持数值单一来源；死信不进周期清扫，只走显式处置 |
| Q8 | MySQL 部分唯一索引的等价实现 | **使用生成器既有 `unique_partial` 机制**：PG 落 `CREATE UNIQUE INDEX ... WHERE`，MySQL 落 `STORED` 生成列 + 复合唯一键 | 生成器 `render_table_mysql` 已实现该模拟；约束是谓词必须方言中立且只引用本表列 |
| Q9 | `recipient_enc` 是否复用现有 crypto 信封 | **复用 v2 信封**（`TEXT` 列，AAD = `v2|表|列|主键`），登记 `DefaultEncryptedColumns`；**不新增 KEK purpose** | 列宽足够（≤320 字符收件人 → 约 1.4 倍密文）；独立 KEK purpose 需新增密钥供给流程，本期无收益 |
| Q10 | 高增长台账是否按月分区 | **一期不分区**；改为 90 天清理 + 部分索引 + 归档表 | 分区表主键必须含分区键，`id` 单列主键与 `attempts.delivery_id` 外键同时失效；生成器只输出 `PARTITION BY` 不创建分区，声明即插入失败 |
| Q11 | Provider `config` secret 回填顺序 | **先写新载体 → 独立事务校验可解 → 再清明文**，且载体改为**独立密钥子表**而非 JSONB | 单列 JSONB 多密文不满足 `DefaultEncryptedColumns` 的“整列一个信封”轮换假设；多步顺序保证任一步失败仍可读旧形态 |
| Q12 | `provider_id` 改 `SET NULL`/`RESTRICT` 与历史孤儿 | **新表用 `SET NULL`（可移植）；遗留表不改外键**（生成器不支持改外键动作），改为冻结写入 + 窗口内禁止硬删 Provider；孤儿在强制外键下不可能存在，需核对的是“历史是否已被级联删除” | 已约束外键的库不可能有孤儿；真正风险是 `CASCADE` 造成的**已发生历史丢失**，以及跨租户 Provider 引用 |

**前置能力（实施阻塞项）**

| 编号 | 前置能力 | 阻塞对象 | 现状（1.2.0） |
|---|---|---|---|
| P1 | `gen_schema.py` 支持每表多条 RLS 策略（permissive + restrictive，含 `FOR INSERT/UPDATE/DELETE` 与独立 `WITH CHECK`） | 模板、模板版本、抑制三表 | **已实现**：声明键 `rls_policies:`；旧 `rls_predicate` 路径保持逐字节兼容；parity 门禁同步支持多策略 |
| P2 | `gen_schema.py` 支持已有表外键动作变更（DROP + ADD 约束） | 遗留表 `notifications.provider_id` 改 `RESTRICT` | **不实现，按 Q12 绕开**：新表所需 `SET_NULL`/`RESTRICT` 生成能力已具备并实测；遗留表保持冻结写入 |
| P3 | MySQL 8 实机验证 | `unique_partial` 生成列模拟、`CHECK` 表达式翻译、`SKIP LOCKED` 领取 | **仍未验证**：本环境无 MySQL 服务端，仅有生成器代码静态证据与产物文本核对 |
| P4 | 新加密列与门禁的登记顺序 | `notification_deliveries.recipient_enc`、`notification_provider_secrets.value_enc` | **已实现**：声明层 → 生成 → `DefaultEncryptedColumns` 登记的顺序由 `check-encrypted-columns.py` 强制，两列均已登记 |

## 2. 评审方法与证据

### 2.1 环境

`[实测证据]` 评审在一次性临时 PostgreSQL 18.6 集群上执行（`initdb` + 独立 `PGDATA`/socket，端口 55432，`fsync=off`），**未连接、未写入任何业务库或开发库**。1.1.0 评审阶段不生成正式迁移；迁移与回滚在 1.2.0 的一次性临时库（同版本、同隔离方式）验证，见 §13。验证脚本与 SQL 只存在于临时目录，不进入仓库。

`[未验证]` 本环境无 MySQL/MariaDB 服务端，也无 GaussDB/openGauss/KingbaseES 实机；这三种方言的结论仅来自生成器代码路径（`scripts/gen_schema.py` 的 `render_table_mysql`、`FK_ACTIONS`、`_mysql_predicate_is_column_not_null_only`）与既有 ADR-023 边界，属于静态证据。

### 2.2 验证项与结果

| 编号 | 验证内容 | 结果 |
|---|---|---|
| V1 | 复合唯一键含 NULL 是否阻止重复 | 两条 `organization_id IS NULL` 的同键行**均插入成功**，确认 NULL 不参与唯一性 |
| V2 | 哨兵列 + 复合唯一键是否阻止重复平台行 | 第二条插入报 `23505`，命中 `uq_notification_templates_scope_event_channel_locale` |
| V3 | 哨兵一致性 CHECK | `scope` 与 `organization_id` 不一致的行被 `23502` 类 CHECK 拒绝 |
| V4 | “同键最多一个 published”部分唯一索引 | 第二个 `published` 报 `23505`；多个 `draft` 并存成功 |
| V5 | 平台行对租户可读 | `member` + 租户上下文可见行数 = 平台行 + 自有行 |
| V6 | 租户插入平台行 | 被 restrictive 策略拒绝（`new row violates row-level security policy`） |
| V7 | 租户更新/删除平台行 | 影响行数 **0**（不报错）；三条 restrictive 策略下平台行数量保持不变 |
| V8 | 无租户上下文时的 fail-closed | 只见平台行，租户行不可见 |
| V9 | 分区表主键约束 | `PRIMARY KEY (id)` 报错：`unique constraint on partitioned table must include all partitioning columns` |
| V10 | 外键引用分区表 | 引用 `(id)` 报错 `there is no unique constraint matching given keys`；改成 `(id, created_at)` 才成立 |
| V11 | 分区表缺分区时插入 | 报 `no partition of relation ... found for row`（无默认分区） |
| V12 | 分区表上的 RLS | 策略生效：本租户 1 行、他租户 0 行 |
| V13 | 复合外键 + `ON DELETE SET NULL` | 建表通过，删除被引用行时报 `23502`（`organization_id` 被置 NULL） |
| V14 | 复合外键 + `ON DELETE SET NULL (provider_id)` | PG 18 接受并在删除后保留 `organization_id`、清空 `provider_id` |
| V15 | 跨租户 Provider 引用 | 复合外键成功拒绝“orgB 投递引用 orgA provider” |
| V16 | 领取路径索引（5 万行） | 部分索引 `(status, available_at) WHERE status IN (...)` 体积 96 kB（表 7.2 MB、主键索引 2.2 MB），计划走 Bitmap Index Scan；`OR` 形态与两段式形态均可命中 |
| V17 | 死信查询索引 | `(dead_at) WHERE status='dead'` 走 Index Scan |
| V18 | 90 天分批清理 | 以 `created_at` 为游标的 `DELETE ... WHERE id IN (SELECT ... ORDER BY created_at LIMIT 5000)` 走 Index Scan |
| V19 | 状态联动 CHECK | `attempts > max_attempts`、`status='sent'` 缺 `sent_at`、`status='dead'` 缺 `dead_at` 均被拒绝；`status='processing'` 缺租约亦被拒绝（见 Q2 结论：该条不纳入定稿） |
| V20 | 租约领取与 fencing | `WITH picked ... FOR UPDATE SKIP LOCKED` 正常领取 5 行；错误 `locked_by` 的确认语句影响 0 行 |

V19 的“processing 必须带租约”CHECK 实测**会让批量修数、分步写入和回填脚本直接失败**（先置 `processing` 再补租约的两步写入被拒）。据此定稿改为只约束“租约成对”，不约束“状态蕴含租约”，见 §4.5。

### 2.3 生成器与门禁能力边界（评审的决定性约束）

`[代码事实]` 以下边界直接淘汰了原提案中的若干写法，是本版修改的主要来源：

| 边界 | 证据 | 对本设计的影响 |
|---|---|---|
| 每表只生成一条 RLS 策略，`USING` 与 `WITH CHECK` 共用同一表达式 | `scripts/gen_schema.py` 的 `render_table` RLS 段 | Q1 必须补多策略能力（P1），否则“平台行可读”与“平台行不可写”无法同时成立 |
| 唯一键只接受列名，表达式须走 `pg_columns` / `mysql_columns`，而 MySQL 侧只支持生成列模拟**谓词** | `render_table` 的 `unique_partial` 与 `render_table_mysql` | Q3 不用表达式唯一键 |
| 约束只能纯追加或替换同名 `check`/`unique_partial`；删除约束、改同名 `unique` 定义均被拒 | `unsupported_migration_changes` / `constraint_edits_supported` | 不能就地改 `notification_preferences` 的唯一键 → 改为新增 `notification_event_preferences` 表 |
| 已有表的外键只支持追加，不支持改动作 | `additive_table_items(..., "fk_constraints")` 为 `None` 即判不支持 | Q12 不能把遗留表 `CASCADE` 改成 `RESTRICT`（P2 或绕开） |
| 索引支持纯删除，列支持增删改 | `dropped_indexes`、`changed_columns` | 绑定表加列、加部分唯一可行 |
| `partition_by` 只渲染 `PARTITION BY RANGE (col)`，不创建任何分区、不生成维护任务 | `render_table` 的 `partition_by` 分支 | Q10 一期不分区 |
| `triggers:`/`functions:` 在 `00_infra.yaml` 中可声明（已有 `trg_user_profiles_sync_organization` 先例），但 MySQL 侧只有 `user_profiles` 专用触发路径 | `render_trigger`、`render_table_mysql` 的 `mysql_organization_trigger` | Q4 不采用触发器 |
| 含 `updated_at` 的表必须有 `revision BIGINT NOT NULL DEFAULT 1`；`revision: false` 且无 `soft_delete` 只补 `created_at` | `scripts/schema_common.py` 的 `_apply_implicit_columns`、`check-db-conventions.sh` 规则 4 | 追加型表（事件、尝试）必须声明 `revision: false` |

## 3. 现状结构与必须修正的点

`[契约事实]` 现状六表以 `contracts/schema/80_governance.yaml` 为准：`notification_providers`、`notifications`、`user_notifications`、`user_notification_replies`、`notification_preferences`、`notification_channel_bindings`。

| 表 | 现状要点 | 评审结论 |
|---|---|---|
| `notifications` | `provider_id NOT NULL` + `ON DELETE CASCADE`；`status VARCHAR(64)` 无 CHECK；无租约、无 `available_at`、无幂等键；`recipient` 明文 | **不再演进**，冻结写入；`ON DELETE CASCADE` 的修复放在新表（Q12） |
| `notification_providers` | `access_token` 已信封加密；`config` JSONB 承载 SMTP 口令与第三方密钥 | `config` 保留非敏感参数；密钥移入 `notification_provider_secrets`（Q11） |
| `notification_channel_bindings` | `verified` 由应用无条件写 `true`；`external_id` 无类型区分 | 加 `bind_status` 等 7 列，新增“已验证外部身份租户内唯一”部分唯一约束 |
| `notification_preferences` | 粒度 `(user, category, channel)`，唯一键为普通 UNIQUE 约束 | **不改动**；事件级覆盖另建 `notification_event_preferences`（生成器不支持改唯一键） |
| `user_notifications` | 已有软删除、分类、来源幂等 | 不改动，仅新增生命周期引用 |
| `user_notification_replies` | 跟随收件箱 | 不改动 |

## 4. 定稿数据模型

以下为**声明草案**（写进 `contracts/schema/80_governance.yaml` 的形态），不是已存在的结构。所有表名、约束名已按 `uq_`/`idx_`/`ck_`/`fk_` 前缀与 63 字符上限命名；方言记号统一用 `SET_NULL`/`RESTRICT`/`CASCADE`。

通用约定（本域强制）：

1. **租户列**：租户自有表用 `organization_id UUID NOT NULL`；存在平台默认行的表额外加 `scope_organization_id UUID NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'` 作为唯一键载体，并用 CHECK 绑定 `scope_organization_id = COALESCE(organization_id, '<nil>')`。
2. **字符串哨兵**用空串或显式常量（`''`、`'*'`），**UUID 哨兵**用全零 UUID；二者都必须是 `NOT NULL`，不得用 NULL 参与唯一键。
3. **派生列不落库**：不引入“当前发布版本指针”一类可推导的列（见 §4.3）。
4. **追加型表**（`notification_events`、`notification_delivery_attempts`）声明 `revision: false`，只隐含 `created_at`。

### 4.1 `notification_events`（新增：通知事实/请求级幂等）

用途：一次 `Publish` 产生的通知事实。它是请求级幂等的唯一载体，也是“一个事件扇出多渠道”的分组键。

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键；即 DES-017 `Publish` 返回的 `request_id` |
| `organization_id` | UUID | 否 | — | 租户 |
| `idempotency_key` | VARCHAR(128) | 否 | — | 请求级幂等键，由业务动作派生 |
| `event_type` | VARCHAR(128) | 否 | — | 事件键，须在 `notification-events.yaml` 登记 |
| `source` | VARCHAR(64) | 否 | `''` | 发布方（域.用例） |
| `occurred_at` | TIMESTAMPTZ | 否 | `now()` | 业务发生时间（与入库时间区分） |
| `variables_digest` | VARCHAR(64) | 是 | NULL | 变量规范化后的 SHA-256，用于审计比对而不存原值 |
| `created_at` | TIMESTAMPTZ | 否 | `now()` | 隐含列 |

约束与索引：`uq_notification_events_org_idem (organization_id, idempotency_key)`；`ck_notification_events_event_type CHECK (event_type <> '')`；`idx_notification_events_org_created (organization_id, created_at DESC)`；`idx_notification_events_type_created (event_type, created_at DESC)`。`revision: false`、无 `updated_at`、`rls: true`。

> **为什么新增这张表**：原提案把 `event_id` 当作裸 UUID，请求级幂等没有落点，只有投递级哈希。没有事实行，`Publish` 重复提交的判重只能靠应用内存或 `user_notifications` 副作用，外部渠道扇出场景无法覆盖。事实行同时让“同一事件的所有渠道投递”可一次性审计与清理。

### 4.2 `notification_templates`（新增：模板身份）

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `organization_id` | UUID | 是 | NULL | NULL = 平台默认模板 |
| `scope_organization_id` | UUID | 否 | `'00000000-0000-0000-0000-000000000000'` | 唯一键载体，仅此用途 |
| `event_type` | VARCHAR(128) | 否 | — | 事件键 |
| `channel` | VARCHAR(32) | 否 | — | 闭集，见 CHECK |
| `locale` | VARCHAR(16) | 否 | `'zh-CN'` | 14 个受支持 locale |
| `created_at` / `updated_at` / `revision` | — | — | — | `revision: true` |

约束与索引：

- `uq_notification_templates_scope_key (scope_organization_id, event_type, channel, locale)` —— 平台键与租户键共用同一套唯一性；实测见 V2。
- `ck_notification_templates_scope CHECK (scope_organization_id = COALESCE(organization_id, '00000000-0000-0000-0000-000000000000'))`。
- `ck_notification_templates_channel CHECK (channel IN ('inapp','email','sms','wechat_official','wecom_app','dingtalk','lark','qq'))` —— 与 `notification-events.yaml` 的 `channels` 闭集对齐；新增渠道 = 一次结构迁移 + 注册表同步。
- `ck_notification_templates_locale CHECK (locale IN ('zh-CN','zh-TW','en','ru','ja','ko','de','fr','es','pt','vi','pl','tr','uk'))` —— 与 `internal/platform/i18n` 的 `SupportedLanguages` 对齐。
- `uq_notification_templates_id_scope (id, scope_organization_id)` —— 供子表复合外键使用（列已在主键内，此处是被引用唯一约束所必需）。
- 外键：`organization_id → organizations ON DELETE CASCADE`。
- **不设** `published_version_id`：当前发布版本由 `notification_template_versions.status='published'` 唯一确定（§4.3 部分唯一索引保证至多一条），指针列会与状态行形成两个事实源。

RLS（需 P1）：一条 permissive + 三条 restrictive，见 §8-Q1。

写入约定（实测口径，§13 R2）：租户行必须**显式**写 `scope_organization_id = organization_id`；省略该列会落默认全零 UUID 并被 `ck_notification_templates_scope` 拒绝（fail-closed）。默认值只服务平台默认行。

### 4.3 `notification_template_versions`（新增：不可变版本内容）

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `template_id` | UUID | 否 | — | 外键（复合，见下） |
| `organization_id` | UUID | 是 | NULL | 与模板一致；平台版本为 NULL |
| `scope_organization_id` | UUID | 否 | nil | 与模板一致，唯一键/RLS/复合外键载体 |
| `version` | INTEGER | 否 | — | 同模板内递增 |
| `status` | VARCHAR(16) | 否 | `'draft'` | `draft/in_review/published/retired` |
| `subject_template` | TEXT | 是 | NULL | 邮件/站内信/卡片标题 |
| `body_template` | TEXT | 否 | — | 正文模板 |
| `format` | VARCHAR(16) | 否 | `'text'` | `text/markdown/html` |
| `variables_schema` | JSONB | 否 | `'[]'::jsonb` | 变量名/类型/必填/示例的发布快照 |
| `sms_provider_template_code` | VARCHAR(128) | 是 | NULL | 供应商侧模板码 |
| `link_pattern` | VARCHAR(512) | 是 | NULL | 受信基址下的相对路径模板 |
| `checksum` | VARCHAR(64) | 否 | — | 内容指纹（渲染输入 + 变量 schema 的 SHA-256） |
| `reviewed_by` | VARCHAR(255) | 是 | NULL | 审校角色标识（不写个人姓名） |
| `published_at` | TIMESTAMPTZ | 是 | NULL | 发布时刻 |
| `retired_at` | TIMESTAMPTZ | 是 | NULL | 下线时刻 |
| `created_at` / `updated_at` / `revision` | — | — | — | `revision: true` |

约束与索引：

- `uq_notification_template_versions_template_version (template_id, version)`。
- `uq_notification_template_versions_one_published (template_id) WHERE status = 'published'`（`unique_partial`；MySQL 由生成器落 `gen_` 前缀 STORED 列 + 复合唯一，谓词内只引用本表列，方言中立）。
- `ck_notification_template_versions_status CHECK (status IN ('draft','in_review','published','retired'))`。
- `ck_notification_template_versions_published_at CHECK (status <> 'published' OR published_at IS NOT NULL)`。
- `ck_notification_template_versions_checksum CHECK (checksum <> '')`。
- `ck_notification_template_versions_scope CHECK (scope_organization_id = COALESCE(organization_id, '<nil>'))`。
- 复合外键 `fk_notification_template_versions_template_scope (template_id, scope_organization_id) → notification_templates(id, scope_organization_id) ON DELETE CASCADE`：结构上保证版本的租户归属与模板一致，消除“版本挂到别家模板”的可能。
- 索引：`idx_notification_template_versions_lookup (scope_organization_id, status)` 供解析（模板 + 已发布）。

不可变性口径：`published`/`retired` 行的内容列**不再变更**，由应用状态机保证；数据库层只强制“至多一个 published”（部分唯一）、状态值域与时间戳联动。**不引入触发器**（Q4）。

### 4.4 `notification_channel_policies` 与 `..._policy_items`（新增：租户渠道覆盖）

平台默认渠道计划**不进库**，权威来源仍是 `contracts/registries/notification-events.yaml` 的有序 `default_channels`；库中只存租户覆盖，因此两张表都不需要平台行，也就没有哨兵与多策略 RLS 问题。

`notification_channel_policies`：

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `organization_id` | UUID | 否 | — | 租户 |
| `event_type` | VARCHAR(128) | 否 | — | 精确事件键、`类别.*` 或 `*` |
| `is_enabled` | BOOLEAN | 否 | true | 关闭回到平台默认，不删行 |
| `mandatory_escalate` | BOOLEAN | 否 | false | **只能升级为必达**；降级不可表达（见 §8-Q6） |
| `fallback_eligible` | BOOLEAN | 是 | NULL | NULL = 沿用平台；true/false 均可表达（成本控制需要关闭降级） |
| `created_at` / `updated_at` / `revision` | — | — | — | — |

约束与索引：`uq_notification_channel_policies_org_event (organization_id, event_type)`；`ck_notification_channel_policies_event_type CHECK (event_type = '*' OR event_type LIKE '%.*' OR (event_type <> '' AND event_type NOT LIKE '%*%'))`；`idx_notification_channel_policies_org (organization_id, is_enabled)`。

`notification_channel_policy_items`：

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `policy_id` | UUID | 否 | — | 复合外键到策略 |
| `organization_id` | UUID | 否 | — | 冗余用于 RLS 与 MySQL 过滤 |
| `channel` | VARCHAR(32) | 否 | — | 闭集 CHECK |
| `position` | INTEGER | 否 | — | 顺序，升序 |
| `priority` | INTEGER | 否 | 100 | Provider 选择优先级 |
| `weight` | INTEGER | 否 | 100 | 同优先级加权，0 = 不参与 |
| `provider_group` | VARCHAR(64) | 是 | NULL | 限定 Provider 子集 |

约束：`uq_notification_channel_policy_items_policy_channel (policy_id, channel)`；`uq_notification_channel_policy_items_policy_position (policy_id, position)`；`ck_notification_channel_policy_items_weight CHECK (weight >= 0 AND weight <= 1000)`；`ck_notification_channel_policy_items_position CHECK (position >= 0)`；`ck_notification_channel_policy_items_channel` 同渠道闭集；复合外键 `(policy_id, organization_id) → notification_channel_policies(id, organization_id) ON DELETE CASCADE`（策略表需 `uq_notification_channel_policies_id_org (id, organization_id)`）。

`is_required` **删除**：定稿不含该列（§8-Q6）。

### 4.5 `notification_deliveries`（新增：投递台账）

一次“事件 × 收件人 × 渠道”的投递事实与执行状态。**新建表，不扩展 `notifications`**（§8-Q2）。

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `organization_id` | UUID | 否 | — | 租户 |
| `event_id` | UUID | 否 | — | → `notification_events` |
| `event_type` | VARCHAR(128) | 否 | — | 事件键快照 |
| `user_id` | UUID | 是 | NULL | 收件人为平台用户时填写 |
| `user_notification_id` | UUID | 是 | NULL | 收件箱行（inapp 必填） |
| `channel` | VARCHAR(32) | 否 | — | 闭集 CHECK |
| `provider_id` | UUID | 是 | NULL | 可空：入队时未定或 Provider 已删 |
| `provider_kind` | VARCHAR(64) | 是 | NULL | 实际适配器类型快照 |
| `binding_id` | UUID | 是 | NULL | IM 渠道实际使用的绑定 |
| `template_version_id` | UUID | 是 | NULL | 渲染所用版本 |
| `template_locale` | VARCHAR(16) | 是 | NULL | 实际解析到的 locale |
| `render_source` | VARCHAR(16) | 否 | `'template'` | `template/legacy` |
| `subject` | TEXT | 是 | NULL | 渲染快照 |
| `content` | TEXT | 否 | — | 渲染快照 |
| `variables` | JSONB | 是 | NULL | 变量快照（脱敏后） |
| `recipient_enc` | TEXT | 否 | — | 收件人地址，v2 信封加密 |
| `recipient_masked` | VARCHAR(128) | 否 | — | 掩码投影，列表直接返回 |
| `idempotency_key` | VARCHAR(128) | 否 | — | 投递级幂等键 `hash(event_id,user_id|recipient_hash,channel)` |
| `fallback_of` | UUID | 是 | NULL | 跨渠道降级的原投递行（自引用） |
| `status` | VARCHAR(16) | 否 | `'pending'` | `pending/processing/sent/retry_wait/unknown/failed/dead/suppressed` |
| `attempts` | INTEGER | 否 | 0 | 已完成的尝试次数 |
| `max_attempts` | INTEGER | 否 | 6 | 该行预算快照 |
| `available_at` | TIMESTAMPTZ | 否 | `now()` | 退避调度时间 |
| `locked_by` | VARCHAR(128) | 是 | NULL | worker 标识 |
| `locked_at` | TIMESTAMPTZ | 是 | NULL | 领取时间 |
| `lease_expires_at` | TIMESTAMPTZ | 是 | NULL | 租约到期 |
| `provider_message_id` | VARCHAR(255) | 是 | NULL | 外部消息 ID |
| `last_error_code` | VARCHAR(64) | 是 | NULL | 错误分类（低基数） |
| `last_error` | TEXT | 是 | NULL | 脱敏后原因 |
| `dead_at` | TIMESTAMPTZ | 是 | NULL | 进入死信时间 |
| `sent_at` | TIMESTAMPTZ | 是 | NULL | 外部接受时间 |
| `created_at` / `updated_at` / `revision` | — | — | — | `revision: true` |

约束：

- `uq_notification_deliveries_org_idem (organization_id, idempotency_key)` —— 投递级幂等（V19 同批实测：同组织同键重复插入报 `23505`）。
- `ck_notification_deliveries_status CHECK (status IN ('pending','processing','sent','retry_wait','unknown','failed','dead','suppressed'))`。
- `ck_notification_deliveries_render_source CHECK (render_source IN ('template','legacy'))`。
- `ck_notification_deliveries_attempts CHECK (attempts >= 0 AND attempts <= max_attempts)`、`ck_notification_deliveries_max_attempts CHECK (max_attempts BETWEEN 1 AND 20)`。
- `ck_notification_deliveries_sent_at CHECK (status <> 'sent' OR sent_at IS NOT NULL)`、`ck_notification_deliveries_dead_at CHECK (status <> 'dead' OR dead_at IS NOT NULL)`。
- `ck_notification_deliveries_lease_pair CHECK ((locked_by IS NULL) = (lease_expires_at IS NULL))` —— 只强制成对出现，**不**强制 `processing` 蕴含租约（V19 实测该强约束会阻断分步/修数写入）。
- `ck_notification_deliveries_channel` 同渠道闭集。
- 外键：`organization_id → organizations ON DELETE CASCADE`；`event_id → notification_events ON DELETE RESTRICT`（保护死信不被级联删除，清理按叶子到根顺序）；`user_id → users ON DELETE SET_NULL`；`user_notification_id → user_notifications ON DELETE SET_NULL`；`provider_id → notification_providers ON DELETE SET_NULL`；`binding_id → notification_channel_bindings ON DELETE SET_NULL`；`template_version_id → notification_template_versions ON DELETE SET_NULL`；`fallback_of → self ON DELETE SET_NULL`。

索引（全部实测过计划形态）：

| 索引 | 定义 | 用途 |
|---|---|---|
| `idx_notification_deliveries_claim` | `(status, available_at) WHERE status IN ('pending','retry_wait','processing')` | 领取；部分索引保持极小（5 万行时 96 kB） |
| `idx_notification_deliveries_lease` | `(lease_expires_at) WHERE status = 'processing'` | 租约回收 |
| `idx_notification_deliveries_dead` | `(dead_at) WHERE status = 'dead'` | 死信筛选与重放 |
| `idx_notification_deliveries_created` | `(created_at)` | 保留期分批清理（V18 走 Index Scan） |
| `idx_notification_deliveries_org_status_created` | `(organization_id, status, created_at DESC)` | 管理面列表 |
| `idx_notification_deliveries_event` | `(event_id)` | 事件扇出视图 |
| `idx_notification_deliveries_user_notification` | `(user_notification_id)` | 收件箱回链 |

领取与确认的定稿口径（供仓储实现）：

1. 领取用**两段式**语句（先 `pending/retry_wait`，再过期 `processing`），不要写成单个 `OR`——两者都能命中部分索引，但两段式能分别强化各自的排序与上限（V16）。
2. `ORDER BY available_at, created_at` + `LIMIT` + `FOR UPDATE SKIP LOCKED`（PG）／`SKIP LOCKED`（MySQL 8）。
3. 确认必须带 fencing：`WHERE id=$1 AND locked_by=$2 AND revision=$3 AND status='processing'`，并校验影响行数为 1；为 0 表示租约已丢失，**不得**写成功态（V20）。
4. 置 `processing` 时同时写 `locked_by/locked_at/lease_expires_at`，租约 TTL > 单项超时 × 批次大小。

### 4.6 `notification_delivery_attempts`（新增：尝试明细，追加型）

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `organization_id` | UUID | 否 | — | 租户 |
| `delivery_id` | UUID | 否 | — | → `notification_deliveries` |
| `attempt_no` | INTEGER | 否 | — | 第几次（从 1 起） |
| `provider_id` | UUID | 是 | NULL | 本次使用的外部 Provider（**快照，不建外键**） |
| `provider_kind` | VARCHAR(64) | 是 | NULL | 适配器类型快照 |
| `status` | VARCHAR(16) | 否 | — | `sent/failed/unknown/suppressed` |
| `error_class` | VARCHAR(64) | 是 | NULL | `permanent/transient/rate_limited/unknown` |
| `provider_message_id` | VARCHAR(255) | 是 | NULL | — |
| `latency_ms` | INTEGER | 是 | NULL | 外部调用耗时 |
| `created_at` | TIMESTAMPTZ | 否 | `now()` | 隐含列 |

约束与索引：`uq_notification_delivery_attempts_delivery_attempt (delivery_id, attempt_no)`；`ck_notification_delivery_attempts_status`、`ck_notification_delivery_attempts_error_class`（闭集，允许 NULL）；`idx_notification_delivery_attempts_delivery (delivery_id, attempt_no)`；`idx_notification_delivery_attempts_org_created (organization_id, created_at DESC)`；外键 `delivery_id → notification_deliveries ON DELETE CASCADE`、`organization_id → organizations ON DELETE CASCADE`；`revision: false`、无 `updated_at`、`rls: true`。

> `provider_id` 刻意**不建外键**：尝试明细是“当时确实调用了谁”的证据。建外键则只能在 `SET NULL`（丢失证据）与 `CASCADE`（随 Provider 删除销毁证据）之间二选一，两者都与“可追溯”冲突。

### 4.7 `notification_suppressions`（新增：退订与渠道反馈）

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `organization_id` | UUID | 是 | NULL | NULL = 平台级抑制（硬退信/投诉） |
| `scope_organization_id` | UUID | 否 | nil | 唯一键载体 |
| `channel` | VARCHAR(32) | 否 | — | 闭集 CHECK |
| `recipient_hash` | VARCHAR(64) | 否 | — | 规范化收件人的 HMAC，不存原值 |
| `reason` | VARCHAR(32) | 否 | — | `user_optout/bounce/complaint/admin_block/provider_unsubscribe` |
| `source` | VARCHAR(64) | 否 | `''` | 来源系统或回调标识 |
| `expires_at` | TIMESTAMPTZ | 是 | NULL | NULL = 长期 |
| `created_at` / `updated_at` / `revision` | — | — | — | — |

约束与索引：`uq_notification_suppressions_scope (scope_organization_id, channel, recipient_hash, reason)`（实测 V：平台级重复报 `23505`）；`ck_notification_suppressions_scope` 同哨兵一致性；`ck_notification_suppressions_reason`、`ck_notification_suppressions_channel` 闭集；`idx_notification_suppressions_lookup (channel, recipient_hash)`。RLS 同 §8-Q1（需 P1）。

解析语义（写入应用层规范）：发信前查询 **平台级 ∪ 本租户** 的抑制行；`complaint`/`bounce` 类不可被用户偏好覆盖。

### 4.8 `notification_provider_secrets`（新增：Provider 密钥子表）

替代原提案的 `notification_providers.config_secret_refs JSONB`（§8-Q11）。

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键（AAD 主键值） |
| `organization_id` | UUID | 否 | — | 租户 |
| `provider_id` | UUID | 否 | — | → `notification_providers` |
| `secret_name` | VARCHAR(64) | 否 | — | `password/app_secret/api_key/client_secret/...` |
| `value_enc` | TEXT | 否 | — | v2 信封密文 |
| `fingerprint` | VARCHAR(64) | 是 | NULL | 明文 SHA-256，用于回填校验与差异告警（不可逆） |
| `created_at` / `updated_at` / `revision` | — | — | — | — |

约束与索引：`uq_notification_provider_secrets_provider_name (provider_id, secret_name)`；`ck_notification_provider_secrets_name CHECK (secret_name <> '')`；`ck_notification_provider_secrets_value CHECK (value_enc <> '')`；外键 `provider_id → notification_providers ON DELETE CASCADE`、`organization_id → organizations ON DELETE CASCADE`；`idx_notification_provider_secrets_org (organization_id)`；`rls: true`。

`value_enc` 必须登记 `DefaultEncryptedColumns`（`Table: guliangiam.notification_provider_secrets, Column: value_enc, PKColumn: id`），否则 KEK 轮换不覆盖。

### 4.9 既有表的改动

| 表 | 改动 | 可行性（生成器） |
|---|---|---|
| `notification_channel_bindings` | 加 `bind_status VARCHAR(16) NOT NULL DEFAULT 'pending'`（CHECK `pending/verified/expired/revoked`）、`verified_at`、`verification_token_hash VARCHAR(64)`、`verification_expires_at`、`external_id_type VARCHAR(32)`（CHECK `openid/unionid/userid/open_id/uin`）、`union_id VARCHAR(255)`、`last_used_at`；新增 `uq_notification_channel_bindings_org_channel_external_verified (organization_id, channel, external_id) WHERE bind_status='verified'`；保留 `verified` 供双写 | 列增 + 部分唯一追加：**支持** |
| `notification_preferences` | **不改**（含唯一键） | 改普通 UNIQUE 定义被拒 |
| `notification_event_preferences`（新增） | `id`、`organization_id`、`user_id`、`event_type`、`channel`、`enabled`、时间戳与 `revision`；`uq_notification_event_preferences_user_event_channel (user_id, event_type, channel)`；`ck_notification_event_preferences_event_type CHECK (event_type <> '' AND event_type NOT LIKE '%*%')`；`idx_notification_event_preferences_org_user (organization_id, user_id)` | 纯新增：**支持** |
| `notification_providers` | 不改列；`config` 只留非敏感参数，密钥迁入 4.8 | — |
| `notifications`（遗留） | **冻结写入**；不改外键（生成器不支持）；窗口内禁止硬删除 Provider；后续版本单独批准后删除 | 改外键：**不支持**（P2） |

`verified` 与 `bind_status` 的双写退出条件：全部行满足 `verified = (bind_status = 'verified')` 且无历史遗留 `verified=true` 未复核行后，在**单独批准的破坏性迁移**中删除 `verified`；期间不加一致性 CHECK（加了会立刻阻断只写 `verified` 的旧路径）。

## 5. 敏感数据与加密

| 数据 | 列 | 分级 | 控制 |
|---|---|---|---|
| 收件人地址 | `notification_deliveries.recipient_enc` | 高 | v2 信封（AAD `v2|guliangiam.notification_deliveries|recipient_enc|id`）；列表只读 `recipient_masked`；登记 `DefaultEncryptedColumns` |
| 正文与变量 | `content`/`variables`/`subject` | 高 | 不落日志；管理面按权限与保留期读取；变量写入前脱敏 |
| 抑制键 | `recipient_hash` | 中 | HMAC-SHA256（含平台级密钥），不可逆；不存原值 |
| 绑定外部身份 | `external_id`/`union_id` | 中 | 读取掩码（首尾各 2 字符），跨租户 404 |
| 校验 token | `verification_token_hash` | 中 | 仅哈希，单次消费 |
| Provider 密钥 | `notification_provider_secrets.value_enc` | 高 | v2 信封（AAD 内含本行 `id`）；接口只回 `Set/Masked` |
| 外部消息 ID | `provider_message_id` | 低 | 可读，用于排障 |
| 错误原因 | `last_error` | 低-中 | 脱敏写入；禁止回显请求/响应体原文 |

`recipient_enc` 规格：信封形如 `v{N}-{alg}-aad:base64(dek):base64(nonce):base64(ciphertext)`（ADR-015 v2），长度为明文的 base64 膨胀（约 1.34 倍）加固定头开销；邮箱上限 320 字符、手机号 ≤ 32 字符，`TEXT` 足够（现状加密列 `access_token` 同为 `TEXT`）。

不新增 KEK purpose：`purpose` 是密钥供给侧的属性，新增 purpose 意味着多一套密钥行与轮换流程；本条数据的隔离需求已由 **AAD 行绑定**（密文只能在原行原列解密）满足。若后续要求“通知数据单独密钥域”，属安全裁决，登记 §11。

## 6. 生命周期与清理

| 对象 | 保留 | 清理方式 | `lifecycle.yaml` |
|---|---|---|---|
| `notification_events` | 90 天 | 叶子到根：`attempts` → `deliveries` → `events`；`events` 只删“无投递行”的行 | 新增条目（表名匹配 `events$`，命中 append_only 类） |
| `notification_deliveries`（`sent`/`suppressed`） | 90 天 | 按 `created_at` 游标分批删除 | 新增条目（含 `lease_expires_at`，命中 expires_at 类） |
| `notification_deliveries`（`dead`） | ≥365 天 | **不进周期清扫**；处置完成后由显式运维任务清理并留审计 | 同上条目内说明 |
| `notification_delivery_attempts` | 30 天 | 随台账清理，先于台账 | 新增条目（命中 append_only 类） |
| `notification_suppressions` | 长期 | 仅清理 `expires_at` 已过期且 `reason <> 'complaint'/'bounce'` 的行 | 新增条目（含 `expires_at`） |
| `notification_templates` / `_versions` | 长期 | 不随业务数据清理；`retired` 版本永久保留 | 建议显式条目（配置类，非强制） |
| `notification_channel_bindings` | 跟随用户生命周期 | 撤销后保留墓碑字段（`external_id` + 撤销时间） | **必须新增**：加 `verification_expires_at` 后命中 expires_at 类 |
| `notification_provider_secrets` | 跟随 Provider | 随 `notification_providers` 级联删除 | 默认策略（配置类） |
| `notifications`（遗留） | 90 天（冻结后） | 冻结窗口结束后单独批准删除表 | 新增条目，标注遗留 |

清理参数（数值登记进 `contracts/registries/lifecycle.yaml` 后由任务读取，不硬编码；禁止在代码里出现第二份天数常量）：批 5000 行、每轮 ≤20 批、批间 200 ms、可续跑、幂等；执行前检查法律保全标记与未处置死信数量，任一未清则整轮跳过并告警。

> 30 天尝试明细短于 90 天台账是**有意**的：台账行保留 `attempts`、`last_error_code`、`provider_message_id` 等摘要，足以解释“何时、经谁、成败”，逐次明细只为近期排障；如需长期逐次证据，应通过审计事件而非尝试表承载。

## 7. 方言与可移植性

| 议题 | PostgreSQL 18 | MySQL 8 | 定稿处理 |
|---|---|---|---|
| 租户隔离 | `FORCE RLS` + GUC 谓词 | 无 RLS | 仓储在 MySQL 必须显式带 `organization_id`（模板/抑制表另需 `scope_organization_id`）谓词 |
| 平台行可读/不可写 | permissive + restrictive 策略（P1） | 无对应能力 | MySQL 侧由仓储的写入谓词与权限保证；差异登记为方言边界 |
| 部分唯一（“至多一个 published”） | `CREATE UNIQUE INDEX ... WHERE` | `STORED` 生成列 + 复合唯一 | 生成器 `unique_partial` 已实现；谓词必须方言中立、只引用本表列 |
| 唯一键含 NULL | 默认不约束 NULL | 同样不约束 | 用哨兵列/常量，**不用**表达式唯一、`NULLS NOT DISTINCT` |
| 哨兵 CHECK | `COALESCE` 可用 | `COALESCE` 可用 | 表达式不含 `::` 转换（MySQL 翻译不处理字面量转换） |
| 复合外键带列级 `SET NULL` | PG 15+ 支持 `SET NULL (col)` | **不支持列清单** | 不采用复合外键；跨租户 Provider 引用由仓储谓词 + 集成测试保证（V13/V14 证据） |
| `SKIP LOCKED` | 支持 | 8.0 支持 | 两方言各自实现领取 SQL，不共用字符串 |
| `JSONB` | `jsonb` | `JSON` | 变量 schema 不做跨方言强依赖查询；不加 `jsonb_typeof` 类 CHECK（无 MySQL 等价） |
| 时间类型 | `TIMESTAMPTZ` | `DATETIME(6)` UTC | 沿用现状 |
| 分区 | 支持但需分区键进主键 | 分区限制更多 | 一期不分区（§8-Q10） |
| GaussDB/openGauss / KingbaseES | PG 复用部分适配 | — | 本设计不新增承诺；部分索引与 `SKIP LOCKED` 需真实实例核实（`OPEN-API-112`） |

## 8. Q1–Q12 逐项裁定

### Q1 平台默认模板（`organization_id IS NULL`）的 RLS 表达

**裁定：同表 NULL 行 + 一条 permissive + 三条 restrictive 策略。**

permissive（读 + 租户写范围）：

```sql
CREATE POLICY tenant_isolation ON guliangiam.notification_templates
    USING (guliangiam.is_super_admin()
           OR organization_id IS NULL
           OR organization_id = guliangiam.current_organization_id())
    WITH CHECK (guliangiam.is_super_admin()
           OR organization_id IS NULL
           OR organization_id = guliangiam.current_organization_id());
```

restrictive（平台行只允许系统作用域写入，按命令拆分）：

```sql
CREATE POLICY platform_default_insert_guard ON guliangiam.notification_templates
    AS RESTRICTIVE FOR INSERT
    WITH CHECK (organization_id IS NOT NULL OR guliangiam.is_super_admin());

CREATE POLICY platform_default_update_guard ON guliangiam.notification_templates
    AS RESTRICTIVE FOR UPDATE
    USING (organization_id IS NOT NULL OR guliangiam.is_super_admin())
    WITH CHECK (organization_id IS NOT NULL OR guliangiam.is_super_admin());

CREATE POLICY platform_default_delete_guard ON guliangiam.notification_templates
    AS RESTRICTIVE FOR DELETE
    USING (organization_id IS NOT NULL OR guliangiam.is_super_admin());
```

理由（实测支撑）：

- 若只用一条 `FOR ALL ... AS RESTRICTIVE USING (true) WITH CHECK (...)`，则 **DELETE 不受 `WITH CHECK` 约束**：实测租户删掉了平台默认行（V7 早期形态），必须按命令拆分 `USING`。
- `AS RESTRICTIVE` 的 `USING` 会与 permissive 做 AND，因此**不能**把读限制写进 restrictive 的 `FOR ALL USING`，否则平台行对租户不可见（读能力丢失）。
- 租户对平台行的 `UPDATE`/`DELETE` 结果是**影响 0 行而非报错**（V7），仓储必须检查影响行数，否则会把“被静默拒绝”当成成功。
- 独立 `platform_notification_templates` 表被否决：投递台账只能有一列 `template_version_id`，两个模板表会让该外键要么拆成两列 + 互斥 CHECK，要么完全失去外键；且平台/租户两套版本表会把“解析链”复制成两套查询。

代价与前置：需要生成器支持多策略（P1）。**P1 已落地**（`rls_policies:` 声明键，1.2.0 起可用），三张表已按本节策略写入 `contracts/schema/80_governance.yaml` 并在 PostgreSQL 18 实测生效（§13 的 W1–W5）。

### Q2 扩展 `notifications` 还是新建 `notification_deliveries`

**裁定：新建 `notification_deliveries`，`notifications` 冻结写入并降级为遗留表（保留 90 天后单独批准删除）。**

理由：

1. **加密回填必须在应用侧一次性重写**：旧表 `recipient TEXT NOT NULL` 是明文，目标是 `recipient_enc` + `recipient_masked`。原地扩列会让同一张表长期同时存在明文列与密文列，且无法在不破坏旧代码的前提下把明文列置空；新表可以在一次回填作业里写全。
2. **值域污染**：旧表 `status VARCHAR(64)` 无 CHECK，历史值未知；新表在创建时即可带闭集 CHECK（V19 已验证 CHECK 生效）。原地加 CHECK 需要先清洗历史数据并承担校验失败风险。
3. **外键语义冲突**：`provider_id NOT NULL` + `ON DELETE CASCADE` 与目标（可空 + `SET NULL`）相反；生成器不支持改外键动作（P2），原地放宽非空列还会触发一次全表重写。
4. **回滚成本**：新表方案回滚 = 停止使用新表，旧表与旧代码原样可用；原地扩展方案回滚 = 反向放宽约束，任何已写入新列的加密数据都无法回退成明文（不可逆）。

迁移窗口：**不做双写**。顺序为“停旧 worker → 回填 `notifications` → `user_notifications` 关联 → 启动新 worker”（与 DES-017 §15.4 的“禁止新旧 worker 并存”一致）。旧表在窗口内保持可读，业务读路径一次性切换。

### Q3 唯一键中 NULL 的替代方案

**裁定：哨兵列 `scope_organization_id`（`NOT NULL DEFAULT` 全零 UUID）+ 普通复合唯一键 + 一致性 CHECK。**

实测依据：V1 证明复合唯一键对 NULL 完全不约束（两条平台行都插入成功），因此“靠唯一键防重复”在 NULL 语义下不成立。

否决的替代：

- **表达式唯一键 `COALESCE(...)`**：生成器 `unique_partial` 支持 `pg_columns`、索引支持 `predicate`，但 MySQL 分支只对**谓词**做生成列模拟，不支持表达式**键列**，会形成“PG 有约束、MySQL 无约束”的分裂。
- **`GENERATED` 列**：`render_column` 不支持生成列语法，声明层表达不了（MySQL 的生成列由生成器内部为 partial-unique 自动产出，不对外暴露）。
- **`NULLS NOT DISTINCT`（PG 15+）**：PG 18 可用，MySQL 无等价，且生成器未输出该子句。
- **应用层保证**：并发下无法防止重复平台模板，不可接受。

字符串维度同理用 `''`/`'*'` 常量而非 NULL（本项目已有 `user_notifications.event_type NOT NULL DEFAULT ''` 先例）。

### Q4 模板不可变性是否用触发器强制

**裁定：不使用触发器。** 数据库层只强制可判定的结构性质：状态闭集、“至多一个 published”（部分唯一）、`published_at`/`checksum` 非空联动；内容不可变由应用状态机（仅 `draft` 可改）与审计保证，并用 `checksum` 定期比对已发布版本是否被越权改写。

理由：

- `00_infra.yaml` 的 `triggers:` 只在 PostgreSQL 渲染；MySQL 侧仅 `user_profiles` 有专用触发路径。引入触发器会造成“PG 有强约束、MySQL 静默无约束”的方言分裂，而这正是本项目反复拒绝的模式。
- 触发器会进入迁移重放、`pg_dump` 恢复与批量修数路径，显著提高运维复杂度；且对超级用户/属主不构成防护。
- 该不变量真正需要防的是**应用缺陷**，检测手段（checksum 比对 + 审计）比拦截更可运维。

若后续安全评审要求数据库层强制，须先补齐 MySQL 触发能力，并按 P1 同样的方式登记为前置能力；不得只在 PG 加。

### Q5 策略是否支持 `event_type='*'` 分类级默认

**裁定：支持，但定义为“可枚举的三种形态”，并固定解析优先级。**

形态：`'*'`（全域默认）、`'auth.*'`（分类级，末段为 `*`）、`'auth.password.changed'`（精确事件）。CHECK 限定这三类：

```sql
CHECK (event_type = '*' OR event_type LIKE '%.*' OR (event_type <> '' AND event_type NOT LIKE '%*%'))
```

唯一键 `(organization_id, event_type)` 保证同一租户同一形态只有一行；解析优先级在应用层固定为“精确 > 最长前缀匹配 > `*` > 平台默认（注册表）”，命中即止，不合并多行。数据库不加“同一租户不得同时存在 `*` 与 `auth.*`”之类跨行约束（避免不可判定的应用语义进入 DDL）。

### Q6 `is_required` 是否保留

**裁定：删除 `notification_channel_policy_items.is_required`；同时把 `notification_channel_policies.mandatory_override` 收敛为 `mandatory_escalate BOOLEAN NOT NULL DEFAULT false`。**

理由：

1. “某渠道必填，失败即整体失败”与 DES-017 §11.1“站内信是唯一必定落库的渠道、任何外部渠道失败都应回落到站内信”直接冲突；两者同时存在时，实现只能二选一，必然产生文档与代码漂移。
2. 必达是**事件级**属性（`notification-events.yaml` 的 `mandatory`），渠道级再设一个必达标志会让“必达”出现两个事实源。
3. 原提案的 `mandatory_override BOOLEAN NULL` 是三元组，但其中“false = 降级”这一状态按设计**不可达**（租户不得关闭平台强制必达）。一个永远取不到的取值是建模缺陷；改成非空布尔 `mandatory_escalate` 后，“降级不可表达”由类型和默认值直接表达。

保留 `fallback_eligible BOOLEAN NULL` 三态：NULL = 沿用平台，true/false 都有真实业务含义（租户可为成本关闭降级）。

### Q7 保留天数与清理批大小

**裁定：台账 `sent`/`suppressed` 90 天、尝试明细 30 天、死信 ≥365 天；批 5000 行、每轮 ≤20 批、批间 200 ms；死信不进周期清扫。**

补充要求（实现必须遵守）：

1. 清理顺序**叶子到根**：`attempts` → `deliveries` → `events`；`deliveries.event_id` 用 `RESTRICT`，因此“还有死信时删事件”会被数据库直接拒绝，避免误删长保留证据。
2. 清理语句必须按 `created_at` 游标 + `LIMIT`，实测走 Index Scan（V18）；不得用无界 `DELETE`。
3. 死信只允许“处置后清理”，并写审计（含操作者、原因、批次范围）。
4. 天数登记进 `contracts/registries/lifecycle.yaml`，任务读注册表而非硬编码；`events$`/`attempts$`/`*_expires_at` 三类覆盖必须补齐，否则 `check-lifecycle-coverage.py` 会硬失败。

### Q8 MySQL 无部分唯一索引的等价实现

**裁定：直接使用生成器既有的 `unique_partial` 机制，不在应用层兜底。**

- PG：`CREATE UNIQUE INDEX uq_... ON t (cols) WHERE <predicate>`。
- MySQL：生成器产出 `<gen_col> TINYINT(1) AS (CASE WHEN (<predicate>) THEN 1 ELSE NULL END) STORED` + `UNIQUE (cols, <gen_col>)`；`NULL` 不参与唯一冲突，等价于“仅谓词成立的行受唯一约束”。
- 约束条件（写进声明评审口径）：谓词只引用本表列、必须确定性（不得含 `now()`/子查询）、必须是方言中立文本（生成器不对谓词做 `::` 类型转换翻译）。
- 剩余差异：MySQL 多出一个实际列（`gen_` 前缀），不出现在 YAML 声明里，因此不影响 Go/TS 类型生成；备份/恢复与 `SELECT *` 会看到它，需在字典生成与运维说明中标注。

### Q9 `recipient_enc` 是否复用现有 crypto 信封

**裁定：复用 v2 信封；列类型 `TEXT`；登记 `DefaultEncryptedColumns`；AAD 绑定本行主键；不新增 KEK purpose。**

- AAD 规范为 `v2|{table}|{column}|{primary_key_value}`（ADR-015），因此 `recipient_enc` 只能在本行本列解密，跨行搬运密文会失败。
- 列宽：邮箱 ≤320 字符、手机号 ≤32 字符，信封为 base64 膨胀（约 1.34 倍）+ 固定头（算法标记、两次 base64 段），`TEXT` 足够（现状 `notification_providers.access_token` 同为 `TEXT` 且已运行）。
- 必须登记，否则 KEK 轮换不覆盖，形成“加密了但永远无法轮换”的隐性缺陷；`scripts/check-encrypted-columns.py` 会校验登记项与声明层列一致（因此声明先行，P4）。
- 独立 KEK 域属安全裁决：若要求“通知数据密钥与身份数据分离”，需新增 purpose 与密钥供给流程，登记 §11 待拍板。

### Q10 高增长台账是否按月分区（ADR-011）及与外键/`ON DELETE` 的交互

**裁定：一期不分区。** 触发再评估的阈值与届时方案一并写死，避免“以后再说”。

实测事实（决定性）：

- 分区表主键/唯一约束**必须包含分区键**：`PRIMARY KEY (id)` 直接报错（V9）；因此 `id` 单列主键不成立。
- 其他表引用分区表时，**被引用唯一约束必须包含分区键**：`FOREIGN KEY (delivery_id) REFERENCES notification_deliveries(id)` 报 `there is no unique constraint matching given keys`（V10）；只有 `(id, created_at)` 复合键可用，这会把 `created_at` 复制进 `notification_delivery_attempts`（并成为其主键/外键的一部分）。
- 生成器只输出 `PARTITION BY RANGE (col)`，**不创建任何分区、不建默认分区、不生成维护任务**；插入落在无分区月份会直接失败（V11）。声明即事故。
- 分区表上的 RLS 正常工作（V12），这不是阻碍。

容量判断：5 万行台账 + 主键索引约 9.4 MB；按 90 天保留与部分索引设计，索引体积与“活跃行数”成正比而非“总行数”（claim 索引 96 kB）。在当前量级，分区带来的运维复杂度（分区创建、跨分区唯一性、外键复制、`ON DELETE` 语义）明显高于收益。

再评估阈值（任一满足即启动分区设计）：单表行数 > 5000 万、表+索引 > 100 GB、或 90 天清理窗口单轮 > 2 小时。届时优先方案是“热表 + 归档表（`notification_deliveries_archive`，按月边界搬迁）”，仍不引入 `PARTITION BY`；只有在归档表也无法满足时才重新评估原生分区，并同时接受 `(id, created_at)` 复合主键与复合外键的代价。

### Q11 Provider `config` secret 回填顺序

**裁定：独立密钥子表 + 四阶段回填，禁止“先删后写”。**

阶段（每阶段独立事务、可重跑、可停）：

| 阶段 | 动作 | 失败时 |
|---|---|---|
| S0 | 部署“双形态读取”代码：优先读 `notification_provider_secrets`，缺失时回落 `config` 明文 | 无数据变更，直接回滚代码 |
| S1 | **加密写入**新表：对每个 Provider 的每个 secret 键，`EncryptWithAAD(table,column,pk=新行 id)` 后插入 `notification_provider_secrets`（`ON CONFLICT (provider_id, secret_name) DO NOTHING` 保证幂等） | 旧形态仍完整可读，重跑即可 |
| S2 | **独立事务校验可解**：换新连接读取新行，解密并与 `config` 中现值做 `fingerprint` 比对；不一致即中止并告警（不进入 S3） | 保留明文，回滚代码即恢复原状 |
| S3 | **再清明文**：`UPDATE notification_providers SET config = config - '<secret_key>' ...`，逐行写审计（记录被移除的键名与明文 SHA-256，不记明文） | 已清理行不受影响；未清理行可重跑 S3 |

约束：

1. **S2 必须在 S1 提交之后用独立事务执行**：同事务校验只能证明“写进去了”，不能证明“KEK 可用、事务外可解”。
2. S3 之后 `config` 中若仍残留任一会话级 secret，`mapper.go` 的读取顺序必须仍以新表为准（避免“明文复活”）。
3. 回填**不得**改变 Push MFA 的读取契约（`internal/app/notificationproviders/mapper.go` 的 `clientSecret`/`clientSecret2` 走 `providers` 表），本变更只覆盖 `notification_providers`。
4. 为什么不用 `config_secret_refs JSONB`：`DefaultEncryptedColumns` 与轮换作业假设“一列一个信封”，JSONB 内多密文会让轮换作业无法按列解密/重加密，且并发改多个键时存在 JSONB 读改写竞争。子表把每个密钥变成一行的 `value_enc`，轮换可直接覆盖。

### Q12 `notifications.provider_id` 改 `SET NULL`/`RESTRICT` 后的历史孤儿检查

**裁定：新表定义 `SET NULL`；遗留表**不改外键**（受生成器限制），改为冻结写入 + 窗口内禁止硬删 Provider；孤儿排查改“历史丢失排查”。**

孤儿问题的结论：在强制且已验证的外键下，`provider_id` 指向不存在的 Provider 的行**不可能存在**（`convalidated = true` 时由约束保证；`CASCADE` 还会在删除时清行）。因此“历史上是否有孤儿”这个问题本身没有意义，真正需要核对的是两件事：

```sql
-- 1) 外键是否处于已验证状态（未验证/被禁用的约束不提供任何保证）
SELECT conname, convalidated, condeferrable
FROM pg_constraint
WHERE conrelid = 'guliangiam.notifications'::regclass AND contype = 'f';

-- 2) 历史是否已被级联删除（按 Provider 删除时间与投递行时间比对；孤儿必然为 0）
SELECT count(*) AS orphan_rows
FROM guliangiam.notifications n
LEFT JOIN guliangiam.notification_providers p ON p.id = n.provider_id
WHERE p.id IS NULL;

-- 3) 跨租户引用（现状无复合外键，只能靠数据核对）
SELECT count(*) AS cross_tenant_refs
FROM guliangiam.notifications n
JOIN guliangiam.notification_providers p ON p.id = n.provider_id
WHERE p.organization_id <> n.organization_id;
```

处置：

1. 新表 `notification_deliveries.provider_id → notification_providers ON DELETE SET NULL`（可移植；V13 证明**复合**外键 + `SET NULL` 在 PG 上会试图把 `organization_id` 也置空而失败，MySQL 更不支持列清单，因此不采用复合外键）。
2. 跨租户 Provider 引用（查询 3）无法用可移植外键阻止：由仓储“解析 Provider 必须带 `organization_id` 谓词”+ 集成测试保证；PG 侧的复合外键（`(organization_id, provider_id)`）作为**可选硬化**记录在此，但需接受 `SET NULL` 不可用（只能用 `RESTRICT`）。
3. 遗留表：保持 `CASCADE`，通过“停写 + 禁止硬删 Provider（管理面改为 `is_enabled=false`）”控制窗口风险；若必须在库层阻止，需 P2（生成器支持改外键动作）或一次显式批准的手工迁移，二者都不在本轮。

## 9. 落地顺序（获批后）

| 步骤 | 内容 | 前置 | 状态（1.2.0） |
|---|---|---|---|
| 0 | 生成器补齐多策略 RLS（P1）；确认 MySQL 侧策略为无操作 | — | 已完成（`rls_policies:` + 共享渲染器，旧路径字节不变） |
| 1 | 声明并生成 `notification_events`、`notification_templates`、`notification_template_versions`、`notification_channel_policies(+items)`、`notification_suppressions`、`notification_provider_secrets` | 步骤 0 | 已完成（V34 同一版本内） |
| 2 | 声明并生成 `notification_deliveries`、`notification_delivery_attempts` | 步骤 1 | 已完成（V34 同一版本内） |
| 3 | 绑定表加 7 列 + “已验证外部身份”部分唯一；新增 `notification_event_preferences` | 步骤 2 | 已完成；**历史行 `bind_status` 回填未做**（结构迁移禁止 DML，见 §13 遗留项 R1） |
| 4 | 登记加密列（`recipient_enc`、`value_enc`）与生命周期分组 | 步骤 2/3 | 已完成（`DefaultEncryptedColumns` + `lifecycle.yaml` 四组） |
| 5 | `notification_providers` 密钥分区回填（S0–S3） | 步骤 1 | **未开始**：依赖业务读写改造与单独安全评审 |
| 6 | `notifications` 冻结与历史回填进新表；停旧 worker、切读路径 | 步骤 2 | **未开始**：属于实现阶段（本轮不含 handler/worker） |
| 7 | 收敛：删除遗留表与 `verified` 列（破坏性，需单独批准） | 步骤 6 稳定运行 | **未开始**：破坏性变更需单独批准 |

每步必须提供配对回滚；回滚**不得**删除已写入的加密数据。所有步骤先在隔离库重放：`bash scripts/check-migrations.sh`、`python3 scripts/check-schema-parity.py`、`bash scripts/check-generated-zero-diff.sh`、`bash scripts/check-rls.sh`。

## 10. 门禁与验收清单（结构层）

- `bash scripts/check-layers.sh`、`bash scripts/check-module-boundaries.sh --strict`：本设计不引入跨层依赖。
- `bash scripts/check-migrations.sh`：版本连续、回滚配对、不可变账本。
- `bash scripts/check-schema-parity.py` / `check-generated-zero-diff.sh`：四方言零差异。
- `bash scripts/check-db-conventions.sh`：命名前缀、`IF NOT EXISTS`、`revision` 规则（原子表必须 `revision: false`）。
- `bash scripts/check-rls.sh`：含 `organization_id` 的表必须声明 RLS；`ENABLE` 必须配 `FORCE`。
- `python3 scripts/check-lifecycle-coverage.py`：`attempts$`、`events$`、`*_expires_at` 三类覆盖。
- `python3 scripts/check-encrypted-columns.py`：加密列登记与声明一致。
- 隔离库集成测试必须覆盖：哨兵唯一键、部分唯一（published）、restrictive 策略拒绝平台行写入、`SKIP LOCKED` 零重复领取、fencing 拒绝旧持有者、清理游标分批、级联与 `SET NULL` 行为。

## 11. 待产品/安全拍板（不阻塞结构定稿）

| 编号 | 事项 | 责任角色 | 阻塞原因 | 关闭条件 |
|---|---|---|---|---|
| D6-Q1 | 通知数据是否需要独立 KEK 域（purpose 分离） | 安全负责人 | 需要新增密钥供给与轮换流程 | 出具结论；若需要，登记密钥 purpose 与迁移方案 |
| D6-Q2 | 必达类别清单与频控阈值 | 产品负责人、安全负责人 | 改变安全默认值 | 清单写入 `notification-events.yaml`，阈值写入 `limits.yaml` |
| D6-Q3 | 死信 365 天是否满足合规最短要求 | 安全/合规 | 取决于行业与合同 | 书面确认保留期 |
| D6-Q4 | 频率控制设施（Redis）不可用时的降级方向 | 安全负责人 | 改变安全默认值 | 结论写入 AC-NOTIF-005 |
| D6-Q5 | 是否允许租户关闭 `fallback_eligible`（成本控制 vs 可达性） | 产品负责人 | 影响触达承诺 | 明确后写入 `notification-events.yaml` 约束 |
| D6-Q6 | 遗留表 `notifications` 的最终删除时点 | 产品负责人、DBA | 破坏性变更 | 冻结窗口结束 + 单独批准 |

## 12. 未验证边界

- **MySQL/国产库**：无实机，`unique_partial` 生成列模拟、CHECK 翻译、`SKIP LOCKED` 领取均为静态证据（P3）。
- **容量与性能**：只在临时库做了 2 万行的计划形态验证，没有真实生产量级的压测、锁等待分析与 VACUUM/膨胀评估；没有清理任务的吞吐数据。
- **备份/恢复**：未验证 `pg_dump`/恢复在 restrictive 策略与生成列下的行为。
- **加密回填**：未在真实 Provider 数据上演练 S1–S3；`fingerprint` 比对口径未实现。
- **锁与并发**：未做多副本真实并发领取压测（只在单连接上验证了 `SKIP LOCKED` 与 fencing 语义）。
- **历史数据回填**：`notification_channel_bindings.bind_status` 的存量行仍为默认 `pending`，回填需单独批准的数据迁移（§13 R1）；`notifications` 明文收件人向 `recipient_enc` 的搬迁属实现阶段。
- **业务实现**：本轮只交付 schema 层（声明/迁移/回滚/注册表），没有 handler、worker、仓储与清理任务，"已上线/已运行"的表述仍不成立。

## 13. schema 层落地记录（1.2.0）

### 13.1 交付物

| 类别 | 落点 |
|---|---|
| 声明 | `contracts/schema/80_governance.yaml`（10 张新表 + `notification_channel_bindings` 7 列与 2 条 CHECK + 1 条部分唯一） |
| 快照 | `contracts/schema/history/active/V34`（结构基线，供下一版本 diff） |
| 迁移 | `db/postgresql/V34__notification_channel_bindings_notification_channel.sql` + `internal/bootstrap/schema_sql/` 镜像 + `internal/bootstrap/migrate.go` 注册 |
| 回滚 | `db/rollback/V34__notification_channel_bindings_notification_channel.down.sql`（qualified `DROP INDEX`，见 13.4） |
| 方言 | `db/mysql/`、`db/gaussdb/`、`db/kingbasees/` 的 V1 当前态重渲染（无增量链，ADR-023） |
| 类型 | `internal/domain/types/generated/schema_types.go`、`web/src/shared/types/generated/schema-types.ts` |
| 加密 | `internal/platform/crypto/reencrypt_job.go` 的 `DefaultEncryptedColumns`（`recipient_enc`、`value_enc`，复用 v2 信封，无新增 KEK） |
| 生命周期 | `contracts/registries/lifecycle.yaml`（events / deliveries / attempts / suppressions / channel_bindings 五条） |
| 引用完整性 | `contracts/registries/referential-integrity.yaml`（`attempts.provider_id` 逻辑引用；两张表的 `scope_organization_id` 哨兵列） |
| 生成器能力 | `scripts/gen_schema.py` 的 `rls_policies:`（P1）、`scripts/schema_common.py` 的 DDL 解析词边界修正 |

### 13.2 PostgreSQL 18.6 实测（临时库，端口 55432）

重放路径：V1 基线（仅剔除 `CREATE EXTENSION pgcrypto`，该嵌入式发行版不含该扩展）→ V2…V34 全链 `ON_ERROR_STOP=1` 顺序执行，零错误；V34 回滚脚本执行后 10 张新表与本版本列/约束/索引全部消失。

| 编号 | 验证内容 | 结果 |
|---|---|---|
| W1 | 策略清单 | 三张平台行表各 1 条 permissive `tenant_isolation` + 3 条 restrictive（INSERT/UPDATE/DELETE 拆分）；其余新表各 1 条 `tenant_isolation` |
| W2 | 租户可见性 | 租户 A 上下文可见「平台行 + A 行」= 2；租户 B 同样 2 且看不到 A 的行；无租户上下文只见平台行（fail-closed） |
| W3 | 租户写平台行 | INSERT 被 `platform_default_insert_guard` 拒绝；UPDATE/DELETE 影响 0 行且平台行存活 |
| W4 | super_admin 旁路 | `super_admin` 上下文可插入平台行（`is_super_admin()` 生效） |
| W5 | 抑制表同构 | 租户 A 可见「平台级 + 本租户」= 2 |
| W6 | 平台行唯一 | 重复平台模板报 `23505`；`scope` 与 `organization_id` 不一致被 CHECK 拒绝 |
| W7 | 部分唯一（published） | 第二个 `published` 报 `23505`，多个 `draft` 并存成功 |
| W8 | 复合外键 | 版本 `scope` 与模板不一致报 `23503`（`fk_notification_template_versions_template_scope`） |
| W9 | `SET NULL` | 删除 Provider 后投递行保留且 `provider_id` 置空 |
| W10 | `RESTRICT` + 级联 | 有投递行时删除事件报 `23503`；删除投递行级联清空尝试明细；清空后可删事件（叶子到根顺序成立） |
| W11 | 状态联动 | `attempts > max_attempts`、`sent` 缺 `sent_at`、`dead` 缺 `dead_at`、租约不成对均被 CHECK 拒绝 |
| W12 | 尝试明细无外键 | `provider_id` 指向不存在的 Provider 仍可写入（证据语义） |
| W13 | 领取索引 | 2 万行时活跃行占多数走 Seq Scan（规划器正确），活跃行占少数时走 `idx_notification_deliveries_claim`（部分索引）；死信、保留期游标、租约回收分别命中 `..._dead`、`..._created`、`..._claim` |

### 13.3 门禁结果

`check-migrations.sh`、`check-schema-parity.py`、`check-generated-zero-diff.sh`（四方言）、`check-rls.sh`、`check-rls-policy-content.py`、`check-db-conventions.sh`、`check-lifecycle-coverage.py`、`check-encrypted-columns.py`、`check-fk-coverage.py`、`check-tenant-isolation.py`、`check-layers.sh`、`check-module-boundaries.sh --strict`、`check-registry-sync.py --strict`、`go build ./...`、`go test ./internal/bootstrap/... ./internal/platform/crypto/...` 全部通过。

### 13.4 落库口径与遗留项

| 编号 | 事项 | 触发条件 | 处置 |
|---|---|---|---|
| R1 | `notification_channel_bindings.bind_status` 存量行回填 | 现有 `verified=true` 的行在 V34 后仍是 `bind_status='pending'` | 结构迁移禁止 DML：需单独批准的数据迁移（或一次性回填作业）把 `verified=true` 行置 `bind_status='verified'` 并补 `verified_at`；回填前读取路径必须同时认可 `verified=true`（双读），否则存量绑定会被判为未验证 |
| R2 | `scope_organization_id` 必须显式写入 | 租户行插入时省略该列（默认全零 UUID） | 被 `ck_*_scope` 拒绝（fail-closed，实测命中）；仓储必须写 `COALESCE(organization_id, '00000000-0000-0000-0000-000000000000')`，不得依赖默认值 |
| R3 | 平台行 UPDATE/DELETE 静默 0 行 | 租户上下文操作平台默认行 | 仓储必须检查影响行数为 0 时按"被拒绝"处理，不得当作成功 |
| R4 | MySQL 无 RLS、无部分索引 | MySQL 8 部署 | 平台行写保护与部分唯一由仓储谓词 + 生成列唯一键承担；`SKIP LOCKED` 独立 SQL。属方言边界，需实机复验（P3） |
| R5 | `V21` 回滚脚本的 `DROP INDEX` 未限定 schema | 该历史版本回滚 | 仅记录：受影响索引随表列删除一并消失，语义无缺口；已在本版本修正渲染器，历史迁移不重写 |

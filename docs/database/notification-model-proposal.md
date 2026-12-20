---
doc_id: GL-IAM-DBD-006
title: 通知与多渠道触达数据模型提案（待数据库评审）
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: 9b93ddaf5f7e8c73e0f4da7feeb6aa1353132aca
upstream:
- GL-IAM-DBD-003
- GL-IAM-DBD-004
- GL-IAM-DBD-005
- GL-IAM-DES-010
downstream: []
related:
- docs/database/logical-model.md
- docs/database/physical-model.md
- docs/design/infrastructure/notification.md
- docs/adr/ADR-041-notification-channel-orchestration.md
- contracts/schema/80_governance.yaml
- contracts/registries/lifecycle.yaml
- internal/infra/postgres/notifications/sql.go
- internal/infra/postgres/notificationproviders/sql.go
- internal/infra/mysql/notifications/sql.go
classification: internal
---

# 通知与多渠道触达数据模型提案（待数据库评审）

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-20 | 架构负责人 | 首次提出模板、渠道策略、投递台账、尝试明细、抑制与绑定验证的结构提案 | 待评审 |

## 1. 提案性质与边界

本文是**结构设计提案**，不是结构事实源。

- 结构事实源仍是 `contracts/schema/*.yaml`；任何 DDL、迁移、回滚与字典都必须由该声明层经 `scripts/gen_schema.py` 生成。本文获批后需要逐表转写为 Schema 声明，本文本身不产生迁移。
- 本文所有表、列、索引、约束**均未在 `contracts/schema/` 声明、未生成迁移、未在任何数据库执行**。评审通过前不得引用本文作为“库中已存在”的依据。
- 现状结构以 `contracts/schema/80_governance.yaml` 为准：`notification_providers`、`notifications`、`user_notifications`、`user_notification_replies`、`notification_preferences`、`notification_channel_bindings` 六张表已存在（下称“现状表”）。

评审结论必须逐表给出：接受 / 修改后接受 / 拒绝，并记录否决理由。涉及 `[待确认]` 的判定见 §9。

## 2. 现状表的结构问题

| 表 | 现状要点 | 问题 |
|---|---|---|
| `notifications` | `provider_id` 非空 + `ON DELETE CASCADE`；`status` 为 `VARCHAR(64)` 无 CHECK；`retry_count` 默认 0；无租约、无调度时间、无幂等键、无渠道优先级 | 删除 Provider 连带删除投递历史；无法表达领取/退避/死信；无法去重 |
| `notification_providers` | `access_token` 已信封加密；`config` JSONB 明文承载 SMTP 口令与第三方 `api_key` | 凭据与参数混存，明文落库 |
| `notification_channel_bindings` | `verified BOOLEAN` 由应用无条件写 true；`external_id` 单列无类型区分 | 缺少验证状态机与校验凭证；无法表达 pending/expired/revoked |
| `notification_preferences` | 粒度 `(user, category, channel)` | 无法做事件级覆盖与全局退订 |
| `user_notifications` | 已有软删除、分类、来源幂等 | 结构基本可用，不需大改 |

## 3. 目标实体关系

```mermaid
erDiagram
  organizations ||--o{ notification_templates : owns
  organizations ||--o{ notification_channel_policies : owns
  organizations ||--o{ notification_deliveries : owns
  organizations ||--o{ notification_channel_bindings : owns
  users ||--o{ notification_deliveries : receives
  users ||--o{ notification_channel_bindings : binds

  notification_templates ||--o{ notification_template_versions : versions
  notification_channel_policies ||--o{ notification_channel_policy_items : items
  notification_deliveries ||--o{ notification_delivery_attempts : attempts
  notification_deliveries }o--|| notification_providers : "routes via"
  notification_deliveries }o--o| user_notifications : "inbox row"
  notification_deliveries }o--o| notification_deliveries : "fallback_of"
  notification_suppressions }o--|| organizations : scopes
```

实体职责：模板承载“说什么”，策略承载“走哪条路”，投递承载“这一次发送”，尝试承载“每一次外部交互”，抑制承载“不许再发”，绑定承载“发给谁的外部身份”。

## 4. 新增表提案

以下类型以 PostgreSQL 表述；方言差异见 §8。

### 4.1 `notification_templates`

用途：模板身份（键）与当前发布指针。

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `organization_id` | UUID | 是 | NULL | NULL 表示平台默认模板 |
| `event_type` | VARCHAR(128) | 否 | — | 事件键，须在 `notification-events.yaml` 登记 |
| `channel` | VARCHAR(32) | 否 | — | `inapp/email/sms/wechat_official/wecom_app/dingtalk/lark/qq` |
| `locale` | VARCHAR(16) | 否 | `zh-CN` | 14 个受支持 locale 之一 |
| `published_version_id` | UUID | 是 | NULL | 当前发布版本；NULL 表示未发布 |
| `created_at` | TIMESTAMPTZ | 否 | `now()` | — |
| `updated_at` | TIMESTAMPTZ | 否 | `now()` | — |
| `revision` | BIGINT | 否 | 1 | 乐观并发 |

约束与索引：

- 唯一：`(COALESCE(organization_id, '00000000-0000-0000-0000-000000000000'::uuid), event_type, channel, locale)`。用哨兵值替代 NULL 以在 PG/MySQL 都成立见 §8-Q3。
- 检查：`channel IN (...)`、`locale IN (...) ` 使用枚举闭集；`event_type <> ''`。
- 外键：`organization_id → organizations(id) ON DELETE CASCADE`；`published_version_id → notification_template_versions(id) ON DELETE SET NULL`。
- RLS：启用；平台默认行（`organization_id IS NULL`）需要“所有租户可读、仅平台管理员可写”的策略，这是 RLS 表达上的新增形态，见 §9-Q1。

### 4.2 `notification_template_versions`

用途：不可变的模板版本内容与审校状态。

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `template_id` | UUID | 否 | — | 外键 |
| `organization_id` | UUID | 是 | NULL | 与模板一致，冗余以便 RLS |
| `version` | INTEGER | 否 | — | 同一 template 内递增 |
| `status` | VARCHAR(16) | 否 | `draft` | `draft/in_review/published/retired` |
| `subject_template` | TEXT | 是 | NULL | 邮件/站内信/卡片标题；短信为空 |
| `body_template` | TEXT | 否 | — | 正文模板 |
| `format` | VARCHAR(16) | 否 | `text` | `text/markdown/html` |
| `variables_schema` | JSONB | 否 | `'[]'::jsonb` | 变量名/类型/必填/示例的固化快照 |
| `sms_provider_template_code` | VARCHAR(128) | 是 | NULL | 短信供应商侧模板码 |
| `link_pattern` | VARCHAR(512) | 是 | NULL | 受信基址下的相对路径模板 |
| `checksum` | VARCHAR(64) | 否 | — | 内容指纹，用于发布前差异比对 |
| `reviewed_by` | VARCHAR(255) | 是 | NULL | 审校角色（不虚构个人姓名） |
| `published_at` | TIMESTAMPTZ | 是 | NULL | — |
| `created_at` / `updated_at` / `revision` | — | — | — | 同现状表约定 |

约束与索引：

- 唯一：`(template_id, version)`。
- 部分唯一：`(template_id) WHERE status = 'published'` —— 保证同键只有一个发布版本。
- 检查：`status IN ('draft','in_review','published','retired')`；`checksum <> ''`。
- 不可变性：`published`/`retired` 行的内容列只读（由应用层保证；如需强约束可加触发器，是否引入见 §9-Q4）。

### 4.3 `notification_channel_policies` 与 `notification_channel_policy_items`

用途：租户级渠道覆盖（L2 层）。

`notification_channel_policies`：

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `organization_id` | UUID | 否 | — | 租户 |
| `event_type` | VARCHAR(128) | 否 | — | 事件键；可用 `*` 表示分类级默认（见 §9-Q5） |
| `mandatory_override` | BOOLEAN | 是 | NULL | NULL 表示沿用平台；true 只允许升级不允许降级由应用层校验 |
| `fallback_eligible` | BOOLEAN | 是 | NULL | 同上 |
| `is_enabled` | BOOLEAN | 否 | true | 关闭即回到平台默认，不删除行 |
| `created_at` / `updated_at` / `revision` | — | — | — | — |

`notification_channel_policy_items`（有序渠道项）：

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `policy_id` | UUID | 否 | — | 外键 |
| `organization_id` | UUID | 否 | — | 冗余用于 RLS |
| `channel` | VARCHAR(32) | 否 | — | 渠道 |
| `position` | INTEGER | 否 | — | 顺序（升序） |
| `priority` | INTEGER | 否 | 100 | Provider 选择优先级 |
| `weight` | INTEGER | 否 | 100 | 同优先级加权，0 表示不参与 |
| `provider_group` | VARCHAR(64) | 是 | NULL | 限定 Provider 子集 |
| `is_required` | BOOLEAN | 否 | false | 该渠道失败是否阻断整体（不应设为 true，见 §9-Q6） |

约束：唯一 `(policy_id, channel)`；唯一 `(policy_id, position)`；检查 `weight >= 0 AND weight <= 1000`。

### 4.4 `notification_deliveries`

用途：一次“事件 × 收件人 × 渠道”的投递事实与执行状态。

**关键判定：扩展 `notifications` 还是新建表。** 本文建议**新建 `notification_deliveries`**，`notifications` 保留一个迁移窗口的只读兼容视图，理由：现状表已含历史行且 `provider_id NOT NULL`/`CASCADE` 语义与目标冲突，原地扩展需要放宽非空 + 改外键动作 + 回填，风险高于新建；新建可把 claim/lease 列一次设计到位。该判定需 DBA 明确同意（§9-Q2）。

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `organization_id` | UUID | 否 | — | 租户 |
| `event_id` | UUID | 否 | — | 通知事实 ID（一次事件） |
| `event_type` | VARCHAR(128) | 否 | — | 事件键快照 |
| `user_id` | UUID | 是 | NULL | 收件人为平台用户时填写 |
| `user_notification_id` | UUID | 是 | NULL | 关联收件箱行（inapp 必填） |
| `channel` | VARCHAR(32) | 否 | — | 渠道 |
| `provider_id` | UUID | 是 | NULL | 可空（入队时未定或 Provider 已删） |
| `provider_kind` | VARCHAR(64) | 是 | NULL | 实际适配器类型快照 |
| `recipient_enc` | TEXT | 否 | — | 收件人地址（信封加密，见 §6） |
| `recipient_masked` | VARCHAR(128) | 否 | — | 掩码投影，供列表直接返回 |
| `binding_id` | UUID | 是 | NULL | IM 渠道实际使用的绑定 |
| `template_version_id` | UUID | 是 | NULL | 渲染所用版本 |
| `template_locale` | VARCHAR(16) | 是 | NULL | 实际解析到的 locale |
| `render_source` | VARCHAR(16) | 否 | `template` | `template/legacy` |
| `subject` | TEXT | 是 | NULL | 渲染快照 |
| `content` | TEXT | 是 | — | 渲染快照 |
| `variables` | JSONB | 是 | NULL | 变量快照（脱敏后） |
| `idempotency_key` | VARCHAR(128) | 否 | — | `hash(event_id,user_id,channel)` |
| `fallback_of` | UUID | 是 | NULL | 跨渠道降级的原投递行 |
| `status` | VARCHAR(16) | 否 | `pending` | `pending/processing/sent/retry_wait/unknown/failed/dead/suppressed` |
| `attempts` | INTEGER | 否 | 0 | 已尝试次数 |
| `max_attempts` | INTEGER | 否 | 6 | 该行预算快照 |
| `available_at` | TIMESTAMPTZ | 否 | `now()` | 退避调度时间 |
| `locked_by` | VARCHAR(128) | 是 | NULL | worker 标识 |
| `locked_at` | TIMESTAMPTZ | 是 | NULL | 领取时间 |
| `lease_expires_at` | TIMESTAMPTZ | 是 | NULL | 租约到期 |
| `provider_message_id` | VARCHAR(255) | 是 | NULL | 外部消息 ID |
| `last_error_code` | VARCHAR(64) | 是 | NULL | 错误分类（低基数） |
| `last_error` | TEXT | 是 | NULL | 脱敏后原因 |
| `dead_at` | TIMESTAMPTZ | 是 | NULL | 进入死信时间 |
| `sent_at` | TIMESTAMPTZ | 是 | NULL | — |
| `created_at` / `updated_at` / `revision` | — | — | — | — |

约束与索引：

- 唯一：`(organization_id, idempotency_key)` —— 投递级幂等。
- 检查：`status IN (...)`；`attempts >= 0 AND attempts <= max_attempts + 1`；`render_source IN ('template','legacy')`。
- 外键：`organization_id → organizations CASCADE`；`user_id → users SET NULL`；`provider_id → notification_providers ON DELETE SET NULL`（**不再 CASCADE**）；`user_notification_id → user_notifications SET NULL`；`binding_id → notification_channel_bindings SET NULL`；`template_version_id → notification_template_versions SET NULL`；`fallback_of → self SET NULL`。
- 索引：
  - `idx_notification_deliveries_claim (status, available_at, created_at)` —— 领取路径；
  - `idx_notification_deliveries_lease (status, lease_expires_at)` —— 回收路径；
  - `idx_notification_deliveries_org_status_created (organization_id, status, created_at DESC)` —— 管理面；
  - `idx_notification_deliveries_event (event_id)`；
  - `idx_notification_deliveries_user_notification (user_notification_id)`。
- RLS：启用。worker 在系统作用域事务内领取（沿用 DEF-35 的做法）。

### 4.5 `notification_delivery_attempts`

用途：追加型尝试明细，支撑排障与质量分析。

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `organization_id` | UUID | 否 | — | 租户 |
| `delivery_id` | UUID | 否 | — | 外键 |
| `attempt_no` | INTEGER | 否 | — | 第几次 |
| `provider_id` | UUID | 是 | NULL | 本次使用的 Provider |
| `status` | VARCHAR(16) | 否 | — | `sent/failed/unknown/suppressed` |
| `error_class` | VARCHAR(64) | 是 | NULL | `permanent/transient/rate_limited/unknown` |
| `provider_message_id` | VARCHAR(255) | 是 | NULL | — |
| `latency_ms` | INTEGER | 是 | NULL | 外部调用耗时 |
| `created_at` | TIMESTAMPTZ | 否 | `now()` | — |

约束与索引：唯一 `(delivery_id, attempt_no)`；索引 `(delivery_id, created_at)`、`(organization_id, created_at DESC)`。无 `revision`（追加型）。

### 4.6 `notification_suppressions`

用途：退订、渠道侧反馈（硬退信/投诉/上行退订）与管理员封禁。

| 列 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | UUID | 否 | — | 主键 |
| `organization_id` | UUID | 是 | NULL | NULL 表示平台级抑制 |
| `channel` | VARCHAR(32) | 否 | — | 渠道 |
| `recipient_hash` | VARCHAR(64) | 否 | — | 收件人规范化后的哈希（不存原值） |
| `reason` | VARCHAR(32) | 否 | — | `user_optout/bounce/complaint/admin_block/provider_unsubscribe` |
| `source` | VARCHAR(64) | 是 | NULL | 来源系统或回调标识 |
| `expires_at` | TIMESTAMPTZ | 是 | NULL | NULL 表示长期 |
| `created_at` | TIMESTAMPTZ | 否 | — | — |
| `revision` | BIGINT | 否 | 1 | — |

约束与索引：唯一 `(COALESCE(organization_id, 哨兵), channel, recipient_hash, reason)`；索引 `(channel, recipient_hash)` 供发送前查询。

### 4.7 绑定表扩展（`notification_channel_bindings`）

| 变更 | 说明 |
|---|---|
| 新增 `bind_status VARCHAR(16) NOT NULL DEFAULT 'pending'` | `pending/verified/expired/revoked`；取代 `verified` 的布尔语义 |
| 新增 `verified_at TIMESTAMPTZ NULL` | 验证成功时间 |
| 新增 `verification_token_hash VARCHAR(64) NULL` | 一次性校验 token 的哈希 |
| 新增 `verification_expires_at TIMESTAMPTZ NULL` | token 有效期 |
| 新增 `external_id_type VARCHAR(32) NULL` | `openid/unionid/userid/open_id/uin` |
| 新增 `union_id VARCHAR(255) NULL` | 跨应用身份 |
| 新增 `last_used_at TIMESTAMPTZ NULL` | 最近一次用于投递 |
| 保留 `verified BOOLEAN` | 迁移窗口内双写；下线前不得删除 |
| 唯一约束调整 | `(user_id, channel, external_id)` 保留；新增 `(organization_id, channel, external_id)` 的部分唯一（`bind_status='verified'`）以防同一外部身份在多用户间冲突 |

`verified` 与 `bind_status` 的双写窗口必须有明确退出条件：全部行满足 `verified = (bind_status='verified')` 后，才可在后续迁移删除 `verified`。

## 5. 现有表的最小改动

| 表 | 改动 | 理由 |
|---|---|---|
| `notification_preferences` | 新增 `event_type VARCHAR(128) NULL`；唯一约束改为 `(user_id, category, channel, COALESCE(event_type,''))` | 支持事件级覆盖，保留分类级兼容 |
| `notifications` | 迁移窗口内作为只读兼容视图；若 §9-Q2 判定原地扩展则改为加列 | 避免新旧双写长期并存 |
| `notification_providers` | 新增 `config_secret_refs JSONB NULL`；`config` 中既有 secret 键在回填后置空并标记 | 凭据分区，避免明文 |

`notification_providers` 的 secret 回填属于敏感数据迁移，必须单独走安全评审：先以 `crypto.EncryptColumn` 加密写入新载体，校验可解，再清空 `config` 中的明文键；任何一步失败应保持旧形态可读，不做“先删后写”。

## 6. 敏感数据分级

| 数据 | 分级 | 控制 |
|---|---|---|
| `recipient_enc` | 高（个人联系信息） | 信封加密 + AAD 绑定（表/列/主键）；列表只读 `recipient_masked` |
| `content`/`variables`（含验证码、链接） | 高 | 不记日志；管理面按权限与保留期读取；变量快照脱敏 |
| `verification_token_hash` | 中 | 仅哈希；不可逆 |
| `external_id`/`union_id` | 中（外部身份标识） | 掩码投影；跨租户 404 |
| `provider_message_id` | 低 | 可读，用于排障 |
| `last_error` | 低-中 | 脱敏后写入，禁止回显请求体与响应体原文 |

加密列必须登记到 `internal/platform/crypto` 的 `DefaultEncryptedColumns`，否则 KEK 轮换不会覆盖，形成“加密了但永远无法轮换”的隐性缺陷。

## 7. 生命周期与清理

| 表 | 保留 | 清理方式 |
|---|---|---|
| `notification_deliveries`（`sent`/`suppressed`） | 短保留 | 按 `created_at` 分批、有 LIMIT、先归档后删除 |
| `notification_deliveries`（`dead`） | 长保留 | 处置完成后方可清理，且需审计留痕 |
| `notification_delivery_attempts` | 更短 | 随台账清理，先于台账 |
| `notification_suppressions` | 长期（投诉类不清理） | 仅清理过期且非投诉类 |
| `notification_template_versions`（`retired`） | 长期 | 不随业务数据清理 |
| `notification_channel_bindings`（`revoked`） | 墓碑保留 | 保留外部 ID 与撤销时间用于防重放 |

具体天数属 §9-Q7，需与 `contracts/registries/lifecycle.yaml` 的分组口径一致，并在登记后由清理任务读取注册表而不是硬编码。

## 8. 方言与可移植性

| 议题 | PostgreSQL | MySQL | 处理 |
|---|---|---|---|
| 租户隔离 | RLS FORCE | 无 RLS，显式 `organization_id` 谓词 | 仓储在 MySQL 实现必须带 `organization_id AND user_id`；计划评测覆盖两种方言 |
| 部分唯一索引 | 支持 `WHERE` | 不支持；需函数索引/生成列或应用层保证 | 见 §9-Q8；MySQL 侧可退化为“发布前事务内校验 + 唯一键兜底” |
| `NULL` 参与唯一 | 唯一约束不约束 NULL | 同上 | 用哨兵 UUID / 空串替代 NULL 参与唯一键 |
| `SKIP LOCKED` | 支持 | MySQL 8.0 支持 | 领取 SQL 需双方言各自实现，不得共用字符串 |
| JSONB | `jsonb` + GIN 可选 | `JSON` | 变量 schema 查询不做跨方言强依赖 |
| 时间类型 | `TIMESTAMPTZ` | `DATETIME(6)` UTC | 沿用现状约定 |
| 部分索引/表达式索引 | 支持 | 受限 | 索引用途需在 MySQL 侧重新评估，不可假设等价 |

GaussDB/openGauss 与 KingbaseES 属 PG 复用部分适配，本提案不新增承诺；其在部分索引与 `SKIP LOCKED` 上的行为需真实实例核实后才能声明支持。

## 9. 待评审判定项

| 编号 | 判定项 | 需要的结论 |
|---|---|---|
| Q1 | 平台默认模板（`organization_id IS NULL`）的 RLS 表达 | 采用“NULL 行全员可读”的策略，还是改为独立 `platform_notification_templates` 表 |
| Q2 | 扩展 `notifications` 还是新建 `notification_deliveries` | 需明确迁移窗口、双写或视图方案，以及旧行回填口径 |
| Q3 | 唯一键中 NULL 的替代方案 | 哨兵 UUID 是否可接受；是否改用 `GENERATED` 列 |
| Q4 | 模板不可变性是否用触发器强制 | 触发器会引入方言差异与运维复杂度 |
| Q5 | 策略是否支持 `event_type='*'` 分类级默认 | 影响唯一键与解析优先级 |
| Q6 | `is_required` 是否保留 | “必填渠道失败即整体失败”与站内信兜底策略冲突，建议删除该列 |
| Q7 | 保留天数与清理批大小 | 需合规与容量共同确认 |
| Q8 | MySQL 部分唯一的替代实现 | 生成列 + 唯一索引，或应用层事务校验 |
| Q9 | `recipient_enc` 是否使用现有 `crypto` 信封 | 列宽是否足够（现状 `access_token` 为 TEXT，可容纳）；是否需要独立 KEK 域 |
| Q10 | 是否按 `created_at` 月分区 | 需先有容量估算；分区表与 `ON DELETE` 外键的交互需验证 |

## 10. 迁移顺序建议（获批后）

1. 新增 `notification_templates` / `notification_template_versions` / `notification_channel_policies` / `notification_channel_policy_items` / `notification_suppressions`（纯新增，无回填）。
2. 新增 `notification_deliveries` / `notification_delivery_attempts`。
3. 绑定表加列（可空，双写 `verified`）。
4. 偏好表加 `event_type` 并调整唯一约束（需先确认无重复数据）。
5. Provider `config` secret 分区与回填（单独安全评审）。
6. 历史台账回填与只读视图切换。
7. 收敛：删除兼容列/视图（破坏性，需单独批准）。

每一步都必须提供配对回滚，且回滚不得删除已写入的加密数据。所有步骤先在隔离库重放并通过 `bash scripts/check-migrations.sh`、`bash scripts/check-schema-parity.py` 与 `bash scripts/check-generated-zero-diff.sh`。

## 11. 未验证边界

本文未声明任何 Schema、未生成迁移、未执行 DDL、未做容量估算、未验证方言差异。表名、列名与类型均为提案，评审后可能调整；任何以本文为依据的实现都必须在 `contracts/schema/` 落地并通过生成链门禁后，才具备结构事实地位。

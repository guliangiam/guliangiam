---
doc_id: GL-IAM-DES-017
title: 通知与多渠道触达：渠道策略、模板、投递可靠性与第三方 IM 绑定
version: 1.2.0
status: draft
owner: 架构负责人
approver: null
baseline: 9b93ddaf5f7e8c73e0f4da7feeb6aa1353132aca
upstream:
- GL-IAM-DES-001
- GL-IAM-DES-007
- GL-IAM-ARC-003
- GL-IAM-ARC-004
- GL-IAM-ARC-005
- GL-IAM-ARC-006
- GL-IAM-ARC-007
- GL-IAM-DBD-005
downstream:
- GL-IAM-DBD-008
related:
- docs/adr/ADR-045-notification-channel-orchestration.md
- docs/database/notification-model-proposal.md
- docs/requirements/functional.md
- docs/acceptance-criteria.md
- docs/design/infrastructure/platform.md
- contracts/registries/notification-events.yaml
- contracts/registries/outbox.yaml
- contracts/schema/80_governance.yaml
- internal/app/usernotifications/publish.go
- internal/app/notifications/worker.go
- internal/infra/postgres/notifications/sql.go
- internal/infra/postgres/notificationproviders/mapper.go
- internal/app/notificationproviders/create.go
- internal/app/usernotifications/preferences.go
- internal/app/messages/service.go
- internal/platform/outbox/worker.go
- internal/infra/notification/factory.go
- internal/bootstrap/runtime_notification.go
classification: internal
---

# 通知与多渠道触达：渠道策略、模板、投递可靠性与第三方 IM 绑定

设计锚点：[DESIGN:infrastructure/notification]

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.2.0 | 2026-12-24 | 文档工程师（依据 J-07/J-09/JD-04、RL-005 与联合评审 06 终稿 §12） | 新增 §23「2026-12-24 实现现状分层」作为通知簇**唯一详细现状台账**；更正 §13.2「指标与 SLO 均未实现」（11 个指标族已存在，仅 SLO 分组缺）与 §18「注册表/Schema 尚未实施」（通知结构已落 V34/V35，内核已实现）两处过期现在时；其余章节作为目标设计保留，历史版本行不回改。status 仍 draft、approver 仍 null | 待评审（07c 仅授权整改，非批准） |
| 1.0.0 | 2026-12-20 | 架构负责人 | 首次建立通知渠道策略、模板本地化、投递可靠性与 IM 绑定的目标设计与分期方案 | 待评审 |
| 1.0.1 | 2026-12-20 | DBA/架构 | 按 DBD-008 数据库评审定稿回改结构相关表述：投递台账为新建表、`notifications` 冻结、幂等事实表、密钥子表、绑定状态列、保留期与分区结论 | DBA 数据库专项评审意见（仅结构裁定，非本文档批准；2026-12-24 措辞澄清） |
| 1.0.2 | 2026-12-20 | 全栈工程师 | 前后端合并收口：事件目录接口、台账 RFC3339 时间范围、批量已读、模板 ID/版本 ID 路径分离、重放入队结果与治理端点 OpenAPI 模型；IM 绑定验证明确为二期，邮箱/手机沿用资料已验证状态 | 待评审 |
| 1.0.3 | 2026-12-21 | 架构负责人 | 合并 develop 后重编号：DES-010→DES-017、ADR-041→ADR-045；通知迁移由撞车的 V33 重编为 V34，渠道绑定验证边界与前端事件目录接口同步 | 待评审 |
| 1.0.4 | 2026-12-21 | 架构负责人 | front matter `downstream` 补 DBD-008，闭合通知数据模型上下游互指；无正文语义变更 | 待评审 |
| 1.1.0 | 2026-12-22 | 文档工程师 | 按 ADR-046/ACR-12 补 P0-5a/b/c 分期、管理面 Webhook/Slack/Teams 与用户 IM 绑定边界、C2 后 Schema 时序和 AC-PDX-007…009；纠正“结构未生成”的过期表述 | 待评审 |

## 1. 上下文与需求映射

本文回答一个问题：当业务域说“发生了某件事、要告诉某个人”时，平台如何决定走哪些渠道、用什么语言和文案、经哪个 Provider、失败了怎么重试和兜底、以及如何证明它确实送达。

范围包括站内信（inbox）、邮件、短信、第三方 IM（微信公众号模板消息、企业微信应用消息、钉钉、飞书、QQ），以及支撑它们的模板、渠道策略、Provider 选择、投递台账、退订/偏好、绑定验证、频控、审计与可观测。**不**包括 Push MFA 的挑战协议本身（属 `docs/design/auth/authentication.md`）、工单业务状态机（属治理域），也不包括营销自动化与用户旅程编排。

`[代码事实]` 当前通知能力散落在四条路径：业务用例经 `internal/app/usernotifications/publish.go` 写收件箱并扇出已启用渠道；Outbox handler（`internal/app/usernotifications/handler_outbox.go`）把领域事件转成收件箱消息；定时扫描（`internal/app/usernotifications/expiry.go`）产生到期提醒；管理面直发经 `internal/app/notifications/create.go` 与 `/api/v1/messages/*` 同步调用 `NotificationFactory`（`internal/app/messages/service.go`）。`[契约事实]` 目标行为约束写在 `docs/design/infrastructure/platform.md` §8.2 的十一条要求中。

### 1.1 §8.2 十一条要求的符合性判定

下表把 §8.2 正文拆成十一条可判定要求，并给出当前状态。**编号 N-R01…N-R11 是本文的本地引用标签，用于逐条追溯，不是新的需求编号。**

| 标签 | §8.2 要求（要点） | 当前状态 | 证据 |
|---|---|---|---|
| N-R01 | 通知 Provider 覆盖邮件、短信和 IM 推送 | 满足 | `internal/domain/notificationproviders/provider_type.go` 闭集含 email/sms/wecom_app/wechat_official/dingtalk/lark 等；`internal/bootstrap/runtime_notification.go` 注册适配器 |
| N-R02 | 通知模板和事件按 `notification-events.yaml` 与注册表管理 | 部分 | 事件已登记于 `contracts/registries/notification-events.yaml`，但该表自述为“治理元数据”，运行期不读取；无模板实体 |
| N-R03 | 业务用例只创建通知事实/Outbox | 不满足 | `internal/app/auth/password_change.go`、`internal/app/users/notify.go` 直接传标题正文；`internal/app/messages/service.go` 同步直发 |
| N-R04 | Worker 解析租户 Provider、模板、语言、收件人和频控后发送 | 不满足 | `internal/app/notifications/worker.go` 只按 `ProviderID` 取行并直发；未读模板、未读 locale、无频控 |
| N-R05 | 收件人地址、验证码和安全链接属敏感数据 | 满足（分级） | `internal/platform/redact/mask.go` 提供 `MaskRecipient`；分级见 `docs/requirements/data.md` |
| N-R06 | 日志只保留脱敏目标和 Provider 消息 ID | 部分 | worker 日志用 `MaskRecipient`，但未记录 Provider 消息 ID；`variables` 与错误正文仍可能带链接与地址 |
| N-R07 | 重试使用通知事件 ID 与 Provider 幂等能力，避免重复发送验证码/重置链接/支付通知 | 不满足 | 投递行 ID 为随机 UUID，无幂等键；`internal/infra/postgres/notifications/sql.go` 的领取语句无去重维度 |
| N-R08 | 模板渲染对变量做转义 | 不满足 | `renderChannelContent` 仅为 `content + "\n\n" + link` 字符串拼接 |
| N-R09 | 链接使用可信基址和短期 token | 不满足 | `link` 由调用方直接传入并原样拼接 |
| N-R10 | 模板修改需版本、审计和测试 | 不满足 | 无模板实体，文案改动即代码改动 |
| N-R11 | 站内信与外部推送是不同投递渠道；统一通知中心产品边界不能由一个列表页替代 | 部分 | 数据模型已分离（`user_notifications` vs `notifications`），但产品侧只有单页收件箱，且外部渠道状态不回显给用户 |

判定合计：**整条要求完全成立 2 条**（N-R01、N-R05）；**部分成立 3 条**（N-R02 事件已登记但无模板实体、N-R06 日志已掩码但缺 Provider 消息 ID、N-R11 数据模型已分离但产品边界未收敛）；**不成立 6 条**（N-R03、N-R04、N-R07、N-R08、N-R09、N-R10）。

前一轮只读审查按“要求中已成立的具体方面”计数得到 5 条成立（Provider 类型、事件登记、站内信与外部推送分离、收件人敏感分级、日志脱敏目标）。本表改为按**整条要求是否全部成立**复核，因此判定更严格：事件登记成立不等于模板受管，日志掩码成立不等于回执可追溯，数据模型分离成立不等于产品边界收敛。两组计数的差异本身就是本轮需要收敛的对象，不得择一引用以美化现状。

### 1.2 需求映射

新增需求族 NOTIF-001…NOTIF-012 的口径登记在 [功能需求 §20](../../requirements/functional.md)，验收条目登记在 [验收条件 §15](../../acceptance-criteria.md)。设计决策的取舍理由单独成篇：[ADR-045](../../adr/ADR-045-notification-channel-orchestration.md)。表结构与迁移提案见 [通知数据模型提案](../../database/notification-model-proposal.md)。

| 需求 | 本文落点 | 验收 |
|---|---|---|
| NOTIF-001 事件键渠道策略 | §4 | AC-NOTIF-001 |
| NOTIF-002 用户偏好与退订 | §4.3、§8 | AC-NOTIF-001、AC-NOTIF-005 |
| NOTIF-003 失败降级与必达类别 | §4.4、§8.2 | AC-NOTIF-001 |
| NOTIF-004 模板、版本与本地化 | §5 | AC-NOTIF-002 |
| NOTIF-005 站内信一等渠道 | §11 | AC-NOTIF-001 |
| NOTIF-006 邮件与短信渠道 | §6.2、§9 | AC-NOTIF-003、AC-NOTIF-004 |
| NOTIF-007 第三方 IM 渠道与绑定验证 | §10 | AC-NOTIF-007 |
| NOTIF-008 投递领取、退避、死信、重放 | §7 | AC-NOTIF-003、AC-NOTIF-004 |
| NOTIF-009 投递幂等与频控 | §7.5、§8 | AC-NOTIF-003、AC-NOTIF-005 |
| NOTIF-010 凭据加密与 PII 脱敏 | §6.4、§12.3 | AC-NOTIF-006 |
| NOTIF-011 通知审计 | §12.2 | AC-NOTIF-008 |
| NOTIF-012 指标、SLO 与保留期 | §13、§14 | AC-NOTIF-008 |

## 2. 现状事实与差距台账

### 2.1 已具备且应复用的资产

- **Outbox 投递内核**：`internal/platform/outbox/worker.go` + `internal/infra/postgres/outbox/sql.go` 已实现 `FOR UPDATE SKIP LOCKED` 领取、`locked_by/locked_at` 租约回收、owner+revision fencing、指数退避（`2^n` 秒、上限 300s、±20% 抖动）、死信迁移与重放；参数固化在 `contracts/registries/outbox.yaml`。
- **信封加密**：`internal/platform/crypto` 提供 AAD 绑定的 `EncryptColumn`/`DecryptEnvelopeColumn` 与 `DefaultEncryptedColumns` 轮换清单；`notification_providers.access_token` 已在清单内。
- **Provider 双轨目录**：`providers`（kind 闭集含 `notification`）+ `notification_providers`（原生配置行），归属规则见 ADR-037 与 `contracts/registries/provider-kinds.yaml`。
- **收件箱模型**：`user_notifications` 已有分类、已读、软删除、回复与 `ExistsBySource` 幂等判定。
- **脱敏与枚举**：`internal/platform/redact`（`MaskRecipient`、`SanitizeText`、`IsSensitiveField`）、`internal/platform/enumset`（闭集校验）。
- **限流设施**：`internal/platform/middleware/ratelimit.go` 与 `ratelimit_redis.go` 提供 Redis 令牌桶（ADR-019），但面向 HTTP 中间件，非 HTTP 侧计数需要薄适配。
- **多语言基础设施**：`internal/platform/i18n` 与 14 个 locale 目录；组织语言白名单在 `organization_settings.languages`，用户语言在 `user_profiles.properties.language`。

### 2.2 差距台账

| 编号 | 差距 | 代码事实 | 影响 |
|---|---|---|---|
| G-01 | 无统一发布契约，四条入口并存 | `internal/app/notifications/create.go`、`internal/app/messages/service.go`、`internal/app/usernotifications/publish.go` | 渠道决策、审计、频控、脱敏无法集中实施 |
| G-02 | 渠道选择按类型名取第一个 | `pickProviderForChannel`（`publish.go`）遍历返回首个 `ProviderType == channel` | 多 Provider 时无优先级、无权重、无健康切换 |
| G-03 | 无模板实体，`template_id` 只透传 | `notifications.template_id` 无读取方；文案硬编码在 `internal/app/users/notify.go`、`internal/app/auth/password_change.go`、`handler_outbox.go` | 文案与注册表漂移；无法审校、版本化、多语言 |
| G-04 | 未读取 locale | `renderChannelContent` 只用 `Content` 与 `Link` | 多语言通知不生效 |
| G-05 | 投递领取无租约 | `queryListPendingRetries` 无 `SKIP LOCKED`、无 `available_at` | 多副本重复投递 |
| G-06 | 批次超时烧重试额度 | `processPendingNotifications` 用 60s 父 ctx，单条 10s 超时 | 排队尾部被取消即计失败 |
| G-07 | 退避为死代码 | `calculateRetryDelay` 定义但无调用方 | 失败即刻重排，无退避 |
| G-08 | 无死信与重放 | 无 `dead` 终态与重放入口 | 永久失败行无处置路径，重放需手工改库 |
| G-09 | 无幂等键 | 投递行 ID 随机 UUID | Outbox 重投/租约接管可产生重复外部副作用 |
| G-10 | 无频控 | publish 与 worker 均无配额判断 | 可被用于短信轰炸、邮件轰炸 |
| G-11 | `config` 中 secret 明文 | `mapper.go` 直接 `UnmarshalJSON(row.Config)`；`runtime_notification.go` 从 `password`/`app_secret`/`api_key` 读取 | SMTP 口令、公众号 secret、第三方 `api_key` 明文落库 |
| G-12 | Provider 审计字段为空 | `internal/app/notificationproviders/create.go` 传 `"", "", "", "", ""` | 无法定位操作人与来源 |
| G-13 | 投递接口 PII 明文 | `NotificationDTO.Recipient` 原样返回（`internal/app/notifications/dto.go`） | 管理员列表泄露邮箱/手机号 |
| G-14 | 绑定恒为已验证 | `UpsertChannelBinding` 写 `Verified: true` | 可将消息投递到他人 openid/UserID |
| G-15 | 无指标与 SLO | 无通知维度埋点；`slo.yaml` 无通知 SLI | 投递质量不可观测，无法判断大面积失败 |
| G-16 | 无保留期分组 | `lifecycle.yaml` 未登记投递台账与尝试明细 | 台账无界增长，含 PII 的历史行长期留存 |
| G-17 | 短信/邮件 provider 行与目录行语义混用 | `provider_id` 非空外键 + `on_delete: CASCADE` | 删除 Provider 会连带删除投递历史，破坏审计可追溯 |

## 3. 目标架构与统一发布契约

### 3.1 组件视图

```mermaid
flowchart TB
  subgraph Domains[业务域]
    AUTH[auth / users / tickets / idv / risk]
    AI[ai-gateway / metering]
    ADMIN[管理面广播]
  end

  subgraph Notify[通知上下文]
    PUB[NotificationPublisher<br/>统一发布端口]
    RES[Recipient Resolver<br/>收件人与绑定]
    POL[Channel Policy Resolver<br/>事件键 → 渠道计划]
    TPL[Template Renderer<br/>locale + 变量 + 转义]
    ENQ[Delivery Enqueuer<br/>幂等键 + 频控]
    WRK[Delivery Worker<br/>claim + lease + backoff]
    PRV[Provider Resolver<br/>优先级 + 健康 + 权重]
  end

  subgraph Infra[平台]
    DB[(notification_deliveries<br/>attempts / policies / templates)]
    RDS[(Redis 频控计数)]
    CRY[crypto 字段加密]
    OUT[Outbox 投递内核]
  end

  subgraph Ext[外部渠道]
    SMTP[SMTP]
    SMS[SMS 网关]
    WX[微信 / 企业微信 / 钉钉 / 飞书 / QQ]
  end

  AUTH --> PUB
  AI --> PUB
  ADMIN --> PUB
  PUB --> RES --> POL --> TPL --> ENQ --> DB
  ENQ --> RDS
  WRK --> PRV
  PRV --> CRY
  WRK --> SMTP
  WRK --> SMS
  WRK --> WX
  WRK --> DB
  OUT -.复用领取语义.-> WRK
```

图中的关键关系：业务域只与 `NotificationPublisher` 交互；`Channel Policy Resolver` 是唯一决定“走哪些渠道、什么顺序”的组件；`Delivery Enqueuer` 是唯一写投递台账的组件；`Delivery Worker` 只做领取与投递，不做业务判断。Outbox 内核以“语义复用”方式提供领取模型，**不**作为通知的承载表（理由见 ADR-045）。

### 3.2 发布契约

统一端口的方法语义（签名以代码实现为准，此处只固定契约含义）：

| 方法 | 输入 | 输出 | 语义 |
|---|---|---|---|
| `Publish` | `event_key`、`organization_id`、`recipient`（用户、角色、受众）、`variables`、`occurred_at`、`source`、`idempotency_key` | `request_id`、`enqueued[]`、`suppressed[]` | 幂等创建一次通知事实并按策略扇出；不阻塞在外部渠道上 |
| `Preview` | 同上 + `locale` 覆盖 | 渲染后的标题/正文/渠道计划 | 管理面模板预览与测试发送使用，不写台账 |
| `Replay` | `delivery_id` 列表 + 操作原因 | 重放结果 | 仅对 `dead`/`failed` 生效，复用原幂等键 |

约束：

1. **业务域不得传已渲染文案。** 迁移期允许 `title`/`content` 作为兼容字段，但必须在 `render_source` 上标记为 `legacy`，并计入收敛指标。
2. **`event_key` 必须已登记。** 未登记的键直接拒绝（422），避免“写了但没人知道该发什么”的静默漏发；登记口径见 `contracts/registries/notification-events.yaml`。
3. **同事务写入。** 收件箱行、投递台账行、审计记录与（如适用）Outbox 事件在同一事务内提交；任一失败整体回滚。这延续 `EmbedAuditOutboxPlain` 的既有约定。
4. **不阻塞。** `Publish` 不得同步调用任何外部 Provider；所有外部副作用由 worker 承担。

### 3.3 关键时序

```mermaid
sequenceDiagram
  participant D as 业务用例
  participant P as Publisher
  participant R as RecipientResolver
  participant C as PolicyResolver
  participant T as TemplateRenderer
  participant E as DeliveryEnqueuer
  participant W as Worker
  participant X as Provider

  D->>P: Publish(event_key, user, variables)
  P->>R: 解析收件人地址与已验证绑定
  R-->>P: email / phone / openid / userid
  P->>C: 解析渠道计划（默认→租户→偏好→运行时）
  C-->>P: [inapp, email, sms] + 必达标记
  P->>T: 按 locale 渲染每个渠道文案
  T-->>P: subject/body + 变量快照
  P->>E: 写台账（幂等键唯一）+ 频控扣减
  E-->>D: request_id + 已入队渠道
  W->>W: SKIP LOCKED 领取 + 租约
  W->>X: 投递（透传幂等键）
  X-->>W: 同步回执 / 超时
  W->>W: MarkSent / MarkRetry(available_at) / MarkDead
```

失败路径的语义要点：`RecipientResolver` 解析不到某渠道地址时该渠道整体跳过并记 `skipped_no_recipient`，不影响其他渠道；`TemplateRenderer` 渲染失败是**入队前**失败，`Publish` 返回错误且不写台账（避免产生永远发不出的行）；`Provider Resolver` 在投递时解析，Provider 全部不可用则按 §4.4 降级。

## 4. 渠道策略模型

### 4.1 四层合成

渠道计划由四层按固定顺序合成，后层只能**收窄或重排**前层，不能凭空增加渠道：

```mermaid
flowchart LR
  L1[L1 平台默认<br/>notification-events.yaml] --> L2[L2 租户覆盖<br/>notification_channel_policies]
  L2 --> L3[L3 用户偏好/退订<br/>preferences + suppressions]
  L3 --> L4[L4 运行时<br/>Provider 健康/配额/频控]
  L4 --> PLAN[最终渠道计划]
```

| 层 | 权威来源 | 可表达 | 不可表达 |
|---|---|---|---|
| L1 平台默认 | `notification-events.yaml` 的 `default_channels`（**升级为有序语义**） | 默认渠道与顺序、必达类别、默认模板键 | 租户特定 Provider |
| L2 租户覆盖 | `notification_channel_policies`（提案表） | 增删渠道、改顺序、设权重、指定 Provider 组、必达补充 | 关闭平台强制必达项 |
| L3 用户偏好 | `notification_preferences` + `notification_suppressions` | 按事件/分类关闭某渠道、退订、静默时段 | 关闭必达类别 |
| L4 运行时 | Provider 健康、租户配额、频控计数 | 剔除不可用渠道、触发降级 | 改变顺序语义以外的政策 |

**顺序语义的变更**：`notification-events.yaml` 当前的 `default_channels` 写作 `[inapp, email]`，注册表自述“记录产品默认意图，不是投递开关”。目标设计把它升级为**有序优先序列**：列表顺序即首选顺序，`inapp` 永远隐式存在且不参与外部降级。该语义升级属于契约变更，需要同步注册表正文与门禁脚本，见 §18 变更清单。

### 4.2 事件键与分类

事件键沿用 `events.yaml` 已登记的点分命名（`auth.password.changed`、`tickets.created`、`ai.quota.exceeded` 等），并增加两个属主概念：

- **必达类别（mandatory）**：安全告警、凭据变更、配额耗尽的付费方通知、审计类告知。必达项跳过 L3 的用户退订，但不跳过 L4 的频控与去重。
- **降级可用（fallback_eligible）**：声明该事件在首选渠道终态失败后是否允许切换到下一渠道。安全类事件默认允许降级到短信（成本换可达），业务类默认只降级到站内信。

### 4.3 用户偏好与退订

现有 `notification_preferences` 的粒度是 `(user, category, channel)`。目标粒度扩展为三层，保持向后兼容：

| 粒度 | 语义 | 兼容处理 |
|---|---|---|
| `(category, channel)` | 现有行为，分类级开关 | 保持 `notification_preferences` 原样（其唯一键是普通 UNIQUE 约束，生成器不支持就地改定义） |
| `(event_type, channel)` | 事件级覆盖，优先级高于分类级 | 新增表 `notification_event_preferences`，缺失时回落到分类级 |
| `(channel)` 全局退订 | 退订该渠道全部非必达消息 | 新增 `notification_suppressions` 行表达 |

退订来源必须区分：**用户自主退订**、**渠道侧反馈**（邮件硬退信、投诉、短信上行退订）、**管理员封禁**。渠道侧反馈进入抑制表并带 `reason` 与 `expires_at`，且不可被用户偏好覆盖（否则会持续向已投诉地址发信，损害发信域声誉）。

### 4.4 失败降级

降级分两个层次，必须区分清楚：

**渠道内降级（首选）**：同一逻辑渠道有多个 Provider 时，按 `priority` 升序、同优先级内按 `weight` 加权随机选择，跳过 `unhealthy` 与已熔断项。这是**同一渠道**的故障切换，不影响用户可见的渠道数量。

**跨渠道降级（受控）**：某渠道在耗尽重试后进入 `dead`，且事件声明 `fallback_eligible`，则按渠道顺序尝试下一渠道。约束：

1. 降级只在**终态失败**后发生，不在单次失败后立即发生（避免瞬时抖动造成双发）。
2. 降级产生**新的投递行**，带 `fallback_of` 指向原行，共享同一幂等键前缀与事件 ID，便于审计串联。
3. 站内信是兜底终点：任何外部渠道全部失败时，站内信仍应成功（除非收件箱写入本身失败，那是事务级故障）。
4. 降级不得绕过频控与抑制表。

## 5. 模板、本地化与渲染

### 5.1 模板实体与版本

模板是独立实体，键为 `(organization_id | null, event_type, channel, locale)`，每个键下有多版本行。平台默认模板 `organization_id` 为空，租户可覆盖为自有模板；解析顺序为“租户已发布版本 → 平台已发布版本 → 兼容回退”。

状态机：

```mermaid
stateDiagram-v2
  [*] --> draft
  draft --> in_review: 提交审校
  in_review --> draft: 退回修改
  in_review --> published: 审校通过并发布
  published --> retired: 下线（保留历史引用）
  retired --> [*]
```

不变量：

1. 同一 `(org, event_type, channel, locale)` 最多一个 `published` 版本（部分唯一索引）。
2. `published` 版本不可原地修改；修改必须产生新版本，符合“文案变更可审计可回滚”。
3. 已产生投递行的模板版本进入 `retired` 后仍可读取渲染快照，保证历史投递可解释。
4. 变量集合在发布时固化到版本行（变量名、类型、是否必填、示例），运行期按此校验；调用方多传的变量被忽略，少传必填变量则渲染失败。

### 5.2 本地化解析

locale 解析链（首个命中即用）：请求显式指定（管理面预览/测试发送）→ 用户资料 `language` → 组织 `organization_settings.languages` 的首项 → `zh-CN`。语言值必须是平台 14 个受支持 locale 之一（`internal/platform/i18n` 的 `IsSupportedLanguage`），非法值不报错而是沿链回落，并在指标上记录 `locale_fallback`。

回退规则：`zh-TW` 缺模板时回退 `zh-CN` 而非 `en`（同文字系统优先）；其余语言缺模板回退 `en`；再缺则回退平台默认模板的 `zh-CN`。每次回退都记录 `template_locale_resolved` 与实际使用的 `template_version`，使“多语言看似生效但实际全是英文”这类问题可被观测发现。

### 5.3 渲染与转义

渲染分渠道语义，不做“一份 markdown 到处发”：

| 渠道 | 标题 | 正文 | 转义与约束 |
|---|---|---|---|
| inapp | 必填，长度上限 | 允许受限 markdown 子集 | 禁用原始 HTML 与脚本；链接只允许白名单 scheme |
| email | 主题必填 | 纯文本 + HTML 双版本 | HTML 变量按上下文转义；禁止用户变量进入 `<style>`/属性事件 |
| sms | 无标题 | 纯文本，按计费长度截断 | 变量仅纯文本；超长截断并告警，不静默丢字段 |
| wechat_official | 模板消息字段映射 | 平台模板字段（`first/keywordN/remark`） | 字段值长度受平台限制，超限预校验 |
| wecom_app / dingtalk / feishu / qq | 卡片标题 | markdown 子集 | 同上，且不得注入 @所有人 |

**安全链接**：链接不再是调用方传入的裸 URL，而是由模板声明 `link_pattern`（相对路径或受信基址下的路径模板），渲染时拼接受信基址并按需附加短期 token（登录态一次性票据）。渲染器必须拒绝绝对外部 URL、`javascript:`、`data:` 与开放重定向参数。

### 5.4 兼容回退

在模板尚未覆盖全部事件/渠道/locale 之前，允许回退到调用方传入的标题正文，前提是：

1. 回退只发生在“无 `published` 模板”的情况，**不**发生在渲染错误或校验失败时（后者必须显式失败，避免把错误文案发出去）。
2. 回退行在台账上标记 `render_source=legacy`，并进入收敛指标。
3. 当某 `event_type` 的 `legacy` 占比连续为零后，才允许在后续版本移除该事件的兼容字段。

## 6. Provider 能力矩阵与凭据分区

### 6.1 渠道 × Provider 能力矩阵

`[代码事实]` 适配器已存在于 `internal/infra/notification/`，工厂注册见 `internal/bootstrap/runtime_notification.go`。矩阵用于表达“同一渠道的不同实现能做什么”，避免产品承诺超出适配器能力。

| 渠道 | 已注册 Provider 类型 | 收件人寻址 | 模板形态 | 同步回执 | 异步回执 | 已知约束 |
|---|---|---|---|---|---|---|
| inapp | 内置（收件箱） | user_id | 平台模板全权控制 | 事务内确定 | 不需要 | 已读/删除为用户侧状态 |
| email | `email`（共享 SMTP 或记录级 SMTP） | email 地址 | 主题 + 正文（文本/HTML） | SMTP 接受/拒绝 | 退信/投诉需外部回调或轮询 | 记录级配置优先，缺项回落部署级 |
| sms | `sms`（共享或记录级） | E.164 手机号 | 供应商模板码 + 变量 | 供应商返回 message id | 部分供应商支持状态回调 | 模板需在供应商侧预审核 |
| wechat_official | `wechat_official` | openid | 公众号模板消息字段 | access_token + 发送返回 errcode | 不提供逐条送达回执 | 需公众号模板审核；有群发/客服消息窗口限制 |
| wecom_app | `wecom_app` | 企业微信 UserID | 应用消息（文本/markdown/卡片） | errcode | 不提供逐条回执 | 需可信 IP 与 agentid；离职成员发送失败 |
| dingtalk | `dingtalk`（群机器人）/ 工作通知 | webhook 或 userid | markdown/卡片 | HTTP 状态 + errcode | 不提供 | 群机器人需加签；工作通知需应用权限 |
| lark（飞书） | `lark` | webhook 或 open_id | 富文本卡片 | HTTP 状态 + code | 不提供 | 自定义机器人有频次限制 |
| qq | 未注册专用适配器 | openid / 群号 | 纯文本/卡片 | 视接入形态 | 视接入形态 | `[待确认]` 见 §19.2-Q11 |
| 其他（slack/telegram 等） | 已注册 | webhook/token | 文本 | HTTP 状态 | 不提供 | 主要为运维告警用途，非用户触达 |

矩阵的使用约束：**产品文案不得宣称矩阵之外的保证**。例如公众号不提供逐条送达回执，因此“已送达”只能表述为“已提交至平台”。

### 6.2 邮件与短信的一等设计

**邮件**：Provider 行承载 `host/port/from/username` 与非敏感参数，口令以 secret 引用存储（§6.4）。发送使用既有 `messaging.NewSMTPSender`，但需补齐：连接/超时复用 `platform/ssrf` 的出站策略、失败分类（永久 5xx 与临时 4xx 区分）、退信回执入口与抑制表联动。主题前缀与 Reply-To 由模板版本声明，不由代码常量决定。

**短信**：Provider 行承载 `access_key_id/sign_name/template_code` 与密钥引用。短信与邮件最大的差异是**模板由供应商侧审核**，因此平台模板与供应商模板码是两层映射：平台模板版本声明 `sms_provider_template_code`，渲染只填变量。频控必须按“手机号 × 日”“租户 × 日”“事件 × 收件人 × 窗口”三维生效，并与 `SEC-012` 的验证码发送限频共用计数设施，避免两条独立计数互相绕过。

### 6.3 Provider 选择与健康

Provider 选择在投递时进行（不是入队时），以保证入队后发生的健康变化能被感知：

1. 过滤：`is_enabled && health != unhealthy && 未熔断 && 租户配额未耗尽`。
2. 排序：`priority` 升序；同优先级按 `weight` 加权随机（权重为 0 视为不参与）。
3. 绑定：记录实际选中的 `provider_id` 与选择原因，写入投递行，便于事后解释“为什么走了这个通道”。
4. 熔断：连续失败达到阈值后进入 `open`，冷却期后单探针 `half_open`；熔断状态是运行时状态，不入模板/策略配置。

**Provider 健康不等于发送成功**：探测（如 SMTP 连接测试）成功不能作为“可送达”的证据，这一点与 Provider 测试连接的一般约束一致（`docs/design/infrastructure/platform.md` §8.1）。

### 6.4 凭据分区

当前 `notification_providers.config`（JSONB）承载了混合内容：既有 `corp_id`/`agent_id`/`host`/`port` 这类非敏感参数，也有 SMTP `password`、公众号 `app_secret`、第三方 `api_key`。目标设计把凭据与参数分开：

| 分区 | 载体 | 允许内容 | 读取投影 |
|---|---|---|---|
| 非敏感参数 | `config` JSONB | host、port、from、corp_id、agent_id、app_id、template_code、sign_name、region | 原样返回 |
| 单一主 secret | `access_token`（已信封加密，AAD 绑定 `table/column/id`） | SMTP 口令、应用 secret、机器人 token | `accessTokenSet` + `accessTokenMasked` |
| 多 secret | `notification_provider_secrets`（独立密钥行，DBD-008 §4.8） | 需要同时保存多个密钥的 Provider | 每项 `xxxSet` + `xxxMasked` |

`[目标设计]` 密钥载体已由数据库评审从“`config_secret_refs` JSONB”改判为独立子表：单列 JSONB 装多个密文不满足 `DefaultEncryptedColumns` 的“一列一个信封”轮换假设，且并发改多键存在 JSONB 读改写竞争。回填顺序（先写新载体 → 独立事务校验可解 → 再清明文）见 DBD-008 §8-Q11。

迁移约束：`Push MFA` 从同一 `config` 读取 `clientSecret`/`clientSecret2`（见 `internal/app/notificationproviders/mapper.go` 注释），凭据分区改造**不得**改变该读取契约，否则会破坏推送 MFA。分期做法是先“读兼容双形态、写只写新形态”，再在下一版本收敛读取路径。

## 7. 投递可靠性：领取、租约、退避、死信、重放、幂等

### 7.1 领取与租约

投递台账的领取沿用 Outbox 已验证的 SQL 形态（`internal/infra/postgres/outbox/sql.go` 的 `sqlLockBatch`），但**不沿用单个 `OR` 条件**：定稿要求两段式领取（先 `pending`/`retry_wait`，再过期 `processing`），使两段各自命中部分索引 `(status, available_at) WHERE status IN (...)`（DBD-008 §4.5，实测 5 万行时该索引 96 kB）。

```sql
WITH picked AS (
    SELECT id FROM notification_deliveries
    WHERE status IN ('pending','retry_wait') AND available_at <= now()
    ORDER BY available_at, created_at
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)
UPDATE notification_deliveries
SET status = 'processing', locked_by = $2, locked_at = now(),
    lease_expires_at = now() + ($3 * interval '1 second'),
    revision = revision + 1
WHERE id IN (SELECT id FROM picked)
RETURNING ...;
```

过期租约回收是同一形态的第二条语句（`status = 'processing' AND lease_expires_at < now()`），不与上一条合并。

不变量：

1. **租约 TTL > 单项超时 × 批次大小**。Outbox 已在 `NewWorker` 中固化该约束（`internal/platform/outbox/worker.go`），通知 worker 必须采用同一裁决，否则串行投递未完成租约即过期，行被第二副本重复领取。
2. **确认必须带 fencing**：`WHERE id = $1 AND locked_by = $2 AND revision = $3 AND status = 'processing'`，并校验影响行数为 1。丢失租约的旧持有者不得把行标记为成功。实测该语句在 `locked_by` 不匹配时影响 0 行且**不报错**，因此“影响行数 = 1”必须作为成功判据，不能只看无错误。
3. **进程内并发上限**：单副本可并发投递，但总并发受 `max_inflight` 限制，避免单副本打满外部渠道配额。

### 7.2 批次与超时解耦

现有 `processPendingNotifications` 用 60s 父 ctx 覆盖整批，是 G-06 的根因。目标结构：

- 每轮的“领取 + 逐条投递”受**轮次预算**约束，但轮次预算只用于决定“本轮是否继续领取”，**不**作为单条投递的取消源。
- 单条投递使用独立 `context.WithTimeout(item_timeout)`，其父是进程生命周期 ctx，不是轮次 ctx。
- 未被本轮处理的已领取行若因进程退出而残留，由租约过期回收，而不是计一次失败。

### 7.3 退避

`available_at = now() + min(base × 2^(attempt-1), cap) × (1 ± jitter)`。参数固化到注册表而非散落常量（对齐 `outbox.yaml` 的 `backoff_strategy` 表达方式）。分类差异：

| 失败类型 | 处置 |
|---|---|
| 永久失败（地址非法、模板被拒、账号不存在、渠道侧明确拒绝） | 不重试，直接 `failed`/`dead`，并（邮件）写抑制表 |
| 临时失败（超时、5xx、限流 429） | 按退避重试 |
| 结果未知（请求已发出但未收到响应） | 记 `unknown`，**不立刻重发**；由对账任务按 Provider 能力查询，无法查询时按“最多一次补偿”策略处理 |

### 7.4 死信与重放

终态 `dead` 需保留：原载荷快照、最后一次错误（脱敏后）、尝试明细、模板版本、事件 ID。处置：

- 管理面可查看、可按条件筛选、可单条或批量重放；重放必须填写原因，写审计。
- 重放生成**同一幂等键**的重试，命中唯一约束时提升既有行状态而不是插入新行。
- 死信行按保留策略长期保留（长于普通台账），满足事后追溯与合规要求。

### 7.5 幂等

三层幂等缺一不可：

| 层 | 键 | 作用 |
|---|---|---|
| 请求级 | `(organization_id, idempotency_key)` on `notification_events` | 同一业务动作重复提交不产生第二条通知事实 |
| 投递级 | `(organization_id, idempotency_key)` on `notification_deliveries`（`hash(event_id, user_id|recipient_hash, channel)`）唯一 | Outbox 重投、worker 接管、人工重放不产生第二次外部副作用 |
| 消费级 | Provider 侧 message id | 对账与去重（外部回调时） |

`[目标设计]` 请求级幂等必须有承载行：`notification_events` 是“一次发布 = 一条事实”的表，投递行通过 `event_id` 挂在它下面（DBD-008 §4.1）。原设计只把 `event_id` 当裸 UUID，请求级判重无处落地。

`user_notifications` 已有 `ExistsBySource` 作为事件级判重，保留并统一到同一套键派生规则，避免“收件箱去重了但外部渠道双发”。

## 8. 频控与必达类别

### 8.1 频控维度

| 维度 | 示例阈值口径 | 触发结果 |
|---|---|---|
| 收件人 × 渠道 × 日 | 单用户单日短信条数 | 超限后该渠道 `suppressed_rate_limited` |
| 租户 × 渠道 × 日 | 租户短信预算 | 超限后降级到站内信 + 告警 |
| 事件 × 收件人 × 窗口 | 同事件去重窗口（如 10 分钟） | 窗口内重复事件合并 |
| 收件人 × 事件类别 × 窗口 | 防轰炸（锁定通知、失败通知） | 合并为摘要 |

阈值不写在本文，进入 `contracts/registries/limits.yaml` 的新增分组。

### 8.2 必达类别的边界

必达不意味着“无限量”。即使安全事件也必须经过：事件级去重窗口、收件人级日上限（防攻击者用失败登录把受害者淹没）、渠道可用性判断。`auth.login.failed` 的现有实现已经体现这一取向：只在触发锁定时通知，而不是每次失败都通知（见 `notification-events.yaml` 注释）。

依赖不可用时的处置方向：频控计数（Redis）不可用时，**必达类别继续投递**（安全告警不能因为计数设施故障而静默），非必达类别降级为仅站内信，并记录降级指标与告警。该取向改变安全默认值，需产品与安全负责人确认，登记为 §19.2-Q10。

## 9. 状态回执与状态机

### 9.1 投递状态机

```mermaid
stateDiagram-v2
  [*] --> pending
  pending --> processing: 领取 + 租约
  processing --> sent: Provider 接受
  processing --> retry_wait: 临时失败
  retry_wait --> pending: available_at 到期
  processing --> unknown: 结果未知
  unknown --> sent: 对账确认已送达
  unknown --> failed: 对账确认未送达或超时
  processing --> failed: 永久失败
  failed --> dead: 重试耗尽或人工判定
  processing --> suppressed: 频控/抑制/偏好
  sent --> [*]
  dead --> [*]
  suppressed --> [*]
```

`processing` 是**租约持有态**，不是终态；进程崩溃后由租约回收置回 `pending`，`attempts` 不因崩溃递增（崩溃不是失败）。

### 9.2 回执来源

1. **同步回执**：Provider 响应中的状态码、errcode、message id。所有渠道都必须记录 message id（有则记），这是 N-R06 的具体落地。
2. **异步回执**：短信状态报告与邮件退信/投诉通过独立回调端点或轮询任务进入，回调需签名校验、时间窗与幂等；回调只更新台账状态，不重建业务事实。
3. **对账**：对 `unknown` 与长期 `processing` 行定期对账，只有对账才能把 `unknown` 收口。

### 9.3 用户可见状态

站内信是唯一用户可读的渠道；外部渠道状态对用户呈现为“已发送到邮箱/短信/微信”的粗粒度提示，且**不得**把“已提交给渠道”表述为“已送达”。管理面需要更细的投递台账视图（状态、尝试次数、Provider、错误分类）。

## 10. 第三方 IM 渠道与绑定验证

### 10.1 渠道能力与绑定键

| 渠道 | 绑定键 | 额外标识 | 绑定发起方 | 验证方式 | 解绑影响 |
|---|---|---|---|---|---|
| 微信（公众号模板消息） | `openid` | `unionid`（跨应用识别） | 用户在公众号内授权（OAuth 网页授权/扫码） | 一次性 `state` + 授权回调换取 openid | 立即停止模板消息 |
| 企业微信（应用消息） | `userid` | `corp_id` + `agent_id` 上下文 | 用户在企业微信内确认，或管理员按成员映射 | 校验码回填或 OAuth 身份确认 | 立即停止应用消息 |
| 钉钉（工作通知） | `userid` | `unionid`（可选） | 扫码登录或应用内授权 | 一次性 `state` + 身份断言 | 立即停止工作通知 |
| 飞书（应用消息） | `open_id` | `union_id`（可选） | 应用内授权 | 一次性 `state` + 身份断言 | 立即停止应用消息 |
| QQ（机器人/公众号） | `openid` 或 `uin`（视接入形态） | 群号（如适用） | 频道授权 | `[待确认]` 依接入形态确定 | 立即停止该渠道 |

关键约束：**绑定键必须与租户绑定**。同一自然人可能在多个租户各有独立身份；`(organization_id, channel, external_id)` 唯一，而非 `(channel, external_id)` 全局唯一。跨租户查询绑定必须 404，不泄露“该 openid 是否存在于其他租户”。

### 10.2 两段式绑定流程

```mermaid
sequenceDiagram
  participant U as 用户
  participant API as 通知绑定 API
  participant CH as 外部渠道
  participant DB as notification_channel_bindings

  U->>API: 发起绑定(channel)
  API->>DB: 写 pending 行 + verification_token_hash + expires_at
  API-->>U: 返回授权 URL（含一次性 state）
  U->>CH: 在渠道内授权/确认
  CH-->>API: 回调(state, 临时凭证)
  API->>API: 校验 state 单次、未过期、绑定归属
  API->>CH: 换取 openid/userid
  API->>DB: 置 verified + verified_at + external_id + unionid
  API-->>U: 绑定成功（返回脱敏 external_id）
```

不变量：

1. `verified` 只能由验证成功路径写入。客户端提交的 `verified` 一律忽略（当前实现反向：无条件写 `true`，见 G-14）。
2. 校验 token 只存哈希，单次消费，有效期短；过期行可重新发起，但不得复用旧 token。
3. 一个用户同一渠道可以有多个绑定（如两个公众号），但**投递只用最近验证成功且未撤销的一个**，选择规则写入策略并在台账记录实际使用的绑定 ID。
4. 解绑立即生效于后续投递；已经在投递中的行不回溯取消（外部副作用不可撤），但不再新增。
5. 绑定变更（新增、验证、撤销）全部写审计，含 actor/ip/ua/request_id/trace_id。

### 10.3 存储与租户隔离

`notification_channel_bindings` 现有列 `(organization_id, user_id, channel, external_id, verified)`，目标扩展（数据库评审定稿，DBD-008 §4.9）：`bind_status`（`pending/verified/expired/revoked`）、`verified_at`、`verification_token_hash`、`verification_expires_at`、`external_id_type`、`union_id`、`last_used_at`，并新增“已验证外部身份在租户内唯一”的部分唯一约束 `(organization_id, channel, external_id) WHERE bind_status='verified'`。RLS 沿用现有启用状态；MySQL 无 RLS，仓储必须显式带 `organization_id` 与 `user_id` 谓词。`verification_expires_at` 会使该表命中 `lifecycle.yaml` 的 expires_at 覆盖类，必须同时补生命周期条目。

### 10.4 不可用时的降级

IM 渠道不可用（未绑定、绑定过期、Provider 未配置、平台侧限流、成员离职）时：

1. 该渠道不进入最终渠道计划（入队前剔除），不产生失败行——这是“不可用”而非“投递失败”，两者在指标上必须分开。
2. 事件若为必达，按 §4.4 走跨渠道降级到站内信/短信/邮件。
3. 用户侧提示：站内信正文不因渠道不可用而改变，但通知中心可展示“该消息也已尝试发送到微信”的弱提示（可选，二期）。

## 11. 站内信与消息旁路收敛

### 11.1 站内信是一等渠道

站内信不是“没有外部渠道时的兜底”，而是唯一**必定落库**的渠道：只要收件人是本平台用户，投递计划中必然包含 `inapp`，且其成功由事务保证。这与 `docs/design/infrastructure/platform.md` §8.2 对“站内信写入成功不代表邮件/短信已送达”的要求一致。

### 11.2 旁路收敛

`[代码事实]` `/api/v1/messages/email`、`/messages/sms`、`/messages/notification`（`internal/transport/http/api/v1/messages/routes.go`）当前同步调用工厂：不写投递台账、不带组织作用域、不写审计、不脱敏。收敛路径：

| 阶段 | 行为 |
|---|---|
| 一期 | 保留路由与权限点；内部改为 `Publish` 委托，强制解析可信租户，写台账与审计；响应保持兼容；OpenAPI 标记 deprecated |
| 二期 | 若确认无外部消费方，下线该组路由并同步删除权限点（删除 API 属破坏性变更，须单独批准） |

管理员直发（`POST /api/v1/notifications`）同样收敛到统一契约，但保留“指定 Provider”作为显式运维能力，且要求额外权限与审计说明。

## 12. 授权、审计与 PII

### 12.1 授权

| 能力 | 权限点（提案） | 说明 |
|---|---|---|
| 投递台账读/重放 | `notifications:read` / `notifications:write`（沿用并明确重放归 write） | 重放是高风险操作，需审计与原因 |
| 模板管理 | `notification-templates:read` / `notification-templates:write` | 发布动作单独校验（`*:write` + 状态机） |
| 渠道策略 | `notification-policies:read` / `notification-policies:write` | 租户覆盖属组织配置 |
| 个人偏好/绑定 | 会话主体（`public` 路由 + 自有作用域） | 沿用现有 `/me/*` 设计，不挂管理权限 |
| 测试发送 | `notifications:write` + 频控 + 显式目标 | 必须限副作用、限目标、留审计 |

所有租户来源必须走 `TrustedOrganizationID` 或 tenantctx；请求体中的 `organizationId` 不作为授权依据。

### 12.2 审计

Provider CRUD 的审计字段当前为空（G-12），属于“写了审计但不可用”。目标要求：

1. 管理面写操作（Provider、模板、策略、重放、测试发送）必须写 `records` 与同事务 Outbox，且 `actor/ip/ua/request_id/trace_id` 从请求上下文提取，不传空。
2. 投递侧的关键事件（死信、熔断、批量抑制、降级触发）写审计或运维事件，但**不逐条**写成功投递（量级不可接受）；逐条事实由台账与尝试明细承载。
3. 审计载荷不含收件人原值、正文、链接 token；只含脱敏目标、渠道、状态、错误分类、模板版本。

### 12.3 PII 与脱敏

| 数据 | 存储 | 读取 | 日志 |
|---|---|---|---|
| 邮箱/手机号 | 台账与尝试明细保留原值（投递必需） | 管理面返回掩码（`MaskRecipient`），详情页按需单独权限才给原值 | 掩码 |
| openid/userid/unionid | 绑定表原值 | 掩码（保留首尾各 2 字符） | 掩码 |
| 正文与变量 | 台账存快照（排查必需） | 管理面按权限与保留期 | 不记正文，只记模板版本与变量键名 |
| 链接 token | 不存储明文 | 不可回读 | 不记录 |

现存的 `NotificationDTO.Recipient` 原样返回（G-13）必须修正为 `recipientMasked` + `recipientSet` 形态，与 Provider 的 `AccessTokenSet/Masked` 约定一致。

## 13. 可观测性与 SLO

### 13.1 指标

| 指标 | 类型 | 标签（低基数） | 用途 |
|---|---|---|---|
| `notification_publish_total` | counter | event_category、result | 发布成功率与幂等命中率 |
| `notification_delivery_total` | counter | channel、status | 各渠道结果分布 |
| `notification_delivery_latency_seconds` | histogram | channel | 入队到首次尝试的时延 |
| `notification_queue_depth` | gauge | channel、status | 积压（尤其 `pending` 与 `dead`） |
| `notification_lease_reclaimed_total` | counter | channel | 租约回收频次，反映副本不稳定性 |
| `notification_dead_letter_total` | counter | channel、error_class | 死信速率 |
| `notification_suppressed_total` | counter | reason | 频控/抑制/偏好剔除 |
| `notification_locale_fallback_total` | counter | from_locale、to_locale | 多语言真实覆盖度 |
| `notification_render_source_total` | counter | source（template/legacy） | 收敛进度 |

标签禁止携带 organization_id、user_id、收件人、模板正文，避免高基数与敏感泄漏。

### 13.2 SLO

| SLI | 口径 | 说明 |
|---|---|---|
| 必达类别投递成功率 | 必达事件中最终 `sent` 的比例 | 分母排除 `suppressed` 与用户显式退订 |
| 站内信可得性 | 收件箱写入成功 / 发布请求数 | 事务级，接近 100% |
| 首尝试时延 P95 | 入队到首次投递尝试 | 分渠道定义目标 |
| 死信速率 | 单位时间新增死信 / 投递总量 | 超阈值告警 |

阈值进入 `contracts/registries/slo.yaml`，不在本文写死。`[2026-12-24 勘误，as-of 677789b2]` 本节表格所列指标**并非均未实现**：`internal/app/notifications/metrics.go` 已注册 11 个通知指标族（发布、投递计数/时延、队列深度、租约回收、死信、抑制、locale 回退、渲染来源、unknown 对账、配额降级），代码事实与指标名以 [ADR-045](../../adr/ADR-045-notification-channel-orchestration.md) 1.1.0 勘误表和本文 §23 为准；仍缺的是 `contracts/registries/slo.yaml` 的通知 SLI/SLO 分组与阈值，以及多副本/故障注入下的指标实测，SLO 治理落地前不得宣称 SLA 已监控。

## 14. 数据保留与生命周期

| 数据 | 保留 | 依据 |
|---|---|---|
| 收件箱消息 | 沿用现有软删除 + 365 天运营保留（`lifecycle.yaml` 的 `soft_delete_operational`） | 用户可见历史 |
| 投递台账（终态 `sent`） | 短保留（建议 90 天） | 排障为主，含 PII，不宜长存 |
| 投递尝试明细 | 更短（建议 30 天） | 排障与质量分析 |
| 死信 | 长保留（建议 ≥ 365 天） | 审计与追责需要 |
| 模板版本 | 长期（含 retired） | 历史投递可解释性 |
| 绑定记录 | 跟随用户生命周期，撤销后保留墓碑字段 | 防重放与合规 |
| 抑制表 | 跟随渠道声誉需要（邮件投诉长期） | 发信域声誉 |

清理必须分批、有 LIMIT、幂等、可续跑，且在执行前检查法律保全与未处置死信（对齐 `docs/design/infrastructure/platform.md` §10）。天数已由数据库评审定稿为 90/30/≥365（DBD-008 §8-Q7），并须登记 `lifecycle.yaml` 的四个新增分组；清理顺序为“尝试 → 台账 → 事件”，`deliveries.event_id` 的 `RESTRICT` 外键会阻止在有死信时误删事件行。合规最短保留期仍属待确认项，登记 §19.2-Q15。

## 15. 分期边界、迁移与兼容策略

### 15.1 一期范围

**目标**：站内信 + 邮件 + 短信三个渠道做到“可配置、可解释、可重试、可观测”。

| 能力 | 一期边界 |
|---|---|
| 统一发布契约 | 新增 `NotificationPublisher`；auth/users/tickets/idv/risk/aigateway/metering 逐步迁入；`/messages/*` 委托化 |
| 渠道策略 | L1 有序 `default_channels` + L2 租户覆盖表 + L3 现有偏好；必达类别标记 |
| 模板 | 模板实体 + 版本 + 发布状态 + `inapp/email/sms` 渲染；locale 解析链；兼容回退 |
| Provider | 优先级/权重/健康；config 凭据分区（读兼容、写新形态） |
| 投递 | 台账扩展 claim/lease/backoff/dead/replay/幂等键；批次超时解耦；频控三维修正 |
| 安全 | Provider 审计字段补齐；台账 PII 掩码；模板变量转义与受信链接 |
| 可观测 | §13.1 指标 + 基础告警；SLO 分组登记 |
| 保留 | 台账/尝试/死信分组进入 `lifecycle.yaml` |

### 15.2 二期范围

**目标**：第三方 IM 渠道成为可交付渠道，绑定具备真实验证语义。

| 能力 | 二期边界 |
|---|---|
| IM 渠道 | 公众号模板消息、企业微信应用消息、钉钉、飞书、QQ（按 §10.1 能力矩阵逐条交付，未验证项保持 pending） |
| 绑定 | 两段式绑定 + 校验 token + 撤销 + `union_id` 关联；`verified` 由验证写入 |
| 降级 | IM 不可用时的跨渠道降级与用户提示 |
| 回执 | 短信状态报告、邮件退信/投诉的异步回执入口与抑制联动 |
| 管理面 | 模板中心、策略配置、投递台账与死信重放页面 |
| 下线 | `/messages/*` 视消费方情况收敛（破坏性变更需单独批准） |

### 15.3 迁移策略

**结构**：只做加法。新增列可空或带默认值；新增表独立。**台账不扩展旧表**：数据库评审定稿为新建 `notification_deliveries`，`notifications` 在原位冻结为遗留表（`provider_id NOT NULL` + `ON DELETE CASCADE` 与目标语义相反，且明文 `recipient` 的加密回填必须在应用侧一次性重写），最终删除需单独批准。所有 DDL 走 `contracts/schema/*.yaml` → 生成器 → 迁移链，定稿设计见 [通知数据模型](../../database/notification-model-proposal.md)，**已通过数据库评审**。

**数据回填**：

1. 模板回填：从 `notification-events.yaml` 的 `title_template`/`content_template` 生成平台默认模板的 `draft` 版本，由责任人审校后发布；不回填 `published`，避免未经审校的文案直接上线。
2. 台账回填：历史 `notifications` 行补 `available_at = created_at`、`attempts = retry_count`、`idempotency_key = hash(id)`（历史行无法重建真实事件键，用行 ID 派生保证唯一），使新 worker 能接管旧 pending 行。
3. 绑定回填：历史 `verified = true` 行**不**回填为 `verified`，改为 `bind_status = pending` 并标记 `needs_reverification`，避免把历史未经校验的声明继续当事实。

**兼容窗口**：

- 业务域可继续传 `title`/`content`，直到模板覆盖；以 `render_source` 指标驱动逐事件切换。
- 旧 `/messages/*` 客户端不受影响（响应结构不变）。
- Push MFA 的 `config` 读取路径保持不变。

### 15.4 兼容性风险

| 风险 | 缓解 |
|---|---|
| 旧代码写 `notifications` 行不含新列 | 新列必须可空或有默认值；旧写入路径在迁移期仍可运行 |
| 新旧 worker 并存 | **禁止**新旧 worker 同时消费；发布顺序为“先停旧 worker → 迁移 → 升级 → 启动新 worker” |
| 模板回退导致文案突然变化 | 回退只在无 published 模板时发生；发布前用 `Preview` 对比 |
| 绑定回填使部分用户暂时收不到 IM | 提前通知与渐进验证；站内信仍必达 |

## 16. 回滚方案

| 层面 | 回滚动作 | 约束与验证 |
|---|---|---|
| 应用 | 回退到上一镜像 | **必须先停新 worker**；旧 worker 不认识 `available_at`，会提前领取未来才该重试的行，造成提前重试 |
| 数据 | 新列保留不回删，新表保留 | 加列回滚不删列；旧版本代码忽略新列即可运行 |
| 策略 | 关掉租户覆盖，回到 `default_channels` | 覆盖表可置为 `disabled` 而不删除 |
| 模板 | 将新版本 `retired`，把上一版本重新 `published` | 版本不可变，回滚即改发布指针；需审计 |
| 凭据 | 保持“读兼容双形态” | 回滚后旧读路径仍能解密/读取 |
| 前端 | 回退静态资产 | 新页面在旧 API 下应显示明确不可用，而不是静默空列表 |

回滚验证清单：一条 pending 行在回滚后不被提前投递；一条 dead 行仍可被新版本重放；Push MFA 推送仍可用；模板回滚后 `Preview` 输出与回滚前一致。

## 17. 验收标准

验收条目全文在 [验收条件 §15](../../acceptance-criteria.md)，此处只给判定要点。所有条目当前均为**目标验收、未执行**。

| AC | 判定要点 |
|---|---|
| AC-NOTIF-001 | 同一事件在默认/租户覆盖/用户偏好/必达四层组合下产生确定的渠道计划与顺序；必达跳过退订但不跳过频控 |
| AC-NOTIF-002 | 模板按 locale 命中正确版本；未发布时回退但标记 `legacy`；变量缺失渲染失败而非发出错误文案 |
| AC-NOTIF-003 | 多副本并发领取零重复投递；重复 publish 命中幂等键；租约过期可回收且旧持有者无法确认 |
| AC-NOTIF-004 | 临时失败按退避重排；永久失败直接终态；耗尽进死信；死信重放复用幂等键且写审计 |
| AC-NOTIF-005 | 三维频控生效；Redis 不可用时必达继续、非必达降级；抑制表优先于用户偏好 |
| AC-NOTIF-006 | `config` 中 secret 不以明文落库；读接口只给 Set/Masked；轮换后旧密文可解 |
| AC-NOTIF-007 | 绑定未验证不投递；伪造 `verified` 被忽略；跨租户绑定 404；撤销立即生效 |
| AC-NOTIF-008 | 管理写操作审计含 actor/ip/ua/request_id/trace_id；台账接口不返回原值；指标与 SLO 有数据 |

## 18. 变更清单与追溯关系

### 18.1 文档变更

| 类型 | 文档 | 变更 |
|---|---|---|
| 新增 ADR | `docs/adr/ADR-045-notification-channel-orchestration.md` | 渠道编排、模板版本化、租约投递、绑验证四项决策 |
| 新增 DES | 本文（GL-IAM-DES-017） | 通知域详细设计 |
| 新增 DBD | `docs/database/notification-model-proposal.md`（GL-IAM-DBD-008） | 表结构定稿设计（数据库评审通过，含 Q1–Q12 裁定与 PostgreSQL 实测证据） |
| 更新 DES | `docs/design/README.md`（DES-001） | 文档地图与下游清单加入 DES-017 |
| 更新 DES | `docs/design/infrastructure/platform.md`（DES-007） | §8.2 增加符合性判定与本文的指针 |
| 更新 DES | `docs/design/frontend/console.md`（DES-009） | 模板中心、策略配置、台账与绑定验证页面合同 |
| 更新 ARC | ARC-003 / ARC-004 / ARC-005 / ARC-006 / ARC-007 / ARC-009 | worker 清单、写路径、凭据与租户边界、威胁、指标、ADR 索引 |
| 更新 REQ | `docs/requirements/functional.md` | 新增 NOTIF 族（§20） |
| 更新 AC | `docs/acceptance-criteria.md` | 新增 §15 通知与多渠道触达 |
| 更新 DBD | `docs/database/logical-model.md`、`physical-model.md` | 通知实体与物理提案指针 |
| 更新治理 | `docs/adr/README.md`、`CHANGELOG.md` | ADR-045 索引与文档集变更 |
| 生成物 | `docs/traceability-matrix.md` | 由 `scripts/gen_traceability.py` 重新生成 |

### 18.2 OpenAPI 变更清单（提案）

OpenAPI 由路由声明生成（ADR-012），因此下表先列路由声明，生成物随实现同步。所有路径均为 `/api/v1` 前缀。

| 方法 | 路径 | OperationID | 权限 | 说明 |
|---|---|---|---|---|
| GET | `/notification-templates` | `ListNotificationTemplates` | `notification-templates:read` | 按 event/channel/locale/status 过滤 |
| POST | `/notification-templates` | `CreateNotificationTemplate` | `notification-templates:write` | 创建 draft 版本 |
| GET | `/notification-templates/{id}` | `GetNotificationTemplate` | `notification-templates:read` | `{id}` 是模板 ID；含版本与变量 schema |
| PATCH | `/notification-templates/{id}/versions/{versionId}` | `UpdateNotificationTemplateDraftVersion` | `notification-templates:write` | `{id}` 为模板 ID、`{versionId}` 为版本 ID；仅 draft 可改 |
| POST | `/notification-templates/{id}/versions/{versionId}/submit` | `SubmitNotificationTemplateVersion` | `notification-templates:write` | draft → in_review |
| POST | `/notification-templates/{id}/versions/{versionId}/publish` | `PublishNotificationTemplateVersion` | `notification-templates:write` | 审校通过并置 published |
| POST | `/notification-templates/{id}/versions/{versionId}/retire` | `RetireNotificationTemplateVersion` | `notification-templates:write` | 下线 |
| POST | `/notification-templates/preview` | `PreviewNotificationTemplate` | `notification-templates:read` | 按 locale 渲染样例 |
| GET | `/notification-events` | `ListNotificationEvents` | `notifications:read` | 事件目录：有序默认渠道、必达、降级可用、模板键 |
| GET | `/notification-channel-policies` | `ListNotificationChannelPolicies` | `notification-policies:read` | 事件键 × 渠道计划 |
| PUT | `/notification-channel-policies/{eventKey}` | `UpsertNotificationChannelPolicy` | `notification-policies:write` | 租户覆盖 |
| DELETE | `/notification-channel-policies/{eventKey}` | `DeleteNotificationChannelPolicy` | `notification-policies:write` | 回到平台默认 |
| GET | `/notifications` | `ListNotifications` | `notifications:read` | 投递台账；支持 `createdFrom`/`createdTo`（RFC3339，闭区间）服务端筛选 |
| GET | `/notifications/{id}/attempts` | `ListNotificationDeliveryAttempts` | `notifications:read` | 尝试明细 |
| POST | `/notifications/{id}/retry` | `RetryNotificationDelivery` | `notifications:write` | 死信重放，需原因；返回 requested/enqueued/failed/errors |
| POST | `/notifications/test-send` | `SendNotificationTest` | `notifications:write` | 限目标、限频、审计 |
| GET | `/me/notification-events` | `ListMyNotificationEvents` | 会话主体 | 与 `/notification-events` 同投影，供个人订阅页使用 |
| POST | `/me/notifications/batch-read` | `BatchMarkMyNotificationsRead` | 会话主体 | 按 ID 一次批量已读，返回实际改写行数 |
| POST | `/me/notification-channel-bindings/{id}/verify` | `StartMyNotificationChannelBindingVerify` | 会话主体 | **二期**：IM 厂商绑定验证（企业微信/公众号），一期邮箱/手机沿用资料已验证状态 |
| POST | `/me/notification-channel-bindings/{id}/verify/confirm` | `ConfirmMyNotificationChannelBindingVerify` | 会话主体 | **二期**：回填校验码/回调确认 |
| GET | `/me/notification-subscriptions` | `ListMyNotificationSubscriptions` | 会话主体 | 事件级偏好视图 |
| PUT | `/me/notification-subscriptions` | `UpdateMyNotificationSubscriptions` | 会话主体 | 事件级偏好写入 |

错误与状态码沿用管理面信封：未验证绑定 422、跨租户 404、频控 429（带 `Retry-After`）、模板未发布 409、重放不可用 409。

### 18.3 注册表与 Schema 变更清单（提案）

| 文件 | 变更 |
|---|---|
| `contracts/registries/notification-events.yaml` | `default_channels` 升级为有序语义并新增 `mandatory`、`fallback_eligible`、`template_key`；版本号提升 |
| `contracts/registries/limits.yaml` | 新增通知频控分组（收件人/租户/事件三维） |
| `contracts/registries/lifecycle.yaml` | 新增投递台账、尝试明细、死信、模板、绑定五组保留策略 |
| `contracts/registries/slo.yaml` | 新增通知 SLI/SLO 分组 |
| `contracts/registries/env.yaml` | 新增 worker 轮询/租约/批量/退避/并发等变量，并登记读取点 |
| `contracts/registries/errors.yaml` | 新增模板未发布、绑定未验证、频控超限等错误码 |
| `contracts/registries/permissions.yaml` | 新增 `notification-templates`、`notification-policies` 资源与动作 |
| `contracts/registries/provider-kinds.yaml` | 明确 IM 渠道 `managed_via` 与 `consumer_table` |
| `contracts/schema/80_governance.yaml` | 新增 `notification_events`、`notification_templates`、`notification_template_versions`、`notification_channel_policies(+items)`、`notification_deliveries`、`notification_delivery_attempts`、`notification_suppressions`、`notification_provider_secrets`、`notification_event_preferences`；扩展绑定表列（见 DBD-008 §4） |

上述注册表与 Schema 变更中，通知结构部分**已实施**（2026-12-24 勘误）：`contracts/schema/80_governance.yaml` 已含通知事件、模板/版本、渠道策略、投递台账、尝试、抑制、Provider 密钥子表与绑定等声明；生成链产出的 **V34 新增 10 张通知表并扩展绑定，V35 仅补投递/抑制等二级索引并删除冗余索引**，两版均在 `internal/bootstrap/migrate.go` 注册；可靠投递 worker（租约/`SKIP LOCKED`/退避/死信/回收）与 11 个指标族已在代码中。**仍未全部实施**的是：频控的生产装配（当前 nil 空操作）、SLO 分组、IM 两段绑定验证、Webhook/Slack/Teams 与外部 IM 渠道真实联调、模板全量迁移。当前实施状态以本文 §23 与 [ADR-045](../../adr/ADR-045-notification-channel-orchestration.md) 1.1.0 勘误表为唯一详细台账；后续变更仍须走各自门禁（`check-registry-sync.py`、`check-migrations.sh`、`check-generated-zero-diff.sh`）。

## 19. 数据库评审事项与未决问题

### 19.1 数据库评审结论（已定稿）

数据库专业评审已完成，判定项 Q1–Q12 的结论、证据与迁移顺序写在 [DBD-008 §8](../../database/notification-model-proposal.md)。本文原列的结构问题按评审结论收敛如下：

| 本文原问题 | 定稿结论 | 依据 |
|---|---|---|
| Q1 `notifications` 扩展 vs 新建台账 | **新建 `notification_deliveries`**；旧表冻结、最终单独批准删除 | DBD-008 Q2 |
| Q2 `provider_id` 放宽为可空与 `CASCADE` 冲突 | 新表用 `SET NULL`；旧表**不改外键**（生成器不支持改外键动作），改为停写 + 窗口内禁删 Provider | DBD-008 Q12、P2 |
| Q3 幂等键唯一约束的选择性 | 请求级与投递级各自唯一；索引以 `organization_id` 前置 | DBD-008 §4.1、§4.5 |
| Q4 台账分区与死信是否独立表 | **一期不分区**；死信不单独建表，用 `status='dead'` 部分索引 + 长保留 | DBD-008 Q10 |
| Q5 模板“同键唯一 published”的方言差异 | PG 部分唯一索引，MySQL 由生成器落 STORED 生成列 + 复合唯一 | DBD-008 Q8 |
| Q6 保留天数 | 台账 90 天、尝试 30 天、死信 ≥365 天；批 5000 行 × ≤20 批 | DBD-008 Q7 |
| Q7 JSONB 字段约束表达 | 不加 `jsonb_typeof` 类 CHECK（无 MySQL 等价），变量 schema 校验留在应用层 | DBD-008 §7 |
| Q8 方言差异 | 无 RLS 侧显式谓词 + 独立领取 SQL；国产库不新增承诺 | DBD-008 §7 |

**实现前必须先落地的生成器能力**（DBD-008 §1 的 P1–P4）：每表多 RLS 策略、已有表外键动作变更、MySQL 实机验证、加密列登记顺序。P1 未落地前，模板/版本/抑制三表**不得**写入 `contracts/schema/`，否则会在“平台行可读”与“平台行不可写”之间二选一。

### 19.2 未决问题

| 编号 | 问题 | 责任角色 | 阻塞原因 | 关闭条件 |
|---|---|---|---|---|
| Q9 | 必达类别清单与频控上限的具体数值 | 产品负责人、安全负责人 | 涉及安全默认值与成本 | 出具清单与阈值，登记 `limits.yaml` 与 `slo.yaml` |
| Q10 | 频控设施不可用时的降级方向 | 安全负责人 | 改变安全默认值 | 明确“必达继续/非必达降级”并写入 AC |
| Q11 | QQ 渠道的接入形态 | 产品负责人、架构负责人 | 公开接入能力与授权模式未核实 | 确定形态或裁定不落地 |
| Q12 | `/messages/*` 是否下线 | 产品负责人 | 可能存在外部消费方 | 消费方确认或保留为永久委托 |
| Q13 | 模板审校责任人 | 产品负责人 | 无人员任命 | 指定角色并写入文档治理 |
| Q14 | IM 平台政策变化（模板审核、群发窗口） | 架构负责人 | 受外部平台约束 | 按季度复核并更新能力矩阵 |
| Q15 | 通知数据是否纳入区域驻留 | 安全负责人、SRE | 涉及 ADR-031 与部署拓扑 | 明确驻留要求或裁定不适用 |

## 20. 测试策略与未验证边界

### 20.1 测试分层

| 层 | 覆盖 |
|---|---|
| 单元 | 策略合成四层优先级、locale 回退链、变量校验与转义、幂等键派生、退避计算、状态机非法迁移 |
| 应用 | `Publish` 的事务性（收件箱/台账/审计任一失败整体回滚）、偏好与抑制交互、降级决策 |
| 隔离数据库 | `SKIP LOCKED` 多连接并发领取零重复、租约过期回收、fencing 拒绝旧持有者、死信迁移与重放 |
| HTTP | 新路由权限与跨租户 404、掩码投影、429 与 `Retry-After`、重放审计 |
| 外部适配器 | httptest 钉住请求形状、认证头、模板字段映射、错误分类；真实厂商联调单独归档 |
| 浏览器 | 模板预览、策略配置、台账筛选、绑定验证流程、不可用提示 |
| 故障注入 | Provider 超时/5xx/429、Redis 不可用、worker 崩溃、租约竞争、回调重放 |

### 20.2 未验证边界

`[代码事实]` 本轮只做静态取证与文档编写。**未执行**任何 Go 测试、前端门禁、隔离库重放、多副本投递、真实短信/邮件发送、任何 IM 厂商联调或 SLO 数据采集。因此：

- 本文所有“目标设计”均不得表述为已交付；
- 能力矩阵中标注 `[待确认]` 的项在拿到厂商文档与联调证据前不得承诺；
- §13 的指标与 SLO 在实现并采集到真实数据前不得宣称已监控；
- `[契约事实]` 通知表已在 `contracts/schema/80_governance.yaml` 声明并生成 V34 迁移；但真实 PostgreSQL 18 并发、租约、死信、重放和 MySQL 实机行为仍未取得完整证据，不能据此关闭 AC-NOTIF-001…008。

## 21. 设计决策与替代方案

| 决策 | 选择 | 否决的替代方案 | 理由 |
|---|---|---|---|
| 承载表 | 独立投递台账 + 复用 Outbox 领取语义 | 塞入 `outbox.aggregate_type='notification'` | Outbox 去重维度无法表达多收件人多渠道扇出 |
| 渠道决策位置 | 入队前集中决策，投递时仅选 Provider | 每域自行决定渠道 | 分散决策已导致文案漂移与渠道不一致 |
| 模板存储 | 平台默认 + 租户覆盖的版本化实体 | 代码常量 / 前端 i18n 目录 | 通知在服务端渲染，需要审校与回滚 |
| 绑定验证 | 两段式 + 校验 token | 保留 `verified: true` 语义 | 现状把自称当事实，存在消息投递到他人账号的风险 |
| 频控设施 | 复用 Redis 令牌桶 + 非 HTTP 薄适配 | 新建独立计数服务 | 已有 ADR-019 设施与运维面 |
| IM 渠道交付 | 按能力矩阵逐条交付并标注未验证 | 一次性宣称全渠道支持 | 平台政策与审核差异使“全支持”不可证 |
| 旁路处置 | 一期委托化、二期再决定下线 | 立即删除 `/messages/*` | 删除 API 属破坏性变更，需单独批准 |
| 指标标签 | 低基数（渠道/状态/分类） | 带 organization_id 便于按租户排查 | 高基数与敏感信息风险；按租户排查走日志与台账 |

设计约束的复审条件与 ADR-045 保持一致；`docs/design/infrastructure/platform.md` §8.2 的十一条要求是本文的上游约束，本文不重新定义它们，只给出符合性判定与实现路径。

## 22. P0-5 增量：可靠性证据、Webhook、Slack 与 Teams

### 22.1 分期与状态

| 分段 | 内容 | 当前事实边界 | 出口 |
|---|---|---|---|
| P0-5a | 通知可靠性内核证据核验：并发领取、租约回收、fencing、attempts、死信、重放 | 代码中已有 worker、租约/fencing 与部分测试；AC-NOTIF-001…008 仍缺干净 PG18 并发实证 | 隔离 PG18 `-p=1` 集成日志、多 worker 并发与故障注入证据 |
| P0-5b | 管理面通知 Webhook 渠道 | 与既有 `/api/v1/webhooks` 业务事件订阅、Outbox/HMAC 资源相邻但不同 | 通知渠道适配器、签名/重试/死信、同租户 Webhook 引用、跨租户拒绝 |
| P0-5c | Slack、Teams 渠道 | 目标渠道；枚举/CHECK/配置结构变更在 Plan A C2 后进入 `structure:V2` | 渠道注册表、Schema 声明与生成物、httptest 矩阵、真实沙箱联调 |

### 22.2 身份边界（ACR-12）

Webhook、Slack、Teams 是**管理面通知 Provider/渠道**，服务于管理员配置的事件通知和投递台账；它们不是 §10 中微信/企业微信/钉钉/飞书/QQ 等用户个人 IM 的两段式身份绑定。不得复用 `notification_channel_bindings` 的用户 `external_id/verified` 语义来代替管理面渠道配置，也不得把“管理员配置了 Slack incoming webhook”解释为“某用户已完成 Slack 身份绑定”。

既有 `/api/v1/webhooks` 承载业务事件订阅、Outbox 和 HMAC 投递；通知 Webhook 可以引用同租户 webhook 资源或复用其签名/超时能力，但不合并表、不统一 API 资源、不改变业务订阅的契约。通知中心继续保留 `inapp/email/sms`、`/messages/*`、模板、策略、台账和 V34 结构，不做回退式删除。

### 22.3 C2 时序与验收

渠道枚举扩展、可空配置列、Webhook 引用或绑定结构必须等待 Plan A C2 结构重基线完成，再按 C2 后迁移序列进入声明层和生成器；本批不手填 V35 或修改 V34 生成物。验收对应 [AC-PDX-007](../../acceptance-criteria.md)、[AC-PDX-008](../../acceptance-criteria.md)、[AC-PDX-009](../../acceptance-criteria.md)，并继续与 AC-NOTIF-003/004/007/008 交叉核对。

## 23. 2026-12-24 实现现状分层（J-07/J-09/JD-04 权威台账）

> 本节是通知簇**唯一详细现状叙述源**（2026-12-24 第一批文档纠错建立，联合评审 06 终稿 §12）。ARC-003/004/005/007/009、DBD-004 只保留一句话现状并链接到本节与 [ADR-045](../../adr/ADR-045-notification-channel-orchestration.md) 1.1.0 勘误表，避免多源漂移。取证基线 `677789b2`（评审基线 `3e27e98e` 的通知代码同文；`677789b2` 相对其新增的 5 个提交仅涉及 providers 探针与限流中间件测试）。本节是文档事实（静态代码/契约取证），不是运行验收；未执行 PG18 并发与故障注入 E2E，不得据此宣称可靠性已验证。

### 23.1 四层能力口径（对外/对内统一用词）

| 层 | 范围 | 2026-12-24 状态词 | 证据与缺口 |
|---|---|---|---|
| L1 | 站内信、收件箱、已读、用户偏好/退订、事件目录 | **已支持（Current）** | `internal/app/notifications/`、`internal/app/usernotifications/`、`notification-events.yaml`；历史 `/api/v1/messages/*` 为 Legacy 旁路（见 23.4） |
| L2 | 邮件、短信 Provider 配置与发送链路 | **配置已就绪待验证（Partial）** | Provider 双轨、`sendWithFailover`、密钥子表与掩码 DTO 已存在；真实送达率、退信/投诉、多 Provider 健康切换无生产证据，不承诺送达 |
| L3 | 租约领取、`SKIP LOCKED`、退避、死信、回收、幂等、指标 | **机制已落地；可靠性验证中（Partial）** | 代码与 11 指标族见 23.2；PG18 多副本并发、租约接管、崩溃不耗预算、死信重放的隔离库 `-p=1` 故障注入证据缺失；ADR-046 CLR-02（原 DCR-02）保持 open |
| L4 | 微信公众号/企业微信/钉钉/飞书/QQ、Webhook/Slack/Teams、用户 IM 两段绑定 | **规划中（仅结构）/未联调（Target）** | 渠道闭集 8 值与绑定 4 态仅有 Schema/CHECK；IM 绑定仍无条件 `verified=true`（安全问题保留，ARC-005）；外部厂商均未真实联调 |

渠道状态统一使用四个词：**已支持 / 配置已就绪待验证 / 规划中（仅结构）/ 未联调**；不得再用「均未实现」「全部就绪」这类无分层结论。

### 23.2 可靠内核的代码事实（替代旧「无租约/无 SKIP LOCKED」表述）

- 领取与租约：`internal/app/notifications/worker.go` 默认轮询 `workerDefaultPollingInterval = 15s`、批量 `workerDefaultBatchSize = 50`、单项超时 `workerDefaultItemTimeout = 15s`；`leaseTTL()` 推导 `单项超时 × 批量 × workerLeaseSafetyFactor(2) + 1 分钟`，保证租约严格长于整批最坏耗时；每轮先 `ReclaimExpired` 回收过期租约并计数 `notification_lease_reclaimed_total`；租约丢失后的发送/重试结果显式丢弃（lease lost before confirming/retry）。
- 并发领取：PostgreSQL `internal/infra/postgres/notificationledger/sql.go` 与 MySQL `internal/infra/mysql/notificationledger/sql.go:125-131` 均在事务内执行 `SELECT ... FOR UPDATE SKIP LOCKED`（MySQL 拆为「选 id 加锁 → UPDATE 写租约 → 回读」三步，锁保持到事务结束）。
- 状态机：`internal/domain/notifications/delivery.go` 定义 8 态 `pending/processing/sent/retry_wait/unknown/failed/dead/suppressed`，终态为 `sent/dead/suppressed`；`processing` 是租约中间态而非终态，进程崩溃留下的行由回收器重领，崩溃不消耗尝试预算；发布默认 `MaxAttempts: 6`（`internal/app/notifications/publisher.go:159`），达到上限经 `finishDead` 进入 `dead` 并记 `notification_dead_letter_total`，另有 reconciler 处理 `unknown` 对账（`notification_unknown_reconciled_total`）。
- 指标：`internal/app/notifications/metrics.go` 共 11 个指标族（名称见 ADR-045 1.1.0 勘误表），标签低基数、不含收件人与正文；`contracts/registries/slo.yaml` 尚无通知 SLI/SLO 分组。
- 密钥与掩码：`notification_provider_secrets` 独立子表、`XxxSet`+`XxxMasked` 掩码 DTO 与审计回填已改善；旧 `notification_providers.config` 明文存量的清理完成度以加密重加密作业与 DBD-008 为准，本批不宣称全部回填完成。

### 23.3 生产装配缺口（不得宣称已生效）

- **频控为空操作**：`internal/bootstrap/wire_domains.go:159-161` 以 `nil, nil` 构造统一 Publisher；`internal/app/notifications/publisher.go:149-150` 在 limiter 为 nil 时退化为 `NewQuotaLimiter(nil, nil)`。当前频控/配额只完成租户与渠道配置的持久化和 `notification_quota_degraded_total` 降级指标，生产装配未接入真实限流器；在装配与 AC 验证完成前，文档、发布说明与 UI 均不得宣称通知限流已生效（ARC-004 同口径）。
- **SLO 未治理**：指标存在但无 SLO 分组、阈值与告警演练（ARC-007 同口径）。
- **IM 绑定安全缺陷未修**：`internal/app/usernotifications/preferences.go` 的 `UpsertChannelBinding` 仍在无法完成外部验证时写 `Verified: true`，属 ARC-005 保留的真实问题；两段式绑定（ADR-045 D7）未落地。
- **遗留同步旁路**：`/api/v1/messages/*`（`internal/app/messages/service.go`）不经统一台账，不享租约、幂等、退避与死信；本发布冻结为 Legacy，保留路由与兼容，不删 API（JD-02），新功能一律走统一 Publisher。

### 23.4 发布闸门与入口可见性

在 CLR-02 要求的 PG18 并发/故障注入证据与 ADR-045 架构批准（J-07 签署）补齐前，发布构建通过既有特性开关/菜单权限**默认隐藏四个通知管理入口**（模板、渠道策略、投递台账/死信、IM 绑定管理；见 `web/src` 菜单与 `infra-routes` 声明），仅保留用户收件箱与个人偏好。本批为文档批次，不修改菜单代码；若发布时证据与签署仍缺，由发布负责人按既定闸门执行默认隐藏并在 REL 记录中留痕。

### 23.5 证据索引与复验下一步

- 结构事实：`contracts/schema/80_governance.yaml`（通知表、渠道 8 值 CHECK `ck_notification_channel_kind`、投递 8 态 CHECK、绑定 4 态 CHECK）；V34（`V34__notification_channel_bindings_notification_channel.sql`）新增 10 张通知表与绑定扩展，V35（`V35__notification_deliveries_notification_suppressions.sql`）只调整二级索引（新增 7 个、删除 1 个冗余索引），两版注册于 `internal/bootstrap/migrate.go`。
- 复验下一步（不在本批执行）：隔离 PG18 库 `-p=1` 跑多 worker `SKIP LOCKED` 并发领取、租约过期回收/fencing、崩溃不耗预算、死信与重放；补齐频控生产装配的 AC；SLO 分组入 `slo.yaml`；IM 两段绑定安全修复走代码 PR 与安全复审。上述完成并取证前，CLR-02 与 ADR-045 状态不得关闭/翻 approved。

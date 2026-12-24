---
doc_id: GL-IAM-ADR-045
title: 通知渠道编排：事件键策略、模板版本化与租约投递
version: 1.1.0
status: draft
owner: 架构负责人
approver: null
baseline: 9b93ddaf5f7e8c73e0f4da7feeb6aa1353132aca
upstream: []
downstream: []
related: [contracts/registries/notification-events.yaml, contracts/registries/outbox.yaml, contracts/schema/80_governance.yaml, internal/app/usernotifications/publish.go, internal/app/notifications/worker.go, internal/platform/outbox/worker.go, internal/platform/crypto/reencrypt_job.go, docs/design/infrastructure/notification.md, docs/database/notification-model-proposal.md]
classification: internal
---

# ADR-045：通知渠道编排：事件键策略、模板版本化与租约投递

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.1.0 | 2026-12-24 | 文档工程师（依据 J-07/J-09/JD-04、RL-005 与联合评审 06 终稿 §12） | 按当前代码实现做分段现状勘误：租约领取/`SKIP LOCKED`/退避/死信/回收、8 态投递状态机、11 个指标族、密钥子表与掩码 DTO **机制已落地**，更正 1.0.x 中“均未落地/无租约/无 SKIP LOCKED”的过期现在时表述（原表述仅对立项基线 `9b93ddaf` 成立）；同时如实保留频控生产空装配、PG18 并发/故障注入证据缺失、IM 两段绑定与外部渠道未联调、`/api/v1/messages/*` 旁路仍在等缺口。不改变 D1–D8 目标决策；**status 仍为 draft、approver 仍为 null**：DBA 2026-12-20 专项评审仅覆盖数据库补充裁定，不构成 ADR 整体架构批准（JD-04，不得据此记 approved） | 待评审（架构负责人；2026-12-24 联合评审仅签署整改依据，非发布批准） |
| 1.0.0 | 2026-12-20 | 架构负责人 | 建立通知渠道策略、模板版本化与租约投递的决策基线 | 待评审 |
| 1.0.1 | 2026-12-20 | DBA/架构 | 追加数据库评审补充裁定（承载表、请求级幂等事实表、平台默认行 RLS、不分区、密钥子表），与 DBD-008 评审稿对齐 | DBA 数据库专项评审意见已记录（仅覆盖数据库补充裁定；非 ADR 整体批准，status 仍 draft、approver=null，2026-12-24 措辞澄清） |
| 1.0.2 | 2026-12-22 | 文档工程师 | 纠正合并漏改：本文 ID/H1 恢复为 ADR-045；ADR-041 唯一保留给 querykit 持久层抽象。不改变 D1–D8 与数据库补充裁定的语义；仍为 draft，等待架构评审批准 | 待评审 |

**决策状态：Target（目标决策）；实现成熟度分层见下方「2026-12-24 实现现状分段勘误」**——本 ADR 记录目标决策与分阶段出口。立项时（基线 `9b93ddaf`）代码只具备“用户偏好 × 已启用 Provider 按类型名取第一个”的最小扇出和单副本投递 worker；截至 2026-12-24 取证基线 `677789b2`，可靠投递内核（租约领取、`FOR UPDATE SKIP LOCKED`、退避、死信、过期租约回收、指标）与密钥/掩码改进已落地，但事件键策略全量治理、模板版本化全量迁移、频控生产装配、IM 两段绑定与外部渠道真实联调仍未完成。唯一详细差距台账为 DES-017（§1.1 符合性判定与 §23 现状分层）与 ADR-046 关闭登记册 CLR-02（原 DCR-02，可靠性验证项，未关闭）；其他 ARC/DBD 文档仅保留一句话现状并指向这两处，避免多源漂移。

## 2026-12-24 实现现状分段勘误（Current / Partial / Target，J-07/J-09）

`[代码事实，as-of 677789b2]` 下表取代本文 1.0.0–1.0.2 正文中与之冲突的现在时描述；D1–D8 作为**目标决策**仍然有效。

| 能力层 | 状态 | 代码/契约证据（仓内可解析） |
|---|---|---|
| L1 站内信、用户偏好/退订、收件箱与已读 | **Current（可用）** | `internal/app/notifications/`、`internal/app/usernotifications/`；偏好与抑制表 `notification_preferences`/`notification_suppressions`（`contracts/schema/80_governance.yaml`） |
| 可靠投递内核：租约领取 + `SKIP LOCKED`、退避、死信、回收、8 态状态机 | **Current（机制已落地）；可靠性验证 Partial** | `internal/app/notifications/worker.go`（默认轮询 15s、批量 50、单项超时 15s；租约 TTL=单项超时×批量×安全系数 2 + 1 分钟，`leaseTTL()`；`ReclaimExpired` 回收；`finishDead` 死信；租约丢失结果丢弃）；`internal/infra/postgres/notificationledger/sql.go` 与 `internal/infra/mysql/notificationledger/sql.go:125-131`（事务内 `SELECT ... FOR UPDATE SKIP LOCKED` → UPDATE 加租约 → 回读三步）；`internal/domain/notifications/delivery.go` 八态 `pending/processing/sent/retry_wait/unknown/failed/dead/suppressed` 与终态判定；发布默认 `MaxAttempts: 6`（`publisher.go:159`） |
| 可观测指标 | **Current（11 个指标族已存在）；SLO 分组 Partial** | `internal/app/notifications/metrics.go`：`notification_publish_total`、`notification_delivery_total`、`notification_delivery_latency_seconds`、`notification_queue_depth`、`notification_lease_reclaimed_total`、`notification_dead_letter_total`、`notification_suppressed_total`、`notification_locale_fallback_total`、`notification_render_source_total`、`notification_unknown_reconciled_total`、`notification_quota_degraded_total`；`contracts/registries/slo.yaml` 仍无通知分组，不得宣称 SLO 已治理（ARC-007 同步勘误） |
| 密钥与 PII 掩码 | **Partial→Current（机制改善，审计回填仍需核验）** | 密钥独立子表 `notification_provider_secrets` + 掩码 DTO（`XxxSet`/`XxxMasked` 约定）+ 审计回填作业；旧 `config` 明文路径的存量清理以 DBD-008 与加密重加密作业为准 |
| 频控/配额 | **Partial（生产为空操作装配）** | `internal/bootstrap/wire_domains.go:159-161` 以 `nil, nil` 构造 Publisher；`internal/app/notifications/publisher.go:149-150` 在 limiter 为 nil 时退化为 `NewQuotaLimiter(nil, nil)` 空操作；当前仅租户/渠道配置持久化，**不得宣称限流已生效**（ARC-004 同步勘误） |
| L2 邮件/短信 Provider | **Partial（配置与发送链路可用，送达不承诺）** | Provider 目录/原生双轨与故障转移 `sendWithFailover` 存在；真实送达率、退信/投诉处理与多 Provider 健康切换缺生产证据 |
| L3 PG18 并发与故障注入可靠性 | **Partial（机制在，验证证据缺）** | 单副本功能与 MySQL/PG 仓储测试存在；多副本 `SKIP LOCKED` 并发、租约接管、进程崩溃不消耗尝试预算、死信重放的 PG18 故障注入 E2E 证据缺失，状态标注「可靠性验证中」；ADR-046 CLR-02（原 DCR-02）保持 open，不得关闭 |
| L4 外部渠道（微信/企微/钉钉/飞书/QQ、Webhook/Slack/Teams、IM 两段绑定） | **Target/预览（仅结构与规划）** | 渠道闭集 8 值 `inapp/email/sms/wechat_official/wecom_app/dingtalk/lark/qq`（`ck_notification_channel_kind`，`80_governance.yaml`）；IM 绑定 `verified` 无条件置 true 的旧逻辑仍是待修安全问题（`internal/app/usernotifications/preferences.go`，ARC-005 保留）；外部厂商均未真实联调，UI 入口按发布闸门默认隐藏 |
| 遗留 `/api/v1/messages/*` 同步旁路 | **Legacy（本发布冻结，不删 API）** | `internal/app/messages/service.go` 不经台账、不享租约/幂等/死信；保留路由与兼容，新增调用应走统一 Publisher；删除/改造须另行批准（JD-02 不删 API） |

## 背景

通知（站内信、邮件、短信、IM）是认证、治理、商业与 AI 网关共用的横向能力，但当前实现分散在四条互不统属的路径上：业务同事务写站内信收件箱（`internal/app/usernotifications/publish.go`）、Outbox handler 触达、管理员广播/定时扫描提醒、以及管理面直发与 `/api/v1/messages/*` 同步旁路（`internal/app/messages/service.go`）。缺少统一发布契约带来四个可观测后果：

- **渠道决策不可表达**：`pickProviderForChannel` 按 `provider_type == channel` 取列表第一个匹配项，没有优先级、权重、健康度与故障切换；同一渠道多个 Provider 时结果由 `created_at DESC` 排序偶然决定。
- **模板域缺失**：`notifications.template_id` 仅是透传字段，没有任何读取方；标题/正文由各业务用例硬编码（如 `internal/app/users/notify.go`、`internal/app/auth/password_change.go`、`internal/app/usernotifications/handler_outbox.go`），与 `notification-events.yaml` 登记的规范文案已经漂移；渲染只有 `content + "\n\n" + link` 拼接，未读取用户语言。
- **投递不可并发（立项基线 `9b93ddaf` 时的问题陈述；2026-12-24 复核：可靠内核已落地，见上方勘误表）**：立项时 `ListPendingRetries` 是普通 `SELECT ... WHERE status='pending' AND retry_count < 3 ORDER BY created_at ASC LIMIT $1`，无 `FOR UPDATE SKIP LOCKED`、无租约、无 `available_at`，多副本必然重复投递；批次 `context.WithTimeout(60s)` 与单条 10s 超时叠加后，排队尾部的行会被父 ctx 取消并按失败计一次 `retry_count`，把重试预算烧在取消而非真实失败上；`calculateRetryDelay` 已定义但无调用方，退避、死信、重放均不存在。**【2026-12-24 勘误】** 上述现在时描述已过期：现行 `notification_deliveries` 台账具备事务内 `SKIP LOCKED` 领取、租约 TTL 与过期回收、`available_at` 退避、8 态状态机、最多 6 次尝试与死信；缺口转为 PG18 并发/故障注入证据与频控生产装配，不得再引用本 bullet 论证「无租约/无 SKIP LOCKED」。
- **凭据与证据不完整**：`notification_providers.config`（JSONB）中的 SMTP `password`、公众号 `app_secret`、`api_key` 等为明文；`access_token` 已由字段加密覆盖（`internal/platform/crypto/reencrypt_job.go` 登记），但同一行的 `config` 未纳入；Provider 审计的 `actor/ip/ua/requestID/traceID` 全部写空串；投递记录对管理员返回原样 `recipient`。

平台设计 `docs/design/infrastructure/platform.md` §8.2 的十一条要求中，按“已成立的具体方面”计数仅五条成立（Provider 类型覆盖、事件登记于注册表、站内信与外部推送分离、收件人敏感分级、日志脱敏目标）；若按整条要求是否全部成立复核，则只有两条完全成立。两组口径的差异与逐条判定见 DES-017 §1.1，本文不重复。

## 决策

**D1（统一发布契约）** 所有通知产出收敛到一个应用端口 `NotificationPublisher`，输入是**事件键 + 收件人主体 + 变量**，而不是已渲染的标题正文。业务用例只声明“发生了什么”，不决定发到哪个渠道、用哪种语言、渲染成什么文案。同步直发旁路（`/api/v1/messages/*`）保留路由但改为委托该端口，不再直接调用 `NotificationFactory`。

**D2（事件键渠道策略）** 渠道决策是四层输入的确定性合成：平台默认（`notification-events.yaml` 的 `default_channels` 有序列表）→ 租户覆盖（`notification_channel_policies`）→ 用户偏好/退订（`notification_preferences` + `notification_suppressions`）→ 运行时约束（Provider 可用性、健康、配额、频控）。事件键带 `mandatory` 属性：必达类别（安全告警、密码重置、配额耗尽的付费方通知）跳过用户退订，但仍受频控与去重约束。

**D3（模板版本化与本地化）** 模板是独立一等实体：`(event_type, channel, locale, version)` 唯一，状态机 `draft → in_review → published → retired`，同一 `(event_type, channel, locale)` 只允许一个 `published`。渲染期按“用户语言 → 组织默认语言 → zh-CN”回退链解析 locale，变量白名单校验 + 上下文转义，链接经可信基址与短期 token 生成。未发布模板时按兼容窗口回退到调用方文案，并记录 `render_source=legacy` 以便收敛。

**D4（投递租约模型）** 投递台账采用与 Outbox 相同、已验证的领取语义：`FOR UPDATE SKIP LOCKED` 领取 + `locked_by/locked_at/lease_expires_at` 租约 + `available_at` 退避调度 + `attempts/max_attempts` 计数 + 终态 `dead`。批次上下文与单条投递超时解耦，租约 TTL 必须大于“单项超时 × 批次大小”。人工重放只允许针对 `dead`/`failed` 行，且必须携带原幂等键以复用去重登记。

**D5（幂等键）** 每次“事件 × 收件人 × 渠道”生成确定性幂等键 `hash(event_id, user_id, channel)`，在台账上唯一。重放、Outbox 重投、worker 租约接管均命中同一行而不是生成第二次外部副作用；Provider 若支持幂等键则透传，不支持时以台账幂等 + 发送前状态 CAS 兜底。

**D6（Provider 能力与密钥）** Provider 记录分为“目录行（`providers`，kind=notification）”与“原生行（`notification_providers`）”双轨（沿用 ADR-037），新增**渠道路由属性**（优先级、权重、健康状态、限速）与**凭据分区**：任何 secret 一律进入已加密列或独立 secret 引用，`config` 只承载非敏感参数。读取投影继续使用 `XxxSet` + `XxxMasked` 约定。

**D7（第三方 IM 绑定验证）** IM 渠道（微信公众号模板消息、企业微信应用消息、钉钉工作通知、飞书应用消息、QQ 机器人/公众号）需要外部身份绑定。绑定必须是**两段式**：发起绑定生成一次性校验 token（哈希存储、有效期、单次消费），确认动作由外部渠道回传或用户输入校验码完成；`verified` 由验证结果写入，不由客户端声明。绑定记录带 `channel/external_id/unionid` 与租户维度唯一约束，跨租户不可见。

**D8（可观测与保留）** 通知以“事件接收 → 决策 → 渲染 → 入队 → 投递成功/失败/死信”五段埋点，标签保持低基数（渠道、事件分类、状态），不携带收件人与正文。SLO 以“必达类别投递成功率”与“投递时延分位”为 SLI，进入 `contracts/registries/slo.yaml`；数据保留按 `lifecycle.yaml` 分组，投递台账与尝试明细短保留、审计与死信长保留。

## 数据库评审补充裁定

数据库专业评审（2026-12-20）对 D1–D8 的结构落点做了以下补充裁决，详细证据与实测记录见 [DBD-008](../database/notification-model-proposal.md) §2 与 §8。本 ADR 的决策方向不变，变的是**承载方式**：

- **承载表（补充 D4）**：投递台账是**新表** `notification_deliveries`，不是扩展 `notifications`；旧表冻结写入并在后续版本单独批准后删除。理由是 `provider_id NOT NULL` + `ON DELETE CASCADE` 与“可空 + 保留历史”相反，且明文 `recipient` 的加密回填只能在应用侧一次性重写。
- **请求级幂等（补充 D5）**：新增 `notification_events` 承载“一次发布 = 一条事实”，请求级幂等键才有唯一约束落点；投递级幂等键仍是 `(organization_id, idempotency_key)` 唯一，但键的内容改为 `hash(event_id, user_id|recipient_hash, channel)`，以覆盖“收件人不是平台用户”的情形。
- **平台默认模板（补充 D3）**：不单独建平台模板表，用 `organization_id IS NULL` + 哨兵列 `scope_organization_id` 保证唯一性；RLS 采用一条 permissive + 三条 restrictive 策略，实现“全员可读、仅系统作用域可写”。该表达需要生成器支持多策略，落地前不得写声明。
- **不分区（补充 D8）**：投递台账一期按月分区被否决——分区表主键必须含分区键，`id` 单列主键与尝试明细外键都会失效；改为 90 天清理 + 部分索引 + 归档阈值。
- **密钥载体（补充 D6）**：`config_secret_refs` JSONB 改为独立子表 `notification_provider_secrets`，使轮换作业可按“一列一个信封”处理；回填顺序为“加密写 → 独立事务校验可解 → 再清明文”。
- **不变性（补充 D3）**：模板版本不可变**不用触发器**，改用状态闭集 + “至多一个 published”部分唯一索引 + checksum 校验作业，避免 PG 触发器与 MySQL 无对应能力造成的方言分裂。



## 理由与替代方案

**为什么复用 Outbox 语义而不新建调度平台。** `internal/platform/outbox/worker.go` 与 `internal/infra/postgres/outbox/sql.go` 已具备租约领取、`SKIP LOCKED`、owner+revision fencing、指数退避、死信迁移与重放，且 `contracts/registries/outbox.yaml` 已把参数固化为注册表。通知台账需要独立表（它承载渠道、模板版本、Provider 与收件人语义），但**不需要**第二套调度算法。替代方案“把通知塞进 `outbox.aggregate_type='notification'`”被否决：Outbox 的 dedup scope 是 `(aggregate_type, aggregate_id, event_type)`，无法表达“同一事件对多收件人多渠道”的扇出，且会把投递台账的查询语义压进通用事件载荷。

**为什么模板必须版本化而不是内联文案。** 内联文案已产生注册表漂移（注册/密码变更/配额文案不一致），且无法做多语言、审校与回滚。模板版本化使“改文案”成为可审计、可回滚、可灰度发布的变更，而不是散落在各域代码里的字符串编辑。替代方案“用前端 i18n 目录充当通知模板”被否决：通知在服务端与 worker 内渲染，不经过浏览器，且 i18n 目录不承载变量 schema、审校状态与版本。

**为什么绑定必须两段式。** 当前 `UpsertChannelBinding` 在无法向外部 ID 发验证码的前提下直接写 `Verified: true`（`internal/app/usernotifications/preferences.go`），语义上把“用户自称”记成了“已验证”。任一持有会话的用户可把任意 openid/UserID 绑到自身，消息随即被投递到他人账号；反向则可污染他人收件。两段式验证把该断言变成可验证事实。替代方案“保留 verified=true 但在 UI 标注未验证”被否决：下游投递逻辑无法区分，风险不降。

**为什么不引入消息中间件。** 当前瓶颈是领取语义与状态机缺失，不是吞吐。引入 Kafka/NATS 会把“至少一次 + 幂等”的复杂度前移，且需要新的运维面与 SQL/事件双写一致性方案。ADR-008 已确立“事务内 Outbox + 数据库领取”为平台一致机制。

## 后果

**正向**：渠道策略成为配置而非代码；模板改动可审校、可回滚、可多语言；多副本可安全扩容；失败可观测、可重放；IM 绑定具备真实验证语义；凭据与 PII 边界收敛。

**代价与约束**：

- 业务域需要从“传标题正文”迁移到“传事件键 + 变量”，是一项跨域改造（auth、users、tickets、idv、risk、aigateway、metering）。迁移期必须允许双形态并存，并以 `render_source` 指标驱动收敛。
- 新增模板、策略、绑定验证、死信重放四组管理端点与相应权限点，前端需要新页面与交互，属于 FE 域合同变更。
- 台账新增租约与退避列后，**回滚到旧版本 worker 不安全**：旧代码不识别 `available_at` 与 `locked_by`，会提前领取未来才该重试的行。回滚方案必须包含“先停 worker、再回退应用”的顺序约束，见 DES-017 的回滚章节。
- 模板渲染引入变量白名单与转义，历史上任意字符串拼接的渲染路径必须逐条迁移，不能一次性切换。
- IM 渠道能力差异显著（模板消息受平台审核与 48 小时窗口约束），产品承诺必须按渠道能力矩阵表达，不得统一宣称“IM 可达”。

## 验证证据

- 代码事实（立项基线 `9b93ddaf` 取证；2026-12-24 复核注记见句末）：`internal/app/usernotifications/publish.go`（`pickProviderForChannel`、`renderChannelContent`）、`internal/app/notifications/worker.go`（立项时无租约、`calculateRetryDelay` 无调用方；**现行版本已有租约领取/回收/退避/死信，`SKIP LOCKED` 见 `internal/infra/postgres/notificationledger/sql.go` 与 `internal/infra/mysql/notificationledger/sql.go:125-131`，本节旧取证不再代表当前代码**）、`internal/infra/postgres/notifications/sql.go`（旧 `queryListPendingRetries` 无 `SKIP LOCKED`；新台账查询在 `notificationledger` 包）、`internal/infra/postgres/notificationproviders/mapper.go`（`access_token` 信封加密、`config` 原样解析；密钥子表与掩码 DTO 为后续补强）、`internal/app/notificationproviders/create.go`（审计 actor/ip/ua/requestID/traceID 传空，回填改善待核验）、`internal/app/usernotifications/preferences.go`（`Verified: true` 无条件置真问题仍在，ARC-005 保留）、`internal/app/messages/service.go`（同步直发旁路仍在，本发布冻结为 Legacy）。
- 契约事实：`contracts/registries/notification-events.yaml` 的 `default_channels` 无序语义、`contracts/registries/outbox.yaml` 的租约/退避/死信参数、`contracts/schema/80_governance.yaml` 的 `notifications`/`notification_providers`/`notification_channel_bindings` 声明。
- 文档事实：`docs/design/infrastructure/platform.md` §8.2 十一条要求。
- **未验证边界**：本 ADR 只做静态取证与设计，未运行任何 Go、前端、数据库或外部渠道测试；模板渲染、多副本投递、IM 真实厂商行为、频控与 SLO 均无实测证据。不得据本文宣称任何能力已交付。

## 复审条件

出现以下任一变化必须复审：引入消息中间件或独立通知服务；IM 渠道清单或平台模板消息政策变化；必达类别清单调整（涉及安全默认值变更，须单独批准）；通知数据纳入区域驻留或跨境约束；模板渲染下沉到前端或第三方模板服务；`notification-events.yaml` 语义从“治理元数据”升级为“运行期权威配置”。复审须同时核对 DES-017 的差距台账与 AC-NOTIF 的验证状态。

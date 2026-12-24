---
doc_id: GL-IAM-ADR-046
title: P0 开箱体验、Closure Register（CLR 关闭登记册）与 P1 首批切片时序裁决
version: 1.1.0
status: draft
owner: 架构负责人、文档工程师
approver: null
baseline: 1a8d1d948ed8282809cdfba775ed89e681b80424
upstream: []
downstream: []
related:
- docs/architecture/technology-decisions.md
- docs/requirements/functional.md
- docs/acceptance-criteria.md
- docs/design/frontend/console.md
- docs/design/infrastructure/notification.md
- docs/design/ux/provider-unified-entry.md
- docs/design/ux/profile-information-architecture.md
- docs/adr/ADR-025-iga-jit-access-lifecycle.md
- docs/adr/ADR-045-notification-channel-orchestration.md
- docs/operations/deployment.md
- docs/operations/backup-and-dr.md
- contracts/registries/doc-ids.yaml
classification: internal
---

# ADR-046：P0 开箱体验、Closure Register（CLR 关闭登记册）与 P1 首批切片时序裁决

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.1.0 | 2026-12-24 | 文档工程师（依据 JD-09 与联合评审 06 终稿 §10） | 术语消歧：决策关闭登记册由 DCR（Decision Closure Register）更名为 **CLR（Closure Register，关闭登记册）**，登记行 DCR-01…DCR-10 同步改编号 CLR-01…CLR-10（实体表在 ARC-009）；DCR 缩写在本仓唯一保留给 RFC 7591/7592 OAuth 动态客户端注册。仅文档/术语改名，不改任何代码/API/AC/权限/i18n 标识符；历史版本行中的 “DCR” 作为曾用名记录保留不回改。同步 `doc-ids.yaml` 标题与 `naming.yaml` 术语表 | 待评审（07c 仅授权整改，非批准） |
| 1.0.0 | 2026-12-22 | 架构负责人/文档工程师 | 依据 `P0-P1-ARCHITECTURE-DESIGN-20261222.md` 建立 P0/P1 范围、Plan A 时序、ACR-11/12 与 DCR 回写入口；本文件是目标设计与文档裁决，不代表代码、迁移或 AC 已完成 | 待评审 |

**决策状态：Target/Open**——本 ADR 固化文档批次的范围、先后顺序和未关闭项；其中既有代码事实只说明能力或缺口存在，不把任何目标 AC 标记为已验收。

> **术语（2026-12-24，JD-09）**：本 ADR 与 ARC-009 中的闭环登记册现称 **CLR（Closure Register，关闭登记册；原 DCR，Decision Closure Register）**，行编号 CLR-01…CLR-10。仓内裸缩写 **DCR 仅指 OAuth 动态客户端注册（RFC 7591/7592）**，见 AC-TOKEN-013、AC-APP-002 与 `docs/design/protocol/protocols.md` §14.28；两者无关，不得互改代码标识符。

## 1. 背景

Casdoor 对标、产品 intake 与架构复核确认：当前主要问题不是继续扩大功能清单，而是先打通开箱体验、错误反馈、Provider 测试、通知可靠性证据和 P1 治理切片，同时避免把 Plan A 数据库折叠、Schema 增量、商业化/AI 排除项混在同一变更中。

本 ADR 承接三类输入：

1. `[外部输入]` Casdoor 产品对标报告与产品 P0/P1 intake；
2. `[目标设计]` 架构师 2026-12-22 P0/P1 架构设计及 Plan A v1.1 折叠设计；
3. `[代码事实]` `origin/develop` 基线 `1a8d1d94` 中已存在的 GuidedTour、Provider 测试连接、通知 worker/表结构、会话/账号/IGA 等部分实现。

架构过程报告不是受控 SDLC 文档，不复制进 `docs/` 根目录；可执行结论分别回写到 functional、AC、console、DES、DBD、运维、RTM 与本 ADR。

## 2. 范围状态总表

| 状态 | 主题 | 本批文档动作 | 实施/证据边界 |
|---|---|---|---|
| 已裁决 | 编号治理 | ADR-041 唯一归属 querykit；通知编排为 ADR-045；DBD-008 是通知数据模型；本 ADR 使用 ADR-046 | `doc-ids.yaml` 由生成器重生成；不得保留同 ID 两文件 |
| 已裁决 | 演示数据机制（ACR-11） | 方案甲：独立可选 demo 数据集 + 混合加载器；静态主数据与真实场景链分离 | 不新增种子版本、不改 V1/V2、不写 `schema_migrations`；compose `demo` profile 与命令仍待实现 |
| 已裁决 | P0-5 范围与身份（ACR-12） | 通用 Webhook、Slack、Teams 并入 P0，但代码/Schema 合并排在 Plan A C2 后 | 三渠道是管理面通知 Provider；不等同 DES-017 §10 的用户个人 IM 两段式绑定 |
| 本期实施（文档目标） | P0-2 Tour、P0-3 StateView/错误文案、P0-4 Provider 分级测试、P0-5a 可靠性证据 | 写入 console、DES-016/017、functional 与 AC | 复用既有组件/端点；未执行测试前不得宣称完成 |
| 本期首批 P1（文档目标） | B1 身份账号 A1/A2/A3；B2 入驻/访问策略/策略中心 B1/B2/B3；B6 审计脱敏/取证/态势 C1/C2/C3；B4/B8 JIT D0-D2 与备份 D3 | 写入 DES-014、console、ADR-025、运维文档、functional/AC | 标注 C2 前可做与 C2 后 Schema 依赖；JIT 先做 spec/安全评审 |
| 延后 | C06 品牌主题、D11/G10 品牌定制工具、D12 配置导入导出、J10 MCP 审批交互、A07、E02 完整编辑器、验证码多厂商 | 在需求/设计中保留为后续编号或非本期范围 | 不进入本批实施承诺 |
| 排除 | 支付/商店/订单/套餐/余额/储值等商业化能力；AI/LLM/Agent/向量库；SQLite；xorm 自动 DDL；Provider 单表多态巨型页；明文密钥列；粗粒度管理员鉴权；复活旧 OAuth grant；组织约 80 字段宽表；低代码 Form/Flow 套件；直接引用 Casdoor SDK；无显式指令落地 NCI | 不写入本批交付范围、AC 完成声明或实施任务 | 既有商业/AI 域文档只作为独立上下文存在，不借 P0/P1 扩容 |

## 3. 时序裁决：先清障与折叠，再挂结构增量

1. **G1–G5 清障优先**：测试清理、可控时钟、通知并发证据、F7/F8 干净环境复验、文档门禁盲区不得被新功能掩盖。
2. **Plan A C1 可与文档批并行**：仅处理已批准的归档清单与 manifest；本任务不修改 `db/archive/dev-baseline-fold-20261221/`。
3. **C2 结构重基线冻结窗口**：折叠相关 Schema、迁移、快照、四方言生成物优先；P0/P1 中需要新表、新列、CHECK 或绑定实体的切片默认作为 C2 后 `structure:V2`，不抢占迁移编号。
4. **C2 前可并行**：纯前端组装与文案、只读 BFF/聚合设计、审计脱敏独立小 PR、JIT spec/ADR-025 增量、备份恢复只读核对、P0-5a 测试、不涉及 Schema 的 Provider 安全加固。
5. **C2 后开放**：通知渠道枚举 CHECK 与绑定/引用结构、邀请码配额与核销表、账号字段策略实体、JIT 时效授权/审批/回收状态、审计请求/响应体留存列。
6. **C5/运维变量随实现 PR**：`ALLOW_SCHEMA_RESET`、`CONFIRM_BASELINE_FOLD`、`EXPECT_DATABASE_NAME` 属于 Plan A 折叠执行器；`DEMO_MODE`、`CONFIRM_DEMO_LOAD`、`PROVIDER_PROBE_ALLOW_PRIVATE_NETWORK` 等随对应实现和 env 注册表 PR 落地。本文不手改 env 生成物。

## 4. ACR-11：演示数据机制

### 4.1 裁决

采用**方案甲：独立可选数据集 + 混合加载器**。

- 静态主数据（组织、用户、应用、角色组、Provider、策略等）放在 `deploy/demo/dataset/` 下的独立 SQL/数据集，不进入 `db/seeds/V1__guliangiam_seed_init.sql`，不新增种子版本。
- 审计链、Outbox、通知投递、工单、DSAR、会话等链式或状态数据，必须由 `cmd/demo-scenarios` 或 API 场景脚本经真实接口产生；禁止裸插伪造审计哈希链、Outbox 状态或通知投递记录。
- 现有 V1 种子内 built-in 组织的 `demo-user` 本批不迁移、不删除、不扩写。

### 4.2 安全闸门

目标加载器必须满足：

1. `APP_ENV=production` 立即拒绝；
2. 要求显式确认短语 `CONFIRM_DEMO_LOAD=DEMO-20261222`；
3. 执行 `SELECT current_database()` 并核对库名匹配 `_demo`、`_dev`、`_verify` 或 compose 默认演示库；
4. 输出脱敏后的库名、角色与数据来源，禁止打印口令；
5. `DEMO_MODE=true` 只控制前端“演示环境”横幅，不是授权边界，也不能替代加载器闸门；
6. `demo-init` compose 服务必须使用 `profiles: ["demo"]`；`make demo-reset` 的卷删除只能作用于本地 compose 演示项目，不得对共享/开发/生产库执行。

### 4.3 与正式种子的区别

`-seed`/`AUTO_SEED` 仍是产品种子链和管理员引导口令入口；demo 数据集是可选演示资产，不改变默认启动、迁移账本、种子校验或生产哨兵检测。演示账号口令只能来自本地合成数据或显式环境注入，禁止写入真实凭据。

## 5. ACR-12：P0-5 范围与身份

1. P0-5 分三段：**P0-5a** 通知可靠性内核证据核验与并发/租约/fencing/死信/重放测试；**P0-5b** 通用 Webhook 通知渠道；**P0-5c** Slack、Teams 渠道。
2. Webhook/Slack/Teams 是**管理面通知 Provider/渠道**，复用通知策略、模板、投递台账和审计；它们不是 DES-017 §10 的用户个人 IM 两段式绑定。
3. 既有 `/api/v1/webhooks` 是业务事件订阅、Outbox/HMAC 资源；通知 Webhook 可引用同租户 webhook 资源，但不合并表、不强行统一 API 语义。
4. 不回退 `inapp/email/sms`、`/messages/*`、模板、策略、台账或已生成 V34 结构；新增渠道枚举和结构变更必须等待 C2 后 Schema 窗口。
5. 代码存在、单测存在或迁移可生成，均不能关闭 AC-NOTIF-001…008；仍需干净 PostgreSQL 18 并发、租约接管、fencing、死信重放和跨租户证据。

## 6. P1 首批切片边界

### 6.1 B1 / P1-A 身份账号

- **A1（A23/E06）会话可读化与踢出闭环**：复用现有 sessions 路由/表和 ADR-040，不新建会话体系；覆盖 token 传播延迟、最后会话/管理员保护、跨租户过滤和审计。
- **A2（A02）注册项服务端编排加固**：基于 `app_signin_config.signin_items` JSONB 与前端 12 个原子，服务端强制显隐、必填、正则、同意和邮箱域；不做新编辑器。
- **A3（E02）字段级账号策略最小矩阵**：C2 后落 Schema，声明 `visible/editable/required/regex`，扩展 `PATCH /api/v1/auth/profile`；完整 E02 编辑器延后。

### 6.2 B2 / P1-B 入驻、访问策略、策略中心

- **B1（A03/C04）邀请码配额/模式/核销**：C2 后实现 `code_mode=email|code|pattern`、`max_uses`、`used_count`、可选 `pattern/application_id`、revision 与唯一核销表；不得与 Commerce 套餐计量耦合。
- **B2（B06）访问控制盘点与阻断可读化**：复用 `app_network_config` 等既有策略，不造第二套引擎；明确可信代理 XFF 跳数、CIDR、break-glass 批准、独占登录踢旧会话。
- **B3（C05）组织策略中心只读聚合**：可在 C2 前做只读 BFF/app 编排，分组展示当前值、来源、深链和审计链接；不做全局大表单。

### 6.3 B6 / P1-C 审计与安全运营

- **C1（F04）审计脱敏双策略 + 哨兵**：字段名递归与内容正则统一为 `***MASKED***`，覆盖审计 metadata、错误日志和通知 attempts；独立小 PR，不回填历史明文。
- **C2（F01）审计双栏取证**：首期基于 `records.metadata` 与 request/trace ID；请求/响应体留存需 C2 后 Schema 和合规评审。
- **C3（F09）安全态势看板**：只读聚合，复用 `/metrics` 与 ADR-019；跨租户聚合必须经 scopeauthorizer 和集成测试，避免全表扫描。

### 6.4 B4/B8 / P1-D JIT 与运维韧性

- **D0（B05/B09）JIT 规格先行**：在 ADR-025 增量中固化状态机、两级审批、审批人不得自批、时效授权、评估期即判过期、回收作业仅清理、决策快照入审计链和职责分离；未通过安全评审前不写实现代码。
- **D1/D2**：JIT 闭环与决策审计时间线在 C2 后复用 tickets、Casbin/scopeauthorizer 与 outbox。
- **D3/H06 备份恢复**：先只读核对 `backup-and-dr.md`、`rollback.md`、`runbook.md` 的 RPO/RTO、pg_dump/WAL/PITR、Redis 重建、KMS 备份和迁移账本；再在隔离环境真实 `pg_dump -Fc` 演练。禁止对共享/开发库执行破坏性恢复；未演练不得宣称可回滚。

## 7. 后果与未验证边界

**正向**：P0/P1、Plan A 折叠和 C2 后结构增量有统一时序；文档、AC、RTM、ADR 编号和注册表不再传播 ADR-041/045/DBD-008 撞车；排除项防止范围膨胀。

**代价**：部分 P1 切片必须等待 C2；文档中的 AC 多为目标验收，不代表测试通过；演示数据和 Provider/通知安全闸门仍需实现、注册表和真实环境证据。

**未验证边界**：截至本文档批次，未运行干净 PostgreSQL 18 并发/恢复演练、未复跑 F7/F8、未做外部短信/邮件/IM/Webhook 联调，也未执行前端 E2E。开放项关闭仍以 `contracts/registries/open-items.yaml` 的 close condition 和可复现证据为准。

## 8. 复审条件

出现以下情况必须复审本 ADR：C2 折叠范围或迁移顺序变化；ACR-11 演示数据闸门、确认短语或目标库规则需要放宽；ACR-12 通知渠道身份或用户 IM 边界被重新定义；P1 切片提前引入 Schema/安全默认变更；商业化、AI、NCI 或其他显式排除项被用户另行批准进入范围。

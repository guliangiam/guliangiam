# Casdoor 全功能点对标与 GuliangIAM 吸收决策报告

- 报告日期：2026-12-21
- Casdoor 证据基线：仓库当前 HEAD `78b8370`（提交说明：fix: anchor both alternatives of username-with-email regex #6162，2026-12-20），只读分析，未做任何修改
- GuliangIAM 证据基线：工作树 HEAD `43f4ec2`（main，Develop #11），仅新增本报告文件，未改产品代码、未提交、未推送
- 分析方式：仓库结构、源码、路由声明、注册表、Schema 声明、设计文档的静态阅读；未做运行期渗透或漏洞探测（Casdoor 仓库安全规则明确禁止以 AI 扫描方式探测漏洞，本报告是产品与架构对标，不含任何漏洞利用或扫描）
- 证据分级：L1 代码/声明文件直接事实（带相对路径）；L2 注册表/生成物统计；L3 设计文档中的目标态（与"已实现"严格区分）；L4 上一轮会话已核验但本轮沙箱重建后未复验的结论；L5 未验证/外部仓库事实
- 优先级口径：本报告的 P0/P1/P2 是**产品与体验价值优先级**（P0=开箱体验与已裁决设计的收尾；P1=成体系能力补齐；P2=观察/细化）。它与 GuliangIAM 审查手册 `docs/engineering/review-playbook.md` 中缺陷分级的 P0（安全绕过、跨租户泄露、凭据泄露等）不是同一套口径；安全缺口（如 `OPEN-API-108`）按安全流程单独清障，本报告不重复排期、不降低其严重度

---

## 0. 交付修复说明（原报告为什么打不开）

本轮首先定位了上一版报告不可打开的原因，结论如下：

1. **直接原因：原文件已随沙箱重建丢失。** 上一版报告写在 GuliangIAM 仓库工作区内的 `.trae/documents/` 目录（文件名 `2026-12-21-casdoor-product-benchmark.md`，约 503 行）。本轮环境于 2026-12-21 21:50 重建，两个仓库的文件时间戳均为该时刻，`.trae/` 目录未随仓库工作区持久化；实测该路径当前不存在（`No such file or directory`）。这不是 Markdown 编码或表格损坏——文件本身已不在磁盘上，无法再被打开。
2. **结构性原因：`.trae/` 是隐藏目录且被 Git 忽略。** GuliangIAM 仓库 `.gitignore` 中存在 `.trae/` 整体忽略规则（约第 110 行，邻近还有 `.trae-html-share-packages/` 规则）。点开头目录默认不在文件浏览/预览索引中展示，被忽略的过程文件也不会进入任何交付或发布通道；即使沙箱未重建，用户从工作区可见入口也很难定位到它。
3. **修复方式：** 本版按用户指定位置重建为工作区根目录下的两个可见文件——`casdoor-product-benchmark.md` 与 `casdoor-product-benchmark.html`（自包含，无外部 CSS/JS/图片/字体）。同时在 GuliangIAM 仓库的 `artifacts/` 目录保留同名副本作为持久化备份（该目录是注册工作区内的可见目录）。
4. **内容处理：** 上一版的分析框架、36 行维度矩阵、六个专题与证据索引在本版全部保留并压缩重写；同时按要求把决策矩阵扩展为覆盖 10 个域的全功能点清单（见第 5 章，共 130+ 个功能点行），每行给出 Casdoor 证据、本项目现状、差距、四档决策、理由、优先级、工作量与风险依赖。
5. **清洁性：** 本报告正文（MD 与 HTML）不包含计算机协议链接、本地文件协议链接或任何沙箱绝对路径；所有代码证据均使用"Casdoor 仓库"或"GuliangIAM 仓库"前缀的仓库相对路径。文件为 UTF-8 无 BOM。

---

## 1. 执行摘要

### 1.1 总体判断

Casdoor 是一个**功能面极宽、产品化程度高、但架构治理较轻**的开源 IAM/身份+商业+AI 混合产品：单个应用宽表承载 121 个 JSON 字段（`object/application.go` 的 `Application` 结构体），Provider 用一张多态表加一个 1997 行、91 处类型分支的编辑页覆盖约 30 类外部系统（`web/src/pages/ProviderEditPage.tsx`），后端 233 个 `object/*.go`、100 个 `controllers/*.go`、`routers/router.go` 中约 506 处路由注册，前端 105 个页面加 17 个认证页、11 种语言。它的核心竞争力不是底层架构严谨，而是**开箱即用的完整度、登录与 Provider 生态的广度、以及"演示站即可点遍全流程"的产品包装**——包括内置演示数据模板 `init_data.json.template`、新手引导 `web/src/components/common/ConsoleTour.tsx`、应用商店/结账/优惠券/订阅等商业化页面，以及 Agent/A2A/MCP 等新热点入口。

GuliangIAM 走的是另一条路线：Clean Architecture 分层（`domain → app → infra → transport`）、PostgreSQL 唯一升级基线与声明式 Schema 生成（ADR-022）、路由声明生成 OpenAPI（ADR-012）、128 个 Provider kind 注册表、45 个权限资源注册表、14 种前端语言、941 处 HTTP 路由、92 个领域目录，以及隐私 DSAR、四层通知策略、支付渠道 SPI、AI 网关上下文边界（ADR-034/035）等 Casdoor 开源仓并不具备或更弱的企业级治理能力。**在安全模型、租户隔离、密钥管理、迁移治理、隐私合规、通知策略、商业与 AI 的领域拆分上，GuliangIAM 明显领先或架构更正确；真正的差距集中在"产品化封装"：首次启动体验、接入向导、信息密度与空态、帮助与错误文案、以及若干经过市场验证的交互模式。**

### 1.2 决策分布概览

本报告对 10 个域共约 133 个功能点行逐一给出四档决策（精确计数以第 5 章表格实际行为准，校验阶段会统计并在交付说明中复核）：

- **必须吸收（少量，集中在 P0 产品化收尾）：** 不是搬运 Casdoor 代码，而是吸收其被验证的产品模式——统一 Provider 入口的收尾与测试连接、一键可体验的演示 profile 与接入向导、通知渠道中 Slack/Microsoft Teams/通用 Webhook 的适配器补齐、错误与空态文案体系。
- **建议吸收（中等数量，P1 为主）：** 邀请码配额/正则模式、权限申请审批（JIT）闭环、会话与审计的可读化双栏视图、账号中心第三方绑定自助、应用级品牌细项、i18n 术语细度、安全总览看板、MCP 审批交互等。
- **可选观察（数量最多，P2 为主）：** CIBA/PAR/DCR 高级协议、Kerberos/RADIUS 服务端、Canal 数据库同步、商店/结账交互、A2A/Flow/Form 低代码套件、外部多语言 SDK、OTLP 接收等——按真实客户需求与开放项证据逐项裁决，不因为 Casdoor 有就跟进。
- **不吸收（架构与安全基线项）：** SQLite 支持、xorm `Sync2` 自动改表、Provider 单表多态与巨型编辑页、明文客户端密钥列、粗粒度布尔管理员鉴权、账号中心复用 1431 行管理表单、组织/用户余额虚拟货币、把商业/AI 宽表合并进 IAM 核心等。每一项都在第 5、7 章写明具体理由类别（架构冲突 / 安全风险 / 领域不匹配 / 维护成本 / 许可边界）。

### 1.3 与既有设计文档的关系（不重复造轮子）

GuliangIAM 仓库已有多份文档对 Casdoor 做过局部裁决，本报告是它们的**全量索引与产品视角补全**，不覆盖这些结论：

- `docs/design/refactor/blueprint.md` 第 13 章（Casdoor 基线 `80c7d3f`）：已裁决 4 借鉴（单表多态思想→保留 9 张分类表加统一写入；应用级品牌；登录项编排；独立协议目录）与 4 不借鉴（1997 行 ProviderEditPage、1986 行 LoginPage、无分层、无声明式结构源）。
- `docs/design/ux/auth-branding-experience.md`（GL-IAM-DES-015 v1.3.3）：登录与品牌体验、Casdoor 借鉴边界、`GET /api/v1/applications/{id}/login-config` 加 ETag 的建议。注意：代码中已存在匿名发现投影 `GET /api/v1/applications/by-client-id/{clientId}`（`internal/transport/http/api/v1/applications/chi.go` 与 `handler.go` 的 `GetByClientID/GetBySlug`，含敏感字段脱敏哨兵测试），但 DES-015 建议的字面路径与 ETag 未在本轮核实为已实现，引用时区分"建议"与"已实现"。
- `docs/design/ux/profile-information-architecture.md`（GL-IAM-DES-014 v1.1.1）：账号中心 IA、字段可写性矩阵、字段策略端点建议；当前 `web/src/pages/account/` 已有 10 个分区 Section 与 `useAccountPage.ts`。
- `docs/design/ux/provider-unified-entry.md`（GL-IAM-DES-016 v1.0.4）：Provider 唯一入口、七分区（basic/credentials/dynamic/policy/user-mapping/auth-switches/test）与 `provider-fields.yaml`（已由提交 `a4b78f1` 落地，L1/L2 事实）。
- 其他基线：`docs/design/iam/core.md`（GL-IAM-DES-002）、`docs/design/auth/authentication.md`、`docs/design/protocol/protocols.md`、`docs/design/frontend/console.md`、`docs/design/governance/identity-governance.md`。

---

## 2. Top 吸收清单（必须/建议吸收，按优先级）

> 吸收形态说明：**「直接复用功能」**指代码/资产可在遵守 Apache-2.0 许可（保留版权与 NOTICE、标注修改）前提下较直接取用；**「借鉴模式」**指只吸收交互、契约字段、信息架构或产品机制，在 GuliangIAM 既有分层与注册表内重新实现。由于两仓技术栈（beego/xorm/Radix 旧页 vs chi/pgx/Ant Design 6 + 声明式生成）与安全基线差异巨大，本清单几乎全部为「借鉴模式」；可直接复用的主要是可自由引用的术语、文案思路与静态信息结构，不存在整文件搬运。

| 序 | 功能点 | Casdoor 证据（仓库相对路径） | GuliangIAM 现状 | 吸收形态 | 决策 | 优先级 | 工作量 | 主要依赖/风险 |
|---|---|---|---|---|---|---|---|---|
| A1 | 首次启动"5 分钟可点遍"演示体验：一键 compose、演示租户与合成数据、登录页/控制台引导 | `docker-compose.yml`（casdoor + mysql:8.0）、`init_data.json.template`（20 类实体各 1 条）、`web/src/components/common/ConsoleTour.tsx`、`object/organization.go` 的 `EnableTour` | 已有 `docker-compose.yml`（backend/data + PostgreSQL + redis + app）、幂等种子 `db/seeds/V1__guliangiam_seed_init.sql`、启动开关 `-migrate/-seed` 默认关闭且生产哨兵拦截；但缺面向评估者的 demo profile 与接入向导 | 借鉴模式（演示编排 + 向导 IA，不搬 `isDemoMode` 开关） | 必须吸收 | P0 | M | 演示数据必须合成且与生产拦截联动；不得新增种子版本，demo 数据走独立 compose 挂载或显式裁决 |
| A2 | Provider 统一入口收尾：七分区、字段注册表驱动、保存前/保存后测试连接与错误归因 | Casdoor 侧反面与正面样本并存：`web/src/pages/ProviderEditPage.tsx`（1997 行、91 处 `type ===`，证明单页模式失控）；`object/provider.go` 的 `GetMaskedProvider` 与多类型连接字段 | DES-016 七分区与 `contracts/registries/provider-fields.yaml` 已落地；`provider-kinds.yaml` 128 kind（约 123 可路由、5 不可路由）；测试连接分区落地完整度与错误分级本轮未逐项验证 | 借鉴模式（交互与测试分级），实现遵循现有 SPI 与脱敏契约 | 必须吸收 | P0 | M | 外部连通性测试需防 SSRF 与凭据泄漏；测试结果不得回显明文 secret |
| A3 | 通知渠道补齐：Slack、Microsoft Teams、通用 HTTP Webhook、WebPush 等高频海外/通用渠道 | `notification/` 目录 20 个渠道实现（slack、microsoft_teams、discord、google_chat、lark、dingtalk、wecom、telegram、webpush、custom_http 等）；`object/webhook.go` 支持 Type=HTTP/Email/SMS/Notification 与重试字段 | `internal/domain/notifications/channel.go` 闭集 8 渠道（inapp/email/sms/wechat_official/wecom_app/dingtalk/lark/qq）；`provider-kinds.yaml` messaging 46 kind；四层通知策略（`contracts/registries/notification-events.yaml`）与投递域已存在 | 借鉴模式（适配器协议与错误分类），在渠道闭集与 Provider SPI 内新增，不采用 Casdoor 单层 `SendNotification` 无策略做法 | 必须吸收（通用 Webhook/Slack/Teams）；其余按客户排序建议吸收 | P0/P1 | M | 渠道闭集扩展需同步注册表、前端字段与文档生成物；Webhook 需签名、重试与 SSRF 防护 |
| A4 | 统一错误文案分层与空态/加载态体系：错误码→可读信息→下一步动作；列表空态给创建/引导入口 | Casdoor `controllers/base.go` 的 `Response{Status,Msg,Data}`、`controllers/util.go` 的 `ResponseOk/ResponseError/ResponseErrorWithCode` 与 `enableErrorMask2` 遮罩；其文案粒度可从 11 个前端语言包（en 3109 叶子键）反推 | 已有统一错误类型 `internal/platform/errors`、`route.WriteError` 与错误注册表/生成文档；前端有 i18n 门禁，但错误信息到用户动作的映射、空态一致性未见系统性验收 | 借鉴模式（文案结构与空态 IA），不改错误契约 | 必须吸收 | P0 | M | 需产品+测试共建错误文案清单；不能为友好而吞掉错误码与 trace 关联 |
| A5 | 邀请码的配额、使用次数与正则码模式 | `object/invitation.go`：`Invitation{Code,IsRegexp,Quota,UsedCount,Application}`；邀请页支持码池/正则邀请 | `internal/domain/invitations/invitation.go` 为单邮箱邀请：`Email/Code/RoleIDs/GroupIDs/Status/ExpiresAt/InvitedBy` 加四态状态机，**无** Quota/UsedCount/IsRegexp | 借鉴字段与规则模式（配额、核销计数、码格式规则），按声明式 Schema 流程加字段 | 建议吸收 | P1 | M | Schema 变更走 `contracts/schema/*.yaml` → 生成迁移与回滚；并发核销需行锁/唯一约束与测试 |
| A6 | 权限申请单（JIT 访问申请-审批-时效回收） | `object/permission.go` 的 `Permission{Submitter,Approver,ApproveTime,State,ExpireTime}` 与权限审批页面 | 有 `tickets` 域与工单页面、有角色/权限/绑定模型与审计；申请单与权限授予/到期回收是否闭环未验证（需先核 tickets 与 authz 用例） | 借鉴模式（状态机 + 审批 + 过期回收），复用现有工单、Outbox 与审计，不照搬宽表 | 建议吸收 | P1 | L | 涉及授权链路与越权风险，需架构/安全评审、拒绝路径测试与开放项核对 |
| A7 | 会话与审计的"可读化"：UA/IP/地点、最后活跃、单会话踢出；审计双栏取证视图（请求/响应/变更差异，密钥脱敏） | `object/session.go` 的 `SessionInfo{SessionId,CreatedTime,LastActiveTime,ExpireTime,Ip,UserAgent}` 与 `get-sessions/delete-session` 路由；`object/record.go` 的 `Record{Method,RequestUri,Object,Response,StatusCode,Detail,PrevHash,Hash}` 与 `maskSecrets` | 有 `sessions` 页面、账号中心 Logins/Session 分区、`web/src/pages/audit/`（LoginLogs/OperationLogs/ErrorLogs + AuditFilterBar）与 records 域；审计链见 ADR-031（MySQL 边界有开放项） | 借鉴模式（信息架构、双栏 diff、脱敏哨兵），数据取自现有会话/审计域 | 建议吸收 | P1 | M | IP 归属地等外部数据需合规与离线方案；审计详情接口需防越权与二次泄漏 |
| A8 | 账号中心第三方账号绑定/解绑自助与账号合并提示 | Casdoor `web/src/pages/UserEditPage.tsx`（约 1431 行，含 issuer/secretKey 绑定表单项）与社交绑定流程 | `web/src/pages/account/` 已有 ContactBinding 等 Section；`application_provider_bindings` 表与 Provider 绑定域存在；自助解绑的完整规则（最后一种登录方式保护、合并）需核实 | 借鉴交互模式（绑定列表、解绑二次确认、合并风险告知），不借鉴其把所有表单塞进管理端 UserEditPage 的 IA | 建议吸收 | P1 | M | 解绑可能锁死账号，需"至少保留一种验证方式"服务端规则；账号合并属高风险需架构裁决 |
| A9 | 应用级登录/品牌配置的细项补齐与实时预览：暗色 Logo、多背景、favicon、表单偏移/侧栏、条款 | `object/application.go` 品牌字段族（`Logo/LogoDark/Favicon/FormBackgroundUrl(+Mobile/+Dark)/FormBackgroundUrls/FormCss/FormOffset/FormSideHtml/HeaderHtml/FooterHtml/Terms/Privacy` 等）；`web/src/pages/ThemePreviewPage.tsx` | `app_form_config` 已有 18 个配置列（含 custom_css、custom_header、form_css(_mobile)、form_side_html、form_background_url(_mobile)、form_offset、header_html/footer_html、signin/signup/page_html、custom_js、terms/privacy）；有 UiCustomization Tab、LoginPreviewPanel 与 ui-code-templates | 借鉴模式（缺失细项与预览交互）；HTML/JS 注入项必须经 CSP 与租户隔离评审 | 建议吸收 | P1/P2 | S/M | 富文本/自定义 JS 是 XSS 高风险面，需沙箱预览、CSP 与审计；不得为对齐字段而放松安全默认 |
| A10 | 安全总览看板：MFA 覆盖率、失败登录、过期证书、长期未用 Token、Webhook 失败率等分组指标 | `object/get-dashboard-security.go` 的 `GetDashboardSecurity`（users/policies/applications/certs/signins/recent 聚合）与 `object/get-dashboard.go` 的 30 天趋势 | 有 `web/src/pages/system-info/`、recharts 依赖、`/api/v1/system/metrics`；是否已有同类安全看板未在本轮核实 | 借鉴模式（指标分组、卡片下钻、空态），指标口径以现有审计/凭证数据为准 | 建议吸收 | P1 | M | 统计 SQL 不得跨租户泄漏；大数据量需物化/缓存与时间窗限制 |
| A11 | MCP/工具调用的审批、变更记录与回滚交互 | Casdoor 路由：`/api/mcp`、mcp-records/approvals/changes/rollback、`sync-mcp-tool`、`get-mcp-access-token` 与 `mcpself/` 目录 | 有 `mcpservers`、`aigateway`、`llm_api_keys`、`agents`、`gateway` 独立域与页面，ADR-034 划定 IAM/AI/Commerce 上下文边界；审批交互未见 | 只借鉴交互与同意粒度（调用前审批、参数可见、可回滚），实现在 AI 网关上下文内完成 | 建议吸收 | P1 | L | 提示注入与越权工具调用风险；审批不能替代网关鉴权与审计 |
| A12 | i18n 术语细度对照与帮助文案：用成熟语言包反推遗漏场景 | Casdoor `web/src/locales/` 11 语言、en `data.json` 3109 个叶子键、zh 2891；后端 `i18n/locales/` 11 语言 | GuliangIAM 14 语言、en 四个命名空间共约 1174 键，有 `check-i18n-keys.py`、help 描述源与生成器；键数差异部分来自功能范围，不可盲目追平 | 借鉴模式（术语表与场景清单），不复制 JSON 结构；引用译文需遵守 Apache-2.0 署名 | 建议吸收 | P1/P2 | M | 机器翻译需母语审校；zh-CN/zh-TW/en 必须人工保证语义，其余语言按既有回退策略 |

---

## 3. Top 不吸收清单（含具体理由分类）

| 序 | Casdoor 能力/做法 | 证据 | 不吸收的具体理由（类别） | 对 GuliangIAM 的处置 |
|---|---|---|---|---|
| R1 | 内嵌 SQLite 作为开箱数据库之一 | `object/ormer.go` 引入 `modernc.org/sqlite` 与 `lib/pq`，`conf/app.conf` 默认 MySQL | **架构冲突 + 运维风险**：GuliangIAM 以 PostgreSQL 18 为唯一产品与升级基线（AGENTS 不变量、ADR-022/023），MySQL 仅独立方言，GaussDB/KingbaseES 为 PG 复用适配且真实兼容未核实（`OPEN-API-112`）。引入 SQLite 会制造第三套方言、备份/并发/RLS 语义全部分叉 | 不吸收；"零外部依赖快速体验"用 docker compose 一键拉起 PostgreSQL 解决 |
| R2 | xorm `Engine.Sync2` 启动时自动建表/加列 | `object/ormer.go` 的 `CreateTables()` 与 `Engine.Sync2(beans...)`（约 122、636 行） | **架构冲突 + 数据安全风险**：隐式 DDL 无版本、无审查、无配对回滚、无校验和，可能在生产启动时锁表或产生不可回退变更；与 GuliangIAM 声明式 Schema→生成迁移→账本校验和→配对回滚→重放门禁（ADR-022、`check-migrations.sh`）直接冲突 | 不吸收；坚持 `-migrate` 显式开启与迁移 Job 先行 |
| R3 | Provider 单表多态（100+ 可空字段、`ClientSecret varchar(3000)`）加 1997 行/91 分支编辑页 | `object/provider.go` 结构体；`web/src/pages/ProviderEditPage.tsx` | **架构冲突 + 维护成本 + 安全风险**：单表牺牲字段约束与凭据隔离，巨型 switch 页面是已被 GuliangIAM `blueprint.md` 第 13 章明确拒绝的反模式；G 已有 128 kind 注册表、分类表与 DES-016 七分区统一入口 | 不吸收结构；只吸收"类型覆盖广度"与"测试连接心智" |
| R4 | 客户端密钥明文列 + `PreviousClientSecret` 宽列 | `object/application.go`：`ClientId/ClientSecret` 明文、`PreviousClientSecret` 与过期窗口 | **安全风险**：明文落库、无 KMS/信封加密与脱敏契约；G 有 `app_client_secrets` 多密钥、`XxxSet/XxxMasked`、`check-credential-masking.py`、ADR-009 密钥治理 | 不吸收；轮换宽限用多密钥与失效时间表达，不倒退回明文 |
| R5 | 管理面粗粒度布尔鉴权（IsGlobalAdmin/IsAdmin/IsAdminOfOrganization/IsAdminOrSelf） | `controllers/base.go` 约 139-172 行 | **安全风险 + 架构冲突**：角色/资源/动作/条件无法表达，易产生越权；G 有 Casbin 运行模型、scopeauthorizer、可信租户裁决、RLS 与权限注册表（注册表注释明确其不参与运行期裁决，运行模型在 `auth_rbac_models.go`） | 不吸收；继续细化权限点与拒绝路径测试 |
| R6 | 账号中心直接复用 1431 行管理端用户编辑页（`AccountPage` 仅 6 行渲染 `UserEditPage self`） | `web/src/pages/AccountPage.tsx`、`web/src/pages/UserEditPage.tsx` | **体验/IA 债 + 维护成本**：管理视角字段与自助任务混杂，可写性规则靠 `accountItems` 运行时显隐；G 的 DES-014 独立账号中心 IA 与 10 个分区更清晰 | 不吸收复用方式；只吸收 accountItems 字段策略与分组思路 |
| R7 | 组织/用户余额、虚拟货币与余额支付 | `object/organization.go` 的 `OrgBalance/UserBalance/BalanceCredit/BalanceCurrency`；`object/pp/` 的 balance 渠道；`object/order*.go`、`object/transaction*.go` | **领域不匹配 + 资金合规风险 + 架构冲突**：虚拟货币/余额账户涉及储值、对账与审计合规；G 商业域聚焦套餐/订单/支付/订阅/优惠券/交易对账与用量计量（`metering`、`quota_gate`、`pay_recon_items`），不做平台虚拟储值 | 不吸收；计量配额沿用 metering，支付走 ADR-035 渠道 SPI 与对账 |
| R8 | 把商业化全家桶（商店/购物车/市场）与 AI/Agent 宽表合并进 IAM 核心 | `object/product.go`、`plan.go`、`pricing.go`、`order*.go`、`payment.go`、`subscription*.go`、`coupon*.go`；`object/agent.go`、`agent_a2a.go`；`web/src/pages/MarketplacePage.tsx` 等 | **领域不匹配 + 维护成本 + 许可边界未核实**：Casdoor 开源仓同时承载 IAM、电商变现、Agent 平台，边界模糊；其 `ee/` 目录商业许可与 AI 能力范围本轮未核实，直接合并存在许可与维护风险。G 已由 ADR-034/035 划定 IAM/AI/Commerce 上下文边界并有独立域 | 不吸收合并；仅在各自上下文内借鉴交互（结账、A2A 卡片、MCP 审批） |
| R9 | 低代码 Form/Flow/Entry/Integration 套件整体迁入 | `object/form.go`、`flow.go`、`flow_action.go`、`entry.go`、`integration*.go` 及对应页面 | **领域不匹配 + 维护成本**：通用低代码/自动化平台与 IAM 核心是不同产品面，工作流引擎、表单引擎与集成市场的长期维护成本高；G 已有 forms/entries/actions 相关域按既有规划演进 | 不整体吸收；仅观察触发器-步骤-运行历史的编排 UX |
| R10 | 复活 password/implicit 等已被安全最佳实践淘汰的 OAuth grant 到控制台 | Casdoor 应用配置支持 password、token、id_token 等旧 grant（`ApplicationOidcOauthTab.tsx` grant 列表） | **安全风险**：password grant 与 implicit 流程在 OAuth 2.1 与现行 BCP 中已不推荐；G `contracts/registries/grant-types.yaml` 显式将 password/implicit/id_token/token 标记为 `console:false,dcr:false,discovery:false`，活跃 grant 为 authorization_code、client_credentials、device_code、token-exchange、jwt-bearer、refresh_token | 不吸收；保持注册表"可保存即可兑换"的闭集原则 |
| R11 | 以 Casdoor 外部 SDK 仓库作为本项目 SDK | Casdoor `README.md` 约 286-297 行列 Go/Java/Python/Node/PHP/Rust 等 12 个外部 SDK 仓库，本次克隆内不存在这些仓库 | **未验证 + 架构冲突**：外部 SDK 的版本、生成方式、许可证与维护状态均为 L5 文档事实；G 走路由声明生成 OpenAPI（ADR-012/022）与 Scalar API 参考，多语言 SDK 应基于自有 OpenAPI 生成 | 不直接引用；需要时基于自有 OpenAPI 生成并做兼容性测试 |
| R12 | 把 Casdoor 的"组织级约 80 字段宽表"整体照搬为一张组织表 | `object/organization.go` 的 `Organization` 结构体（约 80 个 JSON 字段） | **架构冲突**：策略、品牌、密码、MFA、LDAP/RADIUS/Kerberos、余额、导航等不同变化速率与敏感级别的字段混在一表；G 已按 schema 域拆分为组织、策略、MFA、网络等表并有注册表治理 | 不吸收宽表；借鉴"组织策略分组与继承预览"的产品呈现 |

---

## 4. 分阶段路线建议（产品价值口径）

> 以下为建议路线，不构成对产品代码的修改指令；任何 Schema/注册表/路由变更都需按 GuliangIAM 工程契约走声明层、生成物与门禁，删除/重命名 API、改变安全默认值等需单独批准（AGENTS 不变量 10）。

### P0 — 开箱体验与已裁决设计收尾（建议 1-2 个迭代）

1. **评估者一键体验 profile**（对应 A1、R1）：docker compose 增加 `demo` profile，显式开启迁移与合成种子（复用 `db/seeds` 合成数据纪律，不新增种子版本；若需独立 demo 数据集需单独裁决挂载方式），启动后输出可点击的本地地址与引导；生产环境继续保持哨兵口令 fail-fast 与默认不迁移/不种子。
2. **Provider 统一入口收尾**（A2）：按 DES-016 七分区核对 128 kind 的字段渲染与测试连接；统一测试结果分级（参数校验失败/网络不可达/认证失败/权限不足/成功），全程不回显明文凭据。
3. **通知高频渠道**（A3）：优先通用 HTTP Webhook（含签名、重试、事件选择）、Slack、Microsoft Teams；在 `notifications` 域渠道闭集与 `provider-kinds.yaml` 内扩展，同步事件目录与生成文档。
4. **错误文案与空态专项**（A4）：基于错误注册表梳理 Top 错误码的"发生了什么/用户可做什么/是否需要管理员"三段文案；列表/详情/表单统一空态组件与创建入口；接入 i18n 门禁。
5. **审计可取证性核验**（A7 的 P0 部分）：确认登录/操作/错误三类日志的筛选、详情与脱敏在真实数据下可用（`web/src/pages/audit/`），补齐审计详情中密钥字段的脱敏哨兵测试。
6. **隐私 DSAR 端到端走查证据**：G 已有 `internal/domain/privacy/`（dsar/erase/export/consent）与 `/api/v1/privacy/*` 路由，建议用隔离环境跑通申请-受理-冷却-导出/擦除评审-完成的 E2E 证据并回填开放项，避免"代码存在但未验证"。

### P1 — 成体系能力补齐（建议 2-4 个迭代，按客户优先级排序）

1. 邀请码配额/次数/正则模式（A5，Schema 流 + 并发核销测试）。
2. 权限申请-审批-时效回收闭环（A6，先核 `tickets` 与 authz 现状，再出 spec）。
3. 会话可读化与单设备管理、账号中心绑定/解绑自助与最后登录方式保护（A7/A8）。
4. 组织策略与字段策略的产品化（accountItems 对应 DES-014 §12.2 端点建议；组织策略分组/继承预览）。
5. i18n 术语细度与帮助中心（A12，先做 en/zh-CN/zh-TW 三语人工打磨，其余走生成回退）。
6. Provider 测试连接分级、保存前校验与内联申请帮助（参考 Casdoor 在 Provider 编辑中内嵌申请链接/说明的模式，如 `ee/mcptools/setup.go` 中按类型生成 setup 指引的做法——该路径属 ee 目录，许可与可参考程度需先核实，标 L5）。
7. 安全总览看板（A10）与 Webhook 投递看板/事件目录完善。
8. 备份恢复产品化：先核对 `docs/operations/backup-and-dr.md` 与 `docs/operations/runbook.md` 现状，再补脚本/演练记录（本轮在 `scripts/` 未发现 backup/restore 命名脚本，不能据此断言无备份能力，可能由运维流程或 `deploy/` 承担）。
9. MCP 审批/变更记录交互（A11，在 ADR-034 边界内）。
10. 应用品牌细项与暗色/多背景、应用配置导入导出（A9，含 CSP/预览沙箱评审）。

### P2 — 观察与细化（按明确客户需求/开放项证据启动）

- 高级协议：PAR、CIBA、RAR（authorization details）、Backchannel Logout 完整度、DCR 组织策略；先核对 `contracts/registries` 与 `openapi/openapi.yaml` 再决定。
- 长尾身份源与基础设施协议：Kerberos、RADIUS 服务端、LDAP 服务端/同步向导、Canal 数据库 Syncer、更多社交/实名/IDV 渠道。
- 体验细化：主题实时预览、登录页多背景轮播、术语表、快捷键页（G 已有 `shortcuts` 页，可对比）、系统信息页增强、游客模式策略、组织 SSO 发现 UX。
- 商业/AI 侧观察：海外支付渠道清单与结账/套餐对比交互、A2A 卡片公开与技能声明、Flow/Form 编排 UX、OTLP 指标接收、外部 SDK 基于 OpenAPI 生成。
- 每项 P2 启动前必须满足 AGENTS 不变量 9：有实现、测试或正式裁决支撑才允许关闭对应开放项；未验证的外部 E2E 不得为降低数量而关闭开放项。

### 与安全清障的关系

`OPEN-API-108` 涉及 step-up/持续风险评估在敏感操作上的强制覆盖（ADR-027 的 Target 态），属于安全 P0 清障；本报告在 A13（应用级 step-up 配置 UX）等行仅给产品交互层面的「可选观察」，**不替代、不降级**该安全工作。DPoP 在各 grant 的覆盖缺口在 `open-items.yaml`（约 1350 行）同样处于 open 状态，协议类增强需先对齐这些开放项。

---

## 5. 全功能点决策清单（10 域）

阅读约定：

- 「Casdoor：」前缀路径位于 Casdoor 仓库；「G：」前缀路径位于 GuliangIAM 仓库。
- 决策四档：**必须吸收 / 建议吸收 / 可选观察 / 不吸收**；括号内标注吸收形态：**直接复用**（受 Apache-2.0 约束）或**借鉴模式**（重新实现）。
- 工作量：S ≈ 1-2 人日，M ≈ 1-2 人周，L ≈ 1 人月量级，XL > 1 人月；均为粗估，需 spec 后校准。
- 两仓同名路径（如 `web/src/pages/`）以前缀消歧。

### 5.1 域 A：身份与认证（31 项）

| # | 功能点 | Casdoor 能力与证据 | GuliangIAM 现状与证据 | 差距 | 决策（形态） | 理由 | 优先级 | 工作量/风险依赖 |
|---|---|---|---|---|---|---|---|---|
| A01 | 账号密码登录 | Casdoor：`routers/router.go` 注册 `/api/login`；登录页 `web/src/pages/auth/LoginPage.tsx`（约 1989 行）；组织级密码混淆配置 `object/organization.go`（PasswordObfuscatorType/Key） | G：`contracts/registries/signin-methods.yaml` 含 password 方法；`user_credentials` 存哈希与 `need_update_password`；登录原子由 `web/src/shared/lib/auth-signin-items.ts` 编排 | 无功能差距；G 策略与强制改密更规范 | 不吸收 | 自有凭据与策略链更完整，Casdoor 混淆器属可逆设计，不应模仿 | — | 无 |
| A02 | 自助注册与注册项编排 | Casdoor：`/api/signup`（`controllers/account.go` 的 Signup）；`Application.SignupItems/SigninItems` 字段级编排 | G：`app_signin_config` 表含 `enable_signup`（默认 true）、`signin_items JSONB` 等；`auth-signin-items.ts` 默认 12 个登录原子 | 应用级注册项编排的产品化程度需核对 | 建议吸收（借鉴模式：注册项拖拽/显隐/必填规则的控制台编排与实时预览） | 方向与 DES-015 一致，可复用现有 JSONB 配置与预览面板 | P1 | M；Schema/注册表与前端 registry 联动 |
| A03 | 邀请码（配额/正则/次数） | Casdoor：`object/invitation.go` 的 `Invitation{Code,IsRegexp,Quota,UsedCount,Application}`；邀请码管理页 | G：`internal/domain/invitations/invitation.go` 单邮箱邀请，含 Code/RoleIDs/GroupIDs/四态状态机/过期，无配额、核销次数、正则码 | 缺码池、配额与正则邀请模式 | 建议吸收（借鉴字段与核销模式） | 批量入驻与活动邀请是成熟场景；但 G 单邮箱邀请的状态机更严谨，应在其上扩展而非替换 | P1 | M；Schema 变更走声明层；并发核销需约束与测试 |
| A04 | 忘记/重置密码 | Casdoor：验证码发送 `/api/send-verification-code`、`object/verification.go` 频控；邮件/短信重置 | G：已有验证码登录方法与消息渠道、凭据域；具体重置端点与令牌时效以 auth 路由和 open-items 为准（本轮未逐行核对） | 文案、令牌时效与防枚举体验可对照 | 可选观察（借鉴模式：重置邮件/短信模板与防刷、防枚举文案） | 安全链以自有实现为准，不搬代码 | P2 | S；需先核实现状避免重复建设 |
| A05 | 密码策略（复杂度/过期/历史/盐） | Casdoor：`Organization` 的 PasswordType/PasswordSalt/PasswordOptions/PasswordExpireDays/PasswordHistoryCount | G：`user_credentials` 与 identity schema；细粒度历史密码/过期策略本轮未逐项核实 | 需核实密码历史与过期是否已落地 | 可选观察（先审计现状，再决定是否补策略字段与强制改密联动） | 属合规刚需但禁止凭 Casdoor 字段反推本项目缺口 | P1（核实） | M；涉及凭据表与历史表，需安全评审 |
| A06 | 登录失败锁定/冻结 | Casdoor：应用与组织级登录限制字段（MaxSessions、ExclusiveSignin、IpRestriction 等，失败计数细节未逐行核实） | G：`app_signin_config` 明确含 `failed_signin_limit`、`failed_signin_frozen_time`、`code_resend_timeout` | G 配置显式且进入 Schema，差距小 | 不吸收 | 已有声明式配置；可补控制台说明文案 | — | S（文案） |
| A07 | 图形/行为验证码渠道 | Casdoor：`captcha/` 目录 7 类（default、geetest、hcaptcha、provider、recaptcha、turnstile、aliyun、altcha）；登录页支持 Always/Dynamic/InternetOnly 规则 | G：`provider-kinds.yaml` captcha 类 3 个 kind；登录原子含 Captcha；具体支持厂商以注册表为准 | 海外常见验证码厂商与无感验证覆盖可能较少 | 建议吸收（借鉴适配器模式与动态触发规则），按 Provider SPI 扩 hCaptcha/Turnstile/Altcha | 渠道扩展符合注册表治理；动态规则需与风险决策对齐 | P1 | M；外部服务隐私合规与降级路径 |
| A08 | 邮箱/短信验证码登录 | Casdoor：`Application.EnableCodeSignin`；`object/verification.go` 的 IsAllowSend（IP+用户+类型+重发间隔）；Verification 列表页 | G：`verificationCode` 登录方法；`code_resend_timeout`；messaging 46 kind；四层通知策略与频控 | G 渠道与策略模型更完整 | 不吸收 | 现有通知策略 L1-L4 优于 Casdoor 单层频控 | — | 无 |
| A09 | TOTP 二次验证 | Casdoor：`object/mfa_totp.go`；`web/src/pages/MfaSetupPage.tsx` 与 `components/auth/mfa/` | G：`web/src/pages/account/MfaSection` 与 `pages/mfa/`；`user_mfa_config.preferred_mfa_type`、`mfa_accounts` | 基本对齐 | 不吸收 | 已有域与页面；保持安全测试 | — | 无 |
| A10 | 短信/邮件 MFA | Casdoor：`object/mfa_sms.go` | G：通知渠道闭集 + `mfa_accounts`/`mfa_items` 配置 | 渠道广度可随 A3 提升 | 不吸收（能力已有）；渠道扩展见 A3 | 复用通知域，不另建发送链 | — | 无 |
| A11 | Push/RADIUS MFA | Casdoor：`mfa_push.go`、`mfa_radius.go`；独立 `radius/` 服务端与 RadiusClient 管理页；配置 `radiusServerPort=1812`、`radiusSecret` | G：`user_mfa_config` 含 `mfa_radius_*`、`mfa_push_*` 列（配置侧）；是否有 RADIUS 服务端本轮未发现 | G 偏客户端/配置，Casdoor 含协议服务端 | 可选观察 | RADIUS 服务端是独立协议运维面，仅在明确企业客户需求时立项 | P2 | L；协议测试与密钥管理成本高 |
| A12 | 信任设备/记住 MFA | Casdoor：`object/mfa_remember.go`；`Organization.MfaRememberInHours` | G：`user_mfa_config.mfa_remember_deadline` 字段 | 模型对齐 | 不吸收 | 已有期限字段；需验证撤销路径 | — | 测试投入 |
| A13 | 应用级 Step-up MFA 配置 | Casdoor：`Application.EnableStepUpMfa`、`StepUpMfaTypes`、`StepUpExpireInSeconds`、`RequirePasskeyForApproval`、`object/mfa_step_up.go` | G：`internal/app/auth/step_up.go` 与 ADR-027 风险化 step-up；`OPEN-API-108` 明确敏感操作强制覆盖未闭环 | Casdoor 配置简单直接；G 架构更先进但覆盖未完成 | 可选观察（只借鉴应用级类型/有效期的控制台 UX）；安全闭环按 OPEN-API-108 推进，本报告不重排 | 风险引擎路线优于静态开关，但不能把规划当事实 | P2（UX）；安全清障另计 P0 | M；依赖 OPEN-API-108 与风险阈值定标 |
| A14 | WebAuthn/Passkey | Casdoor：`Application.EnableWebAuthn`；路由 `/api/login/webauthn/*`；`RequirePasskeyForApproval` | G：`webauthn` 登录方法；账号中心 `PasskeysSection` | 对齐，G 自助管理 IA 更清晰 | 不吸收 | 已有；关注同步通行密钥与设备丢失恢复体验 | — | 测试矩阵 |
| A15 | 无密码魔法链接（Magic Link） | Casdoor：路由表未见独立 magic-link 端点（L1 未命中）；邮箱验证码登录（EnableCodeSignin）覆盖相近体验；是否存在于 ee 未验证 | G：`signin-methods.yaml` 11 个方法中无 magic 键，注册表 grep magic/passwordless 无命中 | 双方开源层均未见成熟魔法链接 | 可选观察 | 先做客户需求与安全评估（链接转发、域名绑定、一次性、时效），不为追新立项 | P2 | M；邮件到达率与链接泄漏风险 |
| A16 | 社交登录渠道广度 | Casdoor：`idp/` 31 个文件、`idp/provider.go` 26 个类型分支（GitHub、Google、微信、钉钉、Lark、QQ、微博、抖音、支付宝、Facebook、X、LinkedIn、Telegram、ADFS、Azure AD B2C、Okta、Gitea、GitLab、百度、B站、快手、微信移动端、小程序、企业微信等） | G：`provider-kinds.yaml` 128 kind（legacy 64、messaging 46、storage 9、captcha 3、logs 3、faceid 1、scan 2）；登录方法含 wechat/dingtalk/lark | 海外社交与中国内容平台覆盖清单可能少于 Casdoor | 可选观察（渠道清单逐项比对，按目标客户优先级经 Provider SPI 补齐） | 不搬 `idp` 单包与 OAuth 流程耦合；每渠道需独立凭据与测试 | P1/P2 | 每渠道 S-M；凭据与合规审查 |
| A17 | 企业 IdP 联合（OIDC/SAML/ADFS/Azure/Okta） | Casdoor：`object/provider.go` 的 Metadata/IdP/IssuerUrl/SAML 签名开关；`idp/` 企业类型 | G：应用 OIDC/SAML 配置表、`application_provider_bindings`、CAS 登录方法、协议文档 | 核心能力均有；元数据导入与连接模板 UX 可对照 | 可选观察（借鉴模式：元数据 XML/URL 导入、端点自动填充、证书到期提示） | 协议实现以自有为准 | P1 | M；SAML 互操作测试矩阵 |
| A18 | CAS 协议 | Casdoor：`controllers/cas.go`、`web/src/pages/auth/CasLogoutPage.tsx` | G：`cas` 登录方法与协议域（AGENTS 速览列明 CAS） | 对齐 | 不吸收 | 已有协议实现与错误契约 | — | 无 |
| A19 | LDAP 认证与目录服务 | Casdoor：独立 `ldap/` 服务端目录、`object/ldap*.go`、`web/src/pages/LdapSyncPage.tsx`、组织 LDAP 配置、默认端口 389/636 | G：`ldap` 登录方法；`internal/domain/syncers/`；是否提供 LDAP 服务端未验证 | Casdoor 含 LDAP 服务端与同步页 | 可选观察（同步向导 UX 优先；服务端按客户需求） | 目录服务运维与兼容性成本高 | P2 | L；需真实目录互操作 |
| A20 | SCIM 自动置备 | Casdoor：路由 `/scim/*` 统一进入 `RootController.HandleScim`，实现位于 `scim/` | G：AGENTS 速览列明 SCIM；transport 有 `WriteSCIMError/WriteSCIMErrorWithType` 专用错误契约；端点完整度本轮未逐路由核对 | G 错误契约更严格；资源映射 UX 未知 | 不吸收（协议与错误体系自有）；可选观察 SCIM 资源映射/冲突报告交互 | 需以路由与测试证据核实覆盖度，禁止只凭文档宣称 | P2（UX） | M；需真实 IdP 联调 |
| A21 | Kerberos/SPNEGO | Casdoor：`object/kerberos.go`；组织 Kerberos 配置 | G：本轮未发现对应域或配置（未验证是否在规划中） | 可能缺失 | 可选观察 | 适用内网/政企窄场景，依赖 KDC 与密钥管理 | P2 | L；需求验证后再立项 |
| A22 | OAuth 授权类型覆盖（含 PAR/CIBA/DCR） | Casdoor：`oauth_par_ciba.go`（PAR、CIBA）、`oauth_dcr.go`（DCR）；路由含 access_token、refresh、introspect、revoke、par、ciba-*、device、webauthn 等 | G：`grant-types.yaml` 活跃 6 grant（authorization_code、client_credentials、device_code、token-exchange、jwt-bearer、refresh_token）；password/implicit/id_token/token 显式停用；DCR 在 grant 注册表有 dcr 标记；PAR/CIBA 未见注册 | 高级授权协议覆盖较少；旧 grant 治理更正确 | 可选观察（PAR/CIBA 按金融/合规客户需求评估）；明确不吸收 password/implicit 回潮（见 R10） | 高级协议实现与安全测试成本高，需开放项证据 | P2 | L；依赖安全评审与互操作测试 |
| A23 | 会话管理（多设备/IP/UA/踢出/并发上限） | Casdoor：`object/session.go` 的 Session 与 SessionInfo（SessionId/CreatedTime/LastActiveTime/ExpireTime/Ip/UserAgent）；`/api/get-sessions`、`/api/delete-session`；`MaxSessions/InactiveTimeoutMinutes/EnableSlidingSession/ExclusiveSignin` | G：`web/src/pages/sessions/`、账号中心 Logins/Session 分区；`app_signin_config.enable_signin_session`；会话字段丰富度未逐项核对 | 可读化（UA 解析、地点、最后活跃）与踢出交互可提升 | 建议吸收（借鉴模式：会话卡片、当前设备标记、单设备/全部踢出、并发策略提示） | 数据模型已有，主要是查询投影与前端 | P1 | M；踢出需与 token 撤销/缓存一致 |
| A24 | Token 策略与在线 Token 管理 | Casdoor：Application 的 TokenFormat/TokenSigningMethod/TokenFields/TokenAttributes/ExpireInHours/RefreshExpireInHours/DisableRefreshRotation/CookieExpireInHours；`/api/get-tokens`、`/api/get-token`、`/api/delete-token`；TokenListPage | G：`app_oauth_config`、`app_client_secrets`、`tokens` 页面、`internal/app/tokens/`；DPoP 仅部分 grant 覆盖（open-items 约 1350 行） | 自定义 claims 的控制台编排与 token 列表可读性可对照 | 可选观察（借鉴字段分组与时效策略 UX）；DPoP 缺口按开放项推进 | 不搬 TokenAttributes 自由 JSON，避免 claim 注入风险 | P1/P2 | M；协议安全测试 |
| A25 | 用户同意授权（Consent） | Casdoor：`controllers/consent.go` 的 GrantConsent/RevokeConsent；`web/src/pages/auth/ConsentPage.tsx` | G：账号中心 ConsentsSection；`internal/domain/privacy/consent.go` 与 `/api/v1/privacy/consents`、`/consents/{purpose}/withdraw` | G 同意模型与目的限定、撤回、DSAR 联动更完整 | 不吸收 | 自有隐私域领先；可借鉴同意页的 scope 分组展示 | — | S（UX） |
| A26 | 第三方账号绑定/解绑 | Casdoor：`UserEditPage.tsx` 约 939-1051 行的应用/账号 issuer/secretKey 绑定表单项；社交回调自动绑定 | G：账号中心 ContactBindingSection；`application_provider_bindings`；绑定/解绑用例规则未逐项核实 | 自助化与"最后登录方式保护"可能不足 | 建议吸收（借鉴交互与二次确认；服务端必须保留至少一种验证方式） | 账号合并/误解绑可致锁号，属高风险 | P1 | M；需服务端规则与回归 |
| A27 | 访客（Guest）登录 | Casdoor：存在游客/匿名相关配置（具体字段本轮未核实，标 L5） | G：`app_signin_config.enable_guest_signin` 默认 false | G 默认关闭的安全默认值正确 | 不吸收（保持显式可选、默认关闭） | 匿名身份与审计归因复杂 | — | 无 |
| A28 | 扫码登录/设备流登录 | Casdoor：`components/auth/DeviceLoginPanel.tsx`、微信二维码面板、`QrCodePage`；device_code grant | G：`qrcode`、`deviceLogin` 登录方法；`pages/device/`；device_code grant 已注册 | 对齐 | 不吸收 | 已有；关注二维码时效与轮询安全 | — | 测试 |
| A29 | 人脸识别/实名核身 | Casdoor：`idv/` 3 个渠道（aliyun、jumio、provider） | G：`faceId` 登录方法、ADR-033 Face ID SPI、provider-kinds faceid 类、账号中心 FaceIdSection、RealNameSection | G 有明确 SPI 与账号中心扩展 | 不吸收（架构领先）；可选观察 IDV 厂商适配器 | 生物特征合规要求高，遵循自有 SPI | P2 | M/渠道 |
| A30 | 风险自适应/设备信任/企业策略 | Casdoor：`Organization.SecurityPolicy/EnterprisePolicy/DeviceTrust` JSON 字段 | G：ADR-027 风险化 step-up、`pages/risk/`、`pages/device/`、设备与会话数据 | G 领域化与决策链更完整；Casdoor 是 JSON 配置袋 | 不吸收 | 配置袋缺乏校验与执行点一致性 | — | 无 |
| A31 | 账号自助注销与数据导出 | Casdoor：`controllers/account.go` 未见自助导出/注销函数（L1 未命中）；`/api/delete-user` 为管理面删除（`controllers/user.go` DeleteUser）；GDPR 字样仅 `object/ormer.go` 一处（L5 未验证） | G：`internal/domain/privacy/` 的 dsar/erase/export/consent 与冷却期；路由含 exports、dsar、erase-review、transition、overdue | G 明显领先：有申请-冷却-评审-状态机 | 不吸收（保持领先并补 E2E 证据） | 合规能力是 G 的差异化卖点，应验证而非倒退 | P1（证据） | M；隔离环境 E2E 与证据归档 |

### 5.2 域 B：授权（9 项）

| # | 功能点 | Casdoor 能力与证据 | GuliangIAM 现状与证据 | 差距 | 决策（形态） | 理由 | 优先级 | 工作量/风险依赖 |
|---|---|---|---|---|---|---|---|---|
| B01 | RBAC 角色与嵌套/组继承 | Casdoor：`object/role.go` 的 `Role{Users,Groups,Roles,Domains,IsEnabled,SourceGroups}`，角色可嵌套并绑定组/域 | G：authz 域角色与绑定、ReBAC、`web/src/pages/` 角色页（具体嵌套语义以 authz schema 为准） | 角色继承与组授权的可视化可提升 | 可选观察（借鉴模式：角色关系图与"用户经哪些组/角色获权"溯源） | 模型以自有 Casbin/ReBAC 为准 | P1/P2 | M；权限计算性能与缓存 |
| B02 | ABAC 条件策略 | Casdoor：`object/permission.go` 的 `Conditions` 字段 | G：scopeauthorizer、ReBAC 与条件能力（条件表达完整度未逐项核实） | 条件构造器 UX 可能较弱 | 可选观察（借鉴模式：可视化条件构造与求值预览） | 条件语言需可分析、可测试，不做自由表达式 | P2 | L；策略求值测试 |
| B03 | Casbin 模型/适配器/Enforcer 管理 | Casdoor：`object/model.go`（ModelText + Casbin model）、`object/adapter.go`、enforcer 管理；`ModelListPage/ModelEditPage`；演示数据含 models/adapters/enforcers | G：运行模型 `internal/transport/http/api/v1/auth/auth_rbac_models.go`；`internal/domain/adapters/`；`web/src/pages/models/` | 概念对齐；G 明确注册表不参与运行裁决 | 不吸收 | G 区分运行期模型与管理注册表，边界更清晰 | — | 无 |
| B04 | 权限资源/动作/效果登记 | Casdoor：`Permission{ResourceType,Resources,Actions,Effect}` 与 Resource 模型 | G：`contracts/registries/permissions.yaml` 45 个资源条目（头部注释说明仅登记、PEP 按 method+路径首段裁决）；查询侧 `internal/app/auth/permissions_query.go` | 治理思路不同：G 更强调事实源边界 | 不吸收 | 避免 Casdoor 管理模型与执行耦合、注册表与运行模型漂移 | — | 无 |
| B05 | 权限申请/审批/过期（JIT） | Casdoor：`Permission{Submitter,Approver,ApproveTime,State,ExpireTime}` 与审批页面、审批通知 | G：有 `tickets` 域与工单页；权限授予/到期回收闭环未验证 | 缺申请-审批-时效授权闭环的可能性高 | 建议吸收（借鉴状态机与到期回收模式，复用 tickets/outbox/审计） | JIT 与最小权限是企业 IGA 高频需求；必须防越权审批与提权 | P1 | L；架构+安全评审、拒绝路径与回收作业测试 |
| B06 | 应用访问控制（IP/邮箱域/独占/会话上限） | Casdoor：Application 的 `IpWhitelist/IpRestriction/MaxSessions/EnableExclusiveSignin`；Organization 的 `IpWhitelist`、`BlockedEmailDomains`、`BlockDisposableEmails`、`EnableExclusiveSignin` | G：`app_network_config` 表承载网络限制；组织/注册策略字段分布在 identity schema（邮箱域拦截等需逐项核对） | 策略模板与控制台说明可能分散 | 建议吸收（借鉴模式：访问条件分组、阻断原因可读化、一次性邮箱/域名黑名单开关） | 先核 schema 避免重复；IP 匹配需考虑代理头可信链 | P1 | M；可信代理与绕过测试 |
| B07 | 管理面鉴权模型 | Casdoor：`controllers/base.go` 的 IsGlobalAdmin/IsAdmin/IsAdminOf/IsAdminOfOrganization/IsAdminOrSelf 粗粒度布尔 | G：Casbin + scopeauthorizer + 可信租户（TrustedOrganizationID）+ 显式 organization_id 过滤 + RLS + 权限注册表 | G 明显更严格 | 不吸收（明确反模式，见 R5） | 粗粒度布尔无法表达资源/动作/条件，易跨租户 | — | 持续安全测试 |
| B08 | 委托管理/委派审计 | Casdoor：`routers/delegated_admin_filter.go`（16 个过滤器之一） | G：多租户 scope 与平台/租户管理员模型；委托管理能力未验证 | 可能缺细粒度委托 | 可选观察 | 委托需时限、范围与审计，属 IGA 治理 | P2 | L |
| B09 | 授权决策审计与审批留痕 | Casdoor：Permission 审批人/时间/状态 + Record 审计 | G：审计域 + Outbox + 操作日志页；审批留痕若做 B05 需同步设计 | 与 B05 联动 | 建议吸收（借鉴审批时间线与决策理由字段） | 审计不可被租户管理员篡改 | P1（随 B05） | M |

### 5.3 域 C：租户与组织（9 项）

| # | 功能点 | Casdoor 能力与证据 | GuliangIAM 现状与证据 | 差距 | 决策（形态） | 理由 | 优先级 | 工作量/风险依赖 |
|---|---|---|---|---|---|---|---|---|
| C01 | 多组织/多租户 | Casdoor：`object/organization.go` Organization；Application/User 归属 Organization；Owner/Name 双主键 | G：多租户模型 + 可信租户上下文 + 仓储显式过滤 + PostgreSQL RLS（MySQL 无 RLS 需显式过滤） | G 租户隔离治理更严格 | 不吸收 | 双主键与应用层过滤不足以替代 RLS/可信上下文 | — | 无 |
| C02 | 部门树 | Casdoor：`object/group.go` 的 `Group{DisplayName,Manager,ContactEmail,Type,ParentId,ParentName,IsTopGroup}` 树形结构 | G：`web/src/pages/groups/` 与组织部门模型（identity schema） | 树管理与负责人字段 UX 可对照 | 可选观察（借鉴模式：部门树拖拽、负责人/联系邮箱、层级选择器） | 数据模型以自有 groups 域为准 | P2 | M；层级循环与移动子树规则 |
| C03 | 组成员管理 | Casdoor：Group 与 Role.Users/Groups 关联 | G：groups 域与成员关系 | 对齐 | 不吸收 | 已有 | — | 无 |
| C04 | 成员邀请入驻 | 同 A03（邀请码/配额/正则） | 同 A03（单邮箱邀请状态机） | 同 A03 | 建议吸收 | 同 A03 | P1 | M |
| C05 | 组织级策略聚合（密码/MFA/会话/品牌/语言/导航） | Casdoor：Organization 约 80 字段，含 MfaItems、AccountItems、ThemeData、Languages、NavItems、UserNavItems、WidgetItems、CountryCodes 等 | G：策略分散于 identity/authz schema 与注册表，前端有组织编辑页与主题编辑器 | G 结构化更强；管理员"一页看懂组织策略全貌"的体验可能不足 | 建议吸收（借鉴模式：策略中心分组、继承/覆盖预览、变更影响提示） | 不合并宽表（见 R12），只做只读聚合视图与分组导航 | P1 | M；聚合查询与权限控制 |
| C06 | 组织品牌与主题 | Casdoor：`Organization.ThemeData`；应用级品牌字段族；`ThemePreviewPage` | G：`web/src/pages/theme-editor/`、`app_form_config` 品牌列、DES-015 | 暗色主题、预览与多端适配细项可对照 | 建议吸收（借鉴实时预览与主题令牌导出模式） | 遵循 Ant Design 6 token 体系，不引入第二套主题运行时 | P2 | M |
| C07 | 组织 SSO 发现/域名识别 | Casdoor：`UseOrganizationIssuer` 等组织 issuer 配置；未见成熟的邮箱域名→组织发现产品（未验证） | G：有 org-domains 相关域（域名验证）与应用 slug/ clientId 匿名发现投影（`applications/handler.go` GetBySlug/GetByClientID） | G 域名验证模型更完整；登录页发现 UX 可提升 | 可选观察（借鉴模式：输入邮箱后识别企业 IdP、域名验证状态提示） | 发现端点需防租户枚举，做速率限制与模糊响应 | P1 | M；防枚举/防钓鱼 |
| C08 | 跨组织共享应用/外部用户组 | Casdoor：Application 的 `IsShared/ExternalUsers/ExternalGroups` | G：ADR-039 IAM/AI/Commerce 上下文边界；跨租户共享与外部身份联邦能力以 ADR-026 等为准，本轮未完整核实 | 跨租户共享是高风险复杂能力 | 可选观察 | 跨租户数据流、审计与同意需专门架构裁决，不做默认开启 | P2 | XL；安全与合规评审 |
| C09 | 租户配额（对象计数与余额） | Casdoor：`conf/app.conf` quota 配置（organization/user/application/provider 各 -1 不限）；组织余额字段 | G：`internal/domain/metering/`、`quota_gate.go`、quota 模型与订阅联动 | G 配额与计量/订阅闭环更强；Casdoor 仅简单计数加虚拟余额 | 不吸收（余额部分见 R7） | 配额应来自套餐与计量，而非硬编码配置 | — | 无 |

### 5.4 域 D：应用与 Provider（15 项）

| # | 功能点 | Casdoor 能力与证据 | GuliangIAM 现状与证据 | 差距 | 决策（形态） | 理由 | 优先级 | 工作量/风险依赖 |
|---|---|---|---|---|---|---|---|---|
| D01 | 应用注册与配置聚合 | Casdoor：`object/application.go` 的 Application 约 121 个 JSON 字段；应用编辑已拆为 `web/src/components/application/` 12 个 Tab 加预览 | G：`contracts/schema/20_identity.yaml` 中 applications 加 10 余张子配置表（oauth/saml/network/signin/form/secret/jwks 等）；`web/src/pages/applications/tabs/` 同构 Tab 与 LoginPreviewPanel | 信息架构已对齐且 G 持久化更规范 | 不吸收宽表；继续打磨 Tab 与预览 | 宽表是 R 类架构反模式 | — | 无 |
| D02 | 回调地址与授权类型 | Casdoor：`RedirectUris []string`、`GrantTypes`；OIDC Tab 列 12 类 grant | G：`app_oauth_config` 与 `contracts/registries/grant-types.yaml` 单一事实源（含 console/dcr/discovery 三场景标记与生成物） | G 注册表治理更严格 | 不吸收 | "可保存即可兑换"原则防止配置与运行不一致 | — | 无 |
| D03 | SAML 配置族 | Casdoor：`EnableSamlCompress/SamlC14n10/EnableSamlPostBinding/EnableSamlAssertionSignature/UseEmailAsSamlNameId/SamlNameIdTemplate` 等 | G：`app_saml_config` 表与 `applications/tabs/Saml*`；具体字段覆盖度需逐列比对 | 签名规范化、NameID 模板等细项可能不全 | 可选观察（借鉴字段清单做差异核对），缺项走 Schema 流补齐 | SAML 互操作依赖真实 IdP 联调 | P1 | M；互操作测试 |
| D04 | 证书生命周期 | Casdoor：`object/cert.go` 证书模型与 Cert 管理页，应用引用 Cert | G：`app_client_certificates` 表、证书域与 `web/src/pages/crypto-inventory/`（CryptoInventoryPage） | G 有加密资产盘点，治理更强 | 不吸收；可借鉴到期提醒与详情展示 | 私钥必须脱敏并走密钥治理 | — | 测试 |
| D05 | 客户端密钥与轮换 | Casdoor：`ClientSecret` 明文列、`PreviousClientSecret` 与过期窗口 | G：`app_client_secrets` 多密钥、KMS/信封加密、`XxxSet/XxxMasked` 脱敏、轮换审计（ADR-009 方向） | G 明显更安全 | 不吸收（见 R4） | 明文落库不可接受 | — | 无 |
| D06 | JWKS 与 JWKS URI | Casdoor：以 Cert 公私钥承载签名 | G：`app_client_jwks`、`app_client_jwks_uris` 表 | G 原生支持 JWKS 轮换与外部 URI | 不吸收 | 符合 OIDC 标准客户端密钥发布 | — | 无 |
| D07 | Provider 统一模型与编辑入口 | Casdoor：`object/provider.go` 单表多态（Category/Type/SubType/Method 加 100 余可空字段）；`ProviderEditPage.tsx` 约 1997 行、91 处 `type ===` | G：`provider-kinds.yaml` 128 kind、分类表、DES-016 七分区统一入口与 `provider-fields.yaml` 字段驱动（已落地） | G 架构与可维护性领先；入口收尾与测试完整度待验收 | 必须吸收其"统一心智与类型覆盖"的产品模式（借鉴模式，非代码）；拒绝单表与巨型页 | blueprint §13 已裁决 | P0 | M；见 A2 |
| D08 | Provider 凭据脱敏 | Casdoor：`GetMaskedProvider` 对 ClientSecret 等返回 `***`（Email 类别保留 ClientSecret2 等例外） | G：凭据脱敏契约 `XxxSet`+`XxxMasked` 与 `scripts/check-credential-masking.py` 门禁 | G 已制度化且有自动化门禁 | 不吸收 | 例外字段需在 G 契约中显式审查 | — | 无 |
| D09 | Provider 测试连接 | Casdoor：Provider 编辑页内含测试/保存交互（具体函数本轮未逐行定位，标 L4） | G：DES-016 七分区含 test；落地覆盖与错误归因分级未逐项验证 | 测试覆盖与错误可读性是真实差距风险 | 建议吸收（借鉴模式：保存前格式校验、保存后探活、错误分类与修复建议、不回显密钥） | SSRF、超时与凭据泄漏防护 | P0 | M；网络沙箱与审计 |
| D10 | Provider 类型广度（社交/企业/短信/存储/支付） | Casdoor：`idp/` 26 类、`notification/` 20 渠道、`storage/` 11 类、`pp/` 13 支付、`captcha/` 7 类 | G：provider-kinds 128 kind（legacy/messaging/storage/captcha/logs/faceid/scan 分组）；支付走 ADR-035 SPI；通知 8 渠道闭集 | 部分海外渠道与存储/支付厂商清单可对照补齐 | 可选观察（按客户优先级，经注册表与 SPI 扩展） | 不追求数量对等；每个适配器需维护与测试 | P1/P2 | 每渠道 S-M |
| D11 | 登录/注册页品牌定制 | Casdoor：Logo/LogoDark/Favicon/多背景（含 Mobile/Dark/数组轮播）、HeaderHtml/PageHtml/SignupHtml/SigninHtml/FooterHtml、FormCss/FormCssMobile/FormOffset/FormSideHtml、ThemeData、条款与隐私链接 | G：`app_form_config` 18 列覆盖 custom_css、custom_header、form_css(_mobile)、form_side_html、背景图(_mobile)、form_offset、header/footer_html、signin/signup/page_html、custom_js、terms/privacy；UiCustomization Tab 与 LoginPreviewPanel | 大部分能力已对齐；暗色 Logo、favicon、多背景轮播等细项可能缺 | 建议吸收（细项字段与预览，走 Schema 流） | HTML/JS/CSS 注入面需 CSP、预览沙箱与审计；custom_js 风险尤其要评审 | P1/P2 | M；安全评审 |
| D12 | 应用配置导入/导出 | Casdoor：应用编辑 ImportExport Tab（JSON 导入导出） | G：应用 Tab 清单中未见 ImportExport（有 OpenAPI 与生成类型）；配置迁移能力未验证 | 租户间/环境间搬运应用配置可能不便 | 建议吸收（借鉴模式：脱敏导出、差异预览、导入校验与错误定位） | 导出必须去除密钥与敏感回调；防批量篡改 | P2 | M |
| D13 | 动态客户端注册（DCR）策略 | Casdoor：`Organization.DcrPolicy` 与 `controllers/oauth_dcr.go` | G：grant-types 注册表有 dcr 标记；存在 DCR 端点与闭集校验（open-items 提及）；组织级 DCR 策略未验证 | 组织级注册策略（允许 grant/scope/认证方式/初始令牌）可能不足 | 可选观察 | DCR 是开放注册面，需严格鉴权、速率限制与审计 | P2 | M/L |
| D14 | 工作负载联邦与高级授权细节 | Casdoor：`FederatedCredentials`、`AuthorizationDetailsTypes`（RAR）、`MaxDelegationDepth`、`BackchannelLogoutUri` | G：ADR-026 工作负载身份联邦；app 配置与协议域；RAR/委托深度/backchannel logout 覆盖未逐项核实 | 高级联邦与登出互操作细节待核 | 可选观察（先做协议覆盖审计，再按客户需求补） | 不得在 OpenAPI/文档宣称未实现能力 | P2 | L |
| D15 | 外部密钥保管库（Vault）集成 | Casdoor：`Application.VaultProviders`；Provider 的 `EnableVault/VaultScopes` | G：platform/crypto 与 KMS 抽象；外部 Vault 适配器未验证 | 可能缺客户自管密钥集成 | 可选观察 | 密钥边界与故障降级复杂，属企业部署选项 | P2 | L；运维与安全评审 |

### 5.5 域 E：用户中心（12 项）

| # | 功能点 | Casdoor 能力与证据 | GuliangIAM 现状与证据 | 差距 | 决策（形态） | 理由 | 优先级 | 工作量/风险依赖 |
|---|---|---|---|---|---|---|---|---|
| E01 | 个人资料查看/编辑 | Casdoor：`web/src/pages/AccountPage.tsx` 仅 6 行，直接渲染 `UserEditPage` 的 self 模式（该文件约 1431 行）；字段显隐由 Organization.AccountItems（Name/Visible/ViewRule/ModifyRule/Regex/Tab）控制 | G：`web/src/pages/account/AccountProfileSection.tsx` 与 `useAccountPage.ts`；DES-014 字段可写性矩阵 | G 的 IA 与 Controller/View 分离更可维护 | 不吸收复用方式；建议吸收字段策略产品化（见 E02） | 巨型表单是 IA 债 | — | 无 |
| E02 | 字段级可见/可改/校验策略 | Casdoor：`object/organization.go` 的 `AccountItem{Name,Visible,ViewRule,ModifyRule,Regex,Tab}` 与 `AccountMenu`（Horizontal/Vertical）；UserEditPage 按 accountItems 渲染 | G：DES-014 §12.2 字段策略端点建议；组织有 account items 类配置（`20_identity.yaml` 中 `mfa_items` 等同族 JSONB，account_items 需以 schema 实际命名为准） | 策略端点与控制台编排可能未完全落地 | 建议吸收（借鉴模式：字段矩阵、正则校验、分区与菜单方向配置） | 必须服务端强制，不能仅前端隐藏 | P1 | M；Schema/端点/前端/测试联动 |
| E03 | 修改密码 | Casdoor：UserEditPage 内密码区 | G：`account/PasswordSection.tsx`；强制改密标志与哨兵拦截 | 对齐 | 不吸收 | 自有凭据策略 | — | 无 |
| E04 | MFA 自助设置 | Casdoor：MfaSetupPage 与 `components/auth/mfa/` | G：`account/MfaSection.tsx` 与 `pages/mfa/MfaSetupPage` | 对齐 | 不吸收 | 已有 | — | 测试 |
| E05 | Passkey 管理 | Casdoor：WebAuthn 注册/登录与审批要求 | G：`account/PasskeysSection.tsx` | 对齐 | 不吸收 | 已有 | — | 测试 |
| E06 | 登录会话与设备 | Casdoor：SessionInfo 列表、IP/UA、删除会话 | G：`account/Session*Section`、`account/LoginsSection`、`pages/sessions/` | 可读化与远程踢出可提升（同 A23） | 建议吸收（借鉴模式） | 同 A23 | P1 | M |
| E07 | 第三方账号绑定 | 同 A26 | 同 A26 | 同 A26 | 建议吸收 | 同 A26 | P1 | M |
| E08 | 授权应用与同意管理 | Casdoor：ConsentPage 与 RevokeConsent | G：`account/ConsentsSection.tsx` 加 privacy consent 目的/撤回 | G 模型更完整 | 不吸收 | 见 A25 | — | 无 |
| E09 | 个人数据导出（自助 DSAR） | Casdoor：账号自助导出未发现（L1 未命中） | G：`internal/domain/privacy/export.go`、`GET /api/v1/privacy/exports/{id}` 与 DSAR 申请/查询/逾期列表 | G 领先 | 不吸收；补端到端证据 | 见 A31 | P1 | M |
| E10 | 账号注销/擦除 | Casdoor：仅管理面删除用户（`/api/delete-user`） | G：`privacy/dsar.go`、`erase.go`、冷却测试、`/dsar/{id}/erase-review` 与状态流转 | G 领先（合规注销流程） | 不吸收；补 E2E 与审计证据 | 见 A31 | P1 | M |
| E11 | 语言与界面偏好 | Casdoor：组织 Languages 与前端 11 语言；用户级偏好字段不明显 | G：前端 14 语言；账号中心是否有语言/主题自助切换未验证 | 用户级偏好持久化可能不足 | 可选观察（借鉴模式：语言、主题、时区、通知偏好集中区） | 偏好接口需随用户资料版本管理 | P2 | S/M |
| E12 | 实名/Web3/通知等扩展分区 | Casdoor：idv 实名渠道；无 Web3 地址与站内通知中心 | G：账号中心含 RealName、FaceId、Web3Address、Notifications 相关 Section；通知 Inbox 在 `pages/notifications/` | G 账号中心广度领先 | 不吸收 | 按产品路线继续，注意分区过多时的信息聚合 | — | IA 走查 |

### 5.6 域 F：审计与合规（9 项）

| # | 功能点 | Casdoor 能力与证据 | GuliangIAM 现状与证据 | 差距 | 决策（形态） | 理由 | 优先级 | 工作量/风险依赖 |
|---|---|---|---|---|---|---|---|---|
| F01 | 操作审计记录 | Casdoor：`object/record.go` 的 Record（Organization/ClientIp/User/Method/RequestUri/Action/Object/Response/StatusCode/Detail）；记录列表页 | G：records 域、`pages/audit/OperationLogsPage.tsx`、AuditFilterBar；审计链与 ADR-031 | 双栏取证视图与差异展示可提升 | 建议吸收（借鉴模式：请求/响应/变更 diff 双栏、状态码与耗时、快捷筛选） | 详情接口需授权与脱敏，防审计数据二次泄漏 | P1 | M |
| F02 | 登录日志 | Casdoor：Record 中登录动作与 IP/UA | G：`pages/audit/LoginLogsPage.tsx` | 对齐；异常登录标记可增强 | 可选观察（借鉴异常地理/暴力破解聚合卡片） | 依赖风险域数据 | P2 | M |
| F03 | 审计哈希链/防篡改 | Casdoor：Record 的 `PrevHash/Hash` 字段（链式结构，验证工具未在本轮定位） | G：审计链设计与 ADR-031（MySQL 审计链边界为开放项）；PG 侧实现以 audit 域为准 | 双方都有防篡改思路；G 多方言边界更诚实 | 可选观察（对比链结构、提供链校验状态与断链告警 UX） | 不得宣称 MySQL 与 PG 同等审计保证 | P1 | M；开放项联动 |
| F04 | 审计脱敏 | Casdoor：`object/record.go` 的 `maskSecrets` 用正则对记录内容脱敏 | G：凭据脱敏契约与门禁、审计脱敏实现（以 audit/infra 代码为准） | 模式可互参 | 建议吸收（借鉴"字段名+内容正则"双策略与脱敏测试哨兵） | G 已有门禁，重点是覆盖审计/错误日志 | P1 | S/M |
| F05 | 日志保留期与清理 | Casdoor：未见明确保留期配置或清理作业（未验证） | G：保留期策略与分区/清理作业本轮未核实；`docs/operations/` 可能有基线 | 合规保留与销毁策略可能需要产品化 | 可选观察（先核 docs 与 open-items，再补保留期配置/归档/删除证据） | 保留期属合规与存储成本交叉项 | P1（核实） | M；需 DBA 与合规确认 |
| F06 | Webhook 事件投递与重试 | Casdoor：`object/webhook.go`（Events、MaxRetries 默认 3、RetryInterval 默认 60 秒、UseExponentialBackoff、Headers、TokenFields、ObjectFields、SingleOrgOnly）；WebhookEvent 列表页 | G：`internal/domain/webhooks/webhook.go` 同构字段（Events、RetryCount、RetryInterval、UseExponentialBackoff）；webhook-events 页面 | 模型基本对齐 | 不吸收（已对齐）；可选观察投递看板与手动重放 | 重试需幂等键与死信处理 | — | 测试 |
| F07 | 指标与 Prometheus/OTLP | Casdoor：路由 `/api/health`、`/api/get-prometheus-info`、`/api/metrics`、`/api/v1/metrics`（OTLP）；`routers/prometheus_filter.go`、`tracing_filter.go` | G：`system/chi.go` 的 `/api/v1/system/health`、`/api/v1/system/metrics`、`/healthz`、`/readyz` 与 pprof 接线；`deploy/alertmanager-rules.yml` | G 云原生探针/告警体系更完整；OTLP 接收端可能无 | 不吸收（自有体系）；OTLP 接收按产品需求可选观察 | 指标端点必须鉴权或限内网 | P2 | M |
| F08 | SIEM/Syslog 外发 | Casdoor：无专用 SIEM 适配器（L1 未命中），可通过 Webhook 间接对接 | G：provider-kinds logs 类 3 kind；审计外发/syslog 能力以 logs 域为准（未完整核实） | 企业 SIEM 对接可能需产品化 | 可选观察（通用 Webhook/Syslog/对象存储归档） | 外发加密、可靠性与租户配置隔离 | P2 | L |
| F09 | 安全态势看板 | Casdoor：`object/get-dashboard-security.go` 的 GetDashboardSecurity（users/policies/applications/certs/signins/recent 分组聚合）与 `object/get-dashboard.go` 30 天趋势 | G：recharts 已依赖；system-info 页存在；安全看板是否已有未核实 | 安全指标的首页聚合与下钻可能不足 | 建议吸收（借鉴信息架构与指标分组，不搬聚合 SQL） | 跨租户聚合防泄漏；大数据量需缓存/物化 | P1 | M |

### 5.7 域 G：扩展机制与开发者体验（12 项）

| # | 功能点 | Casdoor 能力与证据 | GuliangIAM 现状与证据 | 差距 | 决策（形态） | 理由 | 优先级 | 工作量/风险依赖 |
|---|---|---|---|---|---|---|---|---|
| G01 | Casbin Adapter 扩展 | Casdoor：`object/adapter.go` 与 Adapter 管理页，支持把策略存储到不同适配器 | G：`internal/domain/adapters/` 与 `pages/adapters/`（若页面命名以实际为准） | 概念对齐 | 不吸收 | 已有域与治理 | — | 无 |
| G02 | 数据库 Syncer（全量/增量） | Casdoor：`object/syncer.go`、`sync/database.go`、`sync/database_canal.go`（Canal binlog）、SSH/SSL 配置；SyncerListPage | G：`internal/domain/syncers/`（driver.go、syncer.go、repository.go）与 `pages/syncers/` | 增量 binlog/SSH 隧道等高级能力可能较少 | 可选观察（借鉴模式：连接向导、表映射、增量位点、同步报告） | 数据同步误入生产库风险高；需只读账号与干跑 | P2 | L；DBA 评审 |
| G03 | LDAP 同步 | Casdoor：`LdapSyncPage.tsx` 与 object/ldap 同步逻辑 | G：syncers 域可承载；专用 LDAP 同步向导未验证 | 开箱向导可能不足 | 可选观察 | 与 A19 联动，按客户需求 | P2 | M/L |
| G04 | Webhook 扩展 | 见 F06 | 见 F06 | 见 F06 | 不吸收（模型已对齐） | — | — | — |
| G05 | 插件/动作挂载 | Casdoor：Syncer.Plugin 字段、flow_action 等挂载点；独立正式插件 SDK 本轮未验证（L5） | G：Outbox、领域事件与 webhook 可作为扩展点；是否有插件运行时未验证 | 插件化程度都有限 | 可选观察（优先事件/Webhook 解耦，不建重型插件运行时） | 进程内插件带来安全与版本兼容风险 | P2 | XL |
| G06 | REST API 与在线文档 | Casdoor：beego 路由约 506 处；控制器注解/swagger 支持情况未逐项核实 | G：路由声明生成 OpenAPI（ADR-012/022）、`check-openapi-contract.sh`、前端 `@scalar/api-reference-react` | G 契约驱动更严格 | 不吸收 | 注解模式易与路由漂移 | — | 无 |
| G07 | 多语言 SDK 生态 | Casdoor：README 列 12 个外部官方 SDK（独立仓库，本次未克隆，L5） | G：OpenAPI 生成；未见同等 SDK 矩阵 | 客户接入成本可能较高 | 可选观察（基于自有 OpenAPI 生成 Go/Java/TS 等 SDK 并做兼容测试） | 不搬运外部 SDK 代码；SDK 发布与版本治理是持续成本 | P2 | L/每语言 |
| G08 | CLI 工具 | Casdoor：主仓未见 CLI 目录（外部工具未验证） | G：`cmd/migrate` 迁移 CLI、`scripts/` 门禁与运维脚本 | 均无完整管理 CLI | 可选观察（优先运维/迁移 CLI，不追全量资源管理） | CLI 需独立鉴权与发布流程 | P2 | M |
| G09 | 前后端 i18n | Casdoor：前端 11 语言（en 3109 叶子键、zh 2891），后端 `i18n/locales/` 11 语言 | G：前端 14 语言、en 四命名空间约 1174 键、help 描述源与生成器、`check-i18n-keys.py` | Casdoor 键量大、场景细；G 语言数更多但细度可提升 | 建议吸收（借鉴术语与场景清单，Apache-2.0 署名；不复制其 JSON 结构） | 键数差异部分源于功能面，不可盲目追平 | P1/P2 | M；母语审校 |
| G10 | 主题/品牌定制工具 | Casdoor：ThemeData 与 ThemePreviewPage、组织/应用两级配置 | G：theme-editor 页面、AntD6 token、DES-015 | 实时预览与模板导出可加强 | 建议吸收（借鉴模式：令牌编辑、明暗双栏预览、复制 CSS/JSON） | 不引入第二套样式运行时 | P2 | M |
| G11 | 低代码 Form/Flow/Entry/Integration | Casdoor：`object/form.go`、`flow.go`（FlowStep/Trigger/RunCount/LastRunTime）、`entry.go`、`integration*.go` 及成套页面 | G：forms/entries/actions 等域与页面（按既有规划，本轮未逐文件核对能力边界） | Casdoor 套件更显产品化；G 按自身架构演进 | 可选观察（仅借鉴流程编排与运行历史 UX）；不整体合并（R9） | 领域不匹配、维护成本高、与 IAM 核心边界冲突 | P2 | XL |
| G12 | 小工具集（二维码/快捷键/系统信息） | Casdoor：QrCodePage、ShortcutsPage、SystemInfoPage | G：`pages/shortcuts/`、`pages/system-info/` 已存在 | 基本对齐 | 不吸收；可做交互细节对比 | 非差异化能力 | P2 | S |

### 5.8 域 H：运维与数据（13 项）

| # | 功能点 | Casdoor 能力与证据 | GuliangIAM 现状与证据 | 差距 | 决策（形态） | 理由 | 优先级 | 工作量/风险依赖 |
|---|---|---|---|---|---|---|---|---|
| H01 | 容器化与一键编排 | Casdoor：`Dockerfile`、`docker-compose.yml`（casdoor 加 mysql:8.0）、`k8s.yaml`、`manifests/` | G：`Dockerfile`、`docker-compose.yml`（backend/data、PostgreSQL、redis、app、app-dev 等服务）、`deploy/` 与 `deploy/release/` | 双方都有 compose；G 缺面向评估者的演示 profile 与引导 | 必须吸收其"一键可体验"产品模式（借鉴模式），见 A1 | G 默认安全契约（不自动迁移/种子）需在 demo profile 显式打开 | P0 | M |
| H02 | 裸机二进制与升级脚本 | Casdoor：`upgrade/` 目录 install/restart_unix/restart_windows/rollback/upgrade 辅助 | G：以容器与 `cmd/migrate` 为主；裸机升级脚本未发现 | 传统部署客户可能需要 | 可选观察 | 脚本需签名、回滚与版本兼容矩阵 | P2 | M/L |
| H03 | 健康检查 | Casdoor：`/api/health`（`controllers` Health） | G：`/api/v1/system/health`、k8s liveness `/healthz`、`/readyz` 区分 | G 探针语义更完整 | 不吸收 | 已有 | — | 无 |
| H04 | 指标/告警 | 见 F07 | G：`/api/v1/system/metrics`、`deploy/alertmanager-rules.yml` | G 告警规则前置 | 不吸收 | 见 F07 | — | 无 |
| H05 | 文件日志与日志适配器 | Casdoor：`conf/app.conf` 中日志文件适配器配置 | G：结构化日志与平台日志、Sentry/Web Vitals 等前端监控 | 技术路线不同 | 不吸收 | 云原生标准输出加采集更合理 | — | 无 |
| H06 | 备份与恢复 | Casdoor：主仓未见内置备份工具（未验证） | G：`docs/operations/backup-and-dr.md`、`rollback.md`、`runbook.md` 等受控文档存在；`scripts/` 本轮未发现 backup/restore 命名脚本 | 文档可能先行，脚本/演练证据需核实 | 建议吸收（产品化：备份脚本、恢复演练记录、备份状态与告警），先读现有运维文档 | 备份属运维高风险操作，禁止在任务中执行破坏性恢复 | P1 | M；DBA/运维评审 |
| H07 | 数据库迁移方式 | Casdoor：xorm `Sync2` 自动同步表结构（`object/ormer.go`），无版本化 SQL 迁移目录 | G：ADR-022 声明式 Schema 生成版本化 SQL 与配对回滚、迁移账本校验和、重放与零差异门禁 | 代际差异：G 治理显著领先 | 不吸收（见 R2） | 自动 DDL 无审查/回滚/校验 | — | 无 |
| H08 | 多数据库方言 | Casdoor：MySQL 默认驱动，同时引用 PostgreSQL 驱动与 SQLite 驱动（`lib/pq`、`modernc.org/sqlite`） | G：PostgreSQL 18 唯一产品/升级基线；MySQL 独立 infra 方言（OPEN-API-105/106）；GaussDB/openGauss、KingbaseES 为 PG 复用适配且实机未验证（OPEN-API-112、ADR-023） | G 边界声明更诚实 | 不吸收 SQLite 与"三方言等价"暗示 | 方言能力必须由测试证据支撑 | — | 无 |
| H09 | 缓存/会话存储 | Casdoor：`conf/app.conf` 的 `redisEndpoint`（默认空，可启用 Redis） | G：compose 含 redis 服务；平台缓存与限流等使用（具体键设计以 platform 为准） | 对齐 | 不吸收 | 已有 | — | 无 |
| H10 | 水平扩展/HA | Casdoor：无状态应用加可选 Redis（HA 部署文档与验证未在本轮核实） | G：无状态应用加 PG/Redis；`docs/operations/deployment.md` 等有部署与 HA 基线；OPEN-API-106 涉及调度/Outbox 故障恢复 | 都需真实环境验证 | 可选观察（补充 HA 切换与 Outbox 恢复演练证据） | 不得仅凭 compose 宣称生产 HA | P1 | L；环境与演练 |
| H11 | 系统信息页 | Casdoor：SystemInfoPage（版本、内存、存储等） | G：`pages/system-info/` | 对齐；信息项与诊断包可对比 | 可选观察（借鉴只读诊断信息打包，注意脱敏） | 诊断信息可能泄漏配置 | P2 | S/M |
| H12 | 演示模式与全局配额开关 | Casdoor：`conf/app.conf` 的 `isDemoMode=false` 与 quota 默认 -1 | G：开发哨兵口令、生产环境检测哨兵 fail-fast、`BOOTSTRAP_INTEGRITY_STRICT` 默认严格、合成演示数据纪律 | G 安全默认更严格 | 可选观察（仅借鉴隔离 demo profile、只读/定时重置的产品包装；不吸收运行时演示开关，见 A1 的 P0 演示体验） | demo 模式必须与生产构建/配置隔离，避免形成后门式开关 | P2 | M |
| H13 | 初始化示例数据 | Casdoor：`init_data.json.template` 含 20 类实体各 1 条（organizations/applications/users/providers/certs/ldaps/models/permissions/payments/products/resources/roles/syncers/tokens/webhooks/groups/adapters/enforcers/plans/pricings） | G：`db/seeds/V1__guliangiam_seed_init.sql` 人工幂等种子加镜像同步门禁；禁止新增种子版本；data-enrich V2 不可变 | Casdoor 示例数据覆盖商业/Provider 等全实体，利于演示 | 建议吸收（借鉴模式：最小闭环演示数据集的"覆盖面"思路）；实现遵守 G 种子纪律，独立 demo 数据集需显式裁决 | 不得修改已应用迁移与 V2；演示数据必须合成 | P1 | M；数据链评审 |

### 5.9 域 I：通知（6 项）

| # | 功能点 | Casdoor 能力与证据 | GuliangIAM 现状与证据 | 差距 | 决策（形态） | 理由 | 优先级 | 工作量/风险依赖 |
|---|---|---|---|---|---|---|---|---|
| I01 | 外发渠道广度 | Casdoor：`notification/` 20 个渠道（bark、cucloud、custom_http、dingtalk、discord、google_chat、lark、line、matrix、microsoft_teams、pushbullet、pushover、reddit、rocket_chat、slack、telegram、twitter、viber、webpush、wecom） | G：`internal/domain/notifications/channel.go` 8 渠道闭集（inapp、email、sms、wechat_official、wecom_app、dingtalk、lark、qq）；provider-kinds messaging 46 kind | 海外 IM/推送渠道与通用 Webhook 覆盖较少 | 必须吸收通用 Webhook/Slack/Teams（借鉴适配器模式）；其余按客户排序可选观察 | 在四层策略与渠道 SPI 内扩展，不采用单层发送函数 | P0/P1 | M/渠道；凭据与频控 |
| I02 | 通知模板 | Casdoor：无独立模板域；短信模板字段（SignName/TemplateCode/TemplateParams/BodyTemplate）挂在 Provider | G：`notifications/template.go`、模板页面与 `notification-events.yaml` 的 template_key | G 模板独立治理更优 | 不吸收 | Provider 与模板耦合不利多渠道复用 | — | 无 |
| I03 | 通知策略/偏好/频控 | Casdoor：未见策略层（`object/notification.go` 单层 SendNotification；SsoLogoutNotification 带 HMAC 签名） | G：`policy.go`、`delivery.go`；事件目录定义 L1 默认渠道计划/mandatory/fallback、L2 租户覆盖、L3 用户偏好抑制、L4 运行时健康频控；Policies/Subscriptions 页面 | G 明显领先 | 不吸收 | 四层策略是企业级差异点 | — | 无 |
| I04 | 投递记录与重试 | Casdoor：Notification 发送无独立投递表（未验证）；Webhook 有重试 | G：`delivery.go` 与投递记录模型（以 schema 为准）、通知 Provider 健康 | G 可观测性更强 | 不吸收；可借鉴投递详情与失败原因展示 | 失败重试需避免重复打扰 | — | S（UX） |
| I05 | 站内信/通知中心 | Casdoor：无站内信中心（主要外发与 Webhook 型通知） | G：inapp 渠道、`usernotifications` 域、`pages/notifications/Inbox` | G 领先 | 不吸收 | 已有 | — | 无 |
| I06 | 验证码与安全通知触达 | Casdoor：Verification 记录与邮件/短信 Provider 配置 | G：安全事件通知可进入 L1 事件目录（mandatory 必达） | G 策略更强；到达率监控可加强 | 可选观察（借鉴送达率/失败原因看板与降级渠道） | 安全通知必须有 fallback | P1 | M |

### 5.10 域 J：商业化、AI 与其他非 IAM 域（17 项）

| # | 功能点 | Casdoor 能力与证据 | GuliangIAM 现状与证据 | 差距 | 决策（形态） | 理由（类别） | 优先级 | 工作量/风险依赖 |
|---|---|---|---|---|---|---|---|---|
| J01 | 产品目录 | Casdoor：`object/product.go` 与 ProductList/ProductEdit/ProductStore 页面 | G：`internal/domain/products/` 与 `pages/products/` | 均有 | 不吸收 | G 商业域按自身架构与 ADR-034 边界演进 | — | 无 |
| J02 | 套餐与定价 | Casdoor：`plan.go`、`pricing.go` 与 Plan/Pricing 页面、PricingPage | G：plans、pricings 域与页面 | 均有 | 不吸收 | 同上 | — | 无 |
| J03 | 订单与支付渠道 | Casdoor：`order.go`/`order_pay.go`、`payment.go`；`pp/` 13 渠道（adyen、airwallex、alipay、balance、dummy、fastspring、gc、lemonsqueezy、paddle、paypal、polar、stripe、wechatpay） | G：orders、payments 域（amount、attempt、callback_receipt、渠道类别测试）；ADR-035 支付渠道 SPI | G 回调凭据与 SPI 治理更严格；海外渠道清单可参考 | 不吸收整体；可选观察海外渠道适配器与结账交互（借鉴模式） | 支付涉及资金合规与对账，不可直接搬代码 | P2 | L/渠道；PCI/合规 |
| J04 | 订阅与续费 | Casdoor：`subscription.go`、`subscription_renew.go`、`subscription_role.go`（订阅绑定角色） | G：subscriptions 域与页面，和 metering/quota 联动 | G 配额联动更完整 | 不吸收 | 角色自动授予需与授权域事务一致 | — | 无 |
| J05 | 优惠券 | Casdoor：`coupon.go`、`coupon_apply.go` 与页面 | G：coupons 域含 coupon_usage | 均有；G 有使用记录 | 不吸收 | 已有 | — | 无 |
| J06 | 交易与对账 | Casdoor：`transaction.go`、`transaction_validate.go` | G：transactions 与 `pay_recon_items` 对账域 | G 对账模型更强 | 不吸收 | 资金对账要求严格事务与差异处理 | — | 无 |
| J07 | 余额/虚拟货币 | Casdoor：Organization/User 余额、BalanceCredit/Currency、balance 支付渠道 | G：用量计量 metering 与配额，不做平台虚拟储值 | 模型分叉 | 不吸收 | **领域不匹配 + 资金合规风险 + 架构冲突**：储值/虚拟货币涉及牌照、对账与资金安全，且与 PG 事务对账模型冲突（R7） | — | 无 |
| J08 | 商店/市场/购物车 | Casdoor：ProductStorePage、ProductBuyPage、CartListPage、ServerStorePage、MarketplacePage | G：控制台内商业管理页，无面向终端消费者的商店/市场 | 产品定位不同 | 可选观察（只借鉴套餐对比、结账漏斗、空购物车交互） | Casdoor 商店服务于开源项目变现；G 是 B2B IAM 控制台，领域不匹配 | P2 | M；需产品定位裁决 |
| J09 | Agent 与 A2A 协议 | Casdoor：`object/agent.go`（Url/Token/Application/Manager/ExpireTime，A2A 的 IsCardPublic/Version/ProtocolBinding/Skills/InputModes/OutputModes/Streaming/PushNotifications）、`agent_a2a.go`、`agent_connection.go` | G：`internal/domain/agents/` 与 `pages/agents/`；ADR-034 上下文边界 | A2A 卡片字段与技能声明的产品化可参考 | 可选观察（借鉴模式：Agent Card 公开、技能/输入输出模式声明、流式与推送标记） | Agent 宽表不并入 IAM；协议演进快，需跟踪标准 | P2 | M/L；协议稳定性 |
| J10 | MCP 网关、审批与变更回滚 | Casdoor：路由 `/api/mcp`、mcp-records/approvals/changes/rollback、`sync-mcp-tool`、`get-mcp-access-token`；`mcpself/` 自服务包 | G：mcpservers、aigateway、llm_api_keys、gateway 域与页面 | G 有网关与密钥域；调用审批/变更记录 UX 可能不足 | 建议吸收（只借鉴审批粒度、参数可见、变更与回滚交互） | AI 工具调用存在提示注入与越权风险；审批不替代鉴权 | P1 | L；ADR-034 边界内实现 |
| J11 | 内置 LLM 对话/向量/Embedding | Casdoor：`object/model.go` 经核实是 **Casbin 策略模型**（ModelText），非 LLM 模型；object 目录未发现 chat/vector/embedding 命名实现；`ee/` 商业目录可能包含更多 AI 能力但本轮未核实（L5） | G：aigateway（canonical/model_alias/adapter/api_key 限额）、models（Casbin）、gateway、llm_api_keys | Casdoor 开源层无可直接复用的 LLM/向量实现证据 | 不吸收（证据不足 + 许可边界 + 架构冲突） | **维护成本 + 许可/安全风险 + 与 ADR-034 冲突**；G 已有独立 AI 网关上下文 | — | 无；若未来评估 ee 需先做许可证与 SBOM 审查 |
| J12 | Flow 自动化编排 | Casdoor：`object/flow.go`（Flow{Trigger,Applications,Order,Steps}、FlowStep、RunCount、LastRunTime）、`flow_action.go` 与 Flow 页面 | G：actions/flows 相关域（能力以代码为准，未逐项核对） | 编排 UX 可参考 | 可选观察（触发器-步骤-运行历史-重试的信息架构） | 不合并引擎；避免与 Outbox/工作流重复 | P2 | L |
| J13 | Form 低代码表单 | Casdoor：`object/form.go` 与 Form 页面 | G：forms 域与 schema 驱动前端 | 均有不同程度实现 | 可选观察 | 表单引擎维护成本高，按既有规划 | P2 | M/L |
| J14 | Entry/Integration 集成目录 | Casdoor：`entry.go`、`integration.go`、`integration_*` 与页面 | G：integrations/entries 相关域（未完整核实） | 集成市场包装可参考 | 可选观察 | 集成目录需大量第三方维护 | P2 | M |
| J15 | 工单/Ticket | Casdoor：Ticket 列表/编辑/消息页面 | G：tickets 域与 `pages/tickets/` | 均有 | 不吸收；可对比状态机与 SLA 字段 | 与 B05 申请单联动设计 | P2 | M |
| J16 | 迁移向导页面 | Casdoor：Migration 系列页面（配置/数据迁移向导） | G：`cmd/migrate` 与声明式迁移框架，无前端跨系统迁移向导 | 跨产品搬迁体验不同 | 可选观察（仅在有客户从 Casdoor/其他 IAM 迁入需求时做） | 源系统兼容性与凭据处理复杂 | P2 | XL |
| J17 | 版本商业化矩阵与产品导览 | Casdoor：EditionsPage（版本功能矩阵 + Tour）、ConsoleTour、EditionTour | G：未核实是否有版本矩阵页；`docs/release/` 有发布材料 | 商业版本沟通载体可能不足 | 可选观察（借鉴信息架构：版本对比、功能解锁、引导 Tour） | 版本宣称必须与注册表/开放项证据一致，避免过度承诺 | P2 | M；产品+法务确认 |

---

## 6. 维度对标矩阵（上一版 36 行矩阵保留重写）

> 六组共 36 个维度，是第 5 章全量决策表的压缩视图；详细证据与四档决策以第 5 章为准。

### A 组：架构与工程治理（6）

| # | 维度 | Casdoor | GuliangIAM | 相对判断 |
|---|---|---|---|---|
| M-A1 | 分层架构 | beego 控制器加 object 胖模型，object 目录 233 个 Go 文件 | Clean Architecture 92 个领域目录，分层与模块边界门禁 | G 显著领先，不可倒退 |
| M-A2 | 数据模型 | Application 约 121 个 JSON 字段、Provider 单表多态约 100 字段 | 声明式 Schema 拆分为应用/OIDC/SAML/网络/表单/密钥等子表 | G 模型更严谨 |
| M-A3 | 数据库迁移 | xorm Sync2 自动同步，无版本迁移目录 | 生成式版本 SQL、配对回滚、账本校验和、重放门禁 | G 代际领先 |
| M-A4 | 契约管理 | 路由约 506 处，Swagger 注解程度未核实 | 路由声明生成 OpenAPI，契约检查门禁与 Scalar 文档 | G 契约治理领先 |
| M-A5 | 前端技术栈 | React + Vite + Radix/Tailwind/shadcn 系（旧 web-old 仍在仓） | React 19 + Vite + Ant Design 6 + React Query + Zustand | 栈不同，G 中后台组件一致性更适合控制台 |
| M-A6 | 代码规模 | 控制器 100 文件、前端页面 105 加认证页 17 | 路由约 941 处、前端约 370 个 tsx、68 个页面目录 | G 业务面与治理面更宽 |

### B 组：身份与认证（8）

| # | 维度 | Casdoor | GuliangIAM | 相对判断 |
|---|---|---|---|---|
| M-B1 | 标准协议 | OIDC/OAuth2/SAML/CAS/SCIM/LDAP/RADIUS 齐全，含 PAR/CIBA/DCR | OIDC/OAuth2/SAML/CAS/SCIM/LDAP 在产品速览与注册表中覆盖，grant 闭集治理 | 广度 C 占优，治理 G 占优；高级协议按需求补 |
| M-B2 | 社交/企业 IdP | idp 26 个类型分支、31 文件 | 128 Provider kind，社交登录方法含微信/钉钉/Lark | C 开箱渠道更多 |
| M-B3 | MFA | TOTP/短信/Push/RADIUS/记住设备/应用级 step-up | TOTP/短信等配置、风险化 step-up（ADR-027，OPEN-API-108 未闭环） | 配置项 C 直观，架构 G 先进；覆盖度需补证据 |
| M-B4 | Passkey/无密码 | WebAuthn 全流程；未见独立 magic link | webauthn 方法与 Passkeys 自助分区；无 magic 注册 | 基本持平 |
| M-B5 | 会话与 Token | SessionInfo 多端信息、Token 列表与多种 Token 格式配置 | sessions 页、账号中心会话区、token 管理、DPoP 部分覆盖 | 可读化与自助管理可借鉴 C |
| M-B6 | 同意与隐私 | Consent 授予/撤销；无自助导出注销 | privacy 域 DSAR/导出/擦除/同意撤回全套 | G 明显领先 |
| M-B7 | 目录服务 | LDAP 服务端、RADIUS 服务端、Kerberos、SCIM | LDAP 客户端登录、syncers、SCIM 错误契约 | C 协议服务面更宽 |
| M-B8 | 风险与设备 | 组织 DeviceTrust/SecurityPolicy JSON 袋 | 风险引擎、设备域、step-up 决策与开放项跟踪 | G 架构更完整，需落地证据 |

### C 组：控制台与交互体验（8）

| # | 维度 | Casdoor | GuliangIAM | 相对判断 |
|---|---|---|---|---|
| M-C1 | 应用编辑 | 12 Tab 加实时预览，字段极全 | applications/tabs 同构 Tab 加 LoginPreviewPanel 与代码模板 | IA 趋同，细节互参 |
| M-C2 | Provider 编辑 | 单页 1997 行、91 类型分支，类型全覆盖 | DES-016 七分区加 provider-fields 注册表 | G 可维护性领先，收尾测试连接 |
| M-C3 | 账号中心 | 6 行复用 1431 行管理表单 | 10 个自助分区加独立 Hook 与 DES-014 | G IA 领先 |
| M-C4 | 登录页 | 1989 行大组件，登录方式/品牌/验证码高度可配 | 12 个登录原子加注册表与 signin items 配置 | G 组件化与契约更好，编排产品化待加强 |
| M-C5 | 新手引导 | ConsoleTour、EditionTour、组织 EnableTour | 未见同类全局 Tour（未验证） | 建议借鉴模式 |
| M-C6 | 国际化 | 前端 11 语言、en 3109 键；后端 11 语言 | 前端 14 语言、en 约 1174 键、help 生成与 i18n 门禁 | G 语言多、门禁全；细度可参考 C |
| M-C7 | 主题品牌 | 组织/应用两级 ThemeData、ThemePreviewPage | theme-editor、app_form_config、DES-015 | 能力接近，预览与细项可补 |
| M-C8 | 空态/错误/帮助 | 成熟 SaaS 化空态与提示，错误响应统一遮罩 | 统一错误码与 help 体系，空态一致性待验收 | P0 体验专项 |

### D 组：业务流程与治理（5）

| # | 维度 | Casdoor | GuliangIAM | 相对判断 |
|---|---|---|---|---|
| M-D1 | 授权模型 | RBAC 角色嵌套加 Permission 资源/动作/条件，Casbin 可编辑 | Casbin 运行模型加 ReBAC、scopeauthorizer、45 资源注册表 | G 执行边界与治理更清晰 |
| M-D2 | 申请审批 JIT | Permission 自带提交人/审批人/状态/过期 | tickets 域存在，授权闭环未验证 | 建议吸收模式 |
| M-D3 | 邀请 | 邀请码/正则/配额/次数/应用 | 单邮箱邀请加四态状态机 | 建议吸收配额与码池 |
| M-D4 | 审计 | Record 全量请求响应加哈希链与脱敏正则 | 三类日志页、审计链 ADR-031、脱敏门禁、Outbox | G 体系更严，取证视图可借鉴 |
| M-D5 | 通知 | 20 外发渠道加 Webhook 型通知，无策略层/站内信 | 8 渠道闭集、四层策略、模板/投递/站内信全套 | G 架构领先，渠道广度补 3 个 |

### E 组：数据、部署与运维（4）

| # | 维度 | Casdoor | GuliangIAM | 相对判断 |
|---|---|---|---|---|
| M-E1 | 部署形态 | Dockerfile、compose（加 MySQL8）、k8s.yaml、manifests、二进制升级脚本 | 多服务 compose、deploy 目录与发布材料、容器化为主 | 均有；G 补一键演示 profile |
| M-E2 | 数据库 | MySQL 默认，兼容 PG/SQLite | PG18 唯一基线加 MySQL 独立方言与适配边界 | G 治理严格 |
| M-E3 | 可观测 | health、Prometheus、OTLP、tracing/prometheus 过滤器 | healthz/readyz、metrics、pprof、告警规则、Sentry | G 云原生体系完整 |
| M-E4 | 备份与 HA | 未见内置备份；无状态加可选 Redis | 运维文档含 backup-and-dr/rollback/runbook；HA 与 Outbox 恢复有开放项 | 双方都需真实演练证据 |

### F 组：扩展、商业化与 AI（5）

| # | 维度 | Casdoor | GuliangIAM | 相对判断 |
|---|---|---|---|---|
| M-F1 | Webhook/插件 | Webhook 重试退避加事件页；插件挂载点分散 | webhooks 同构字段、Outbox、事件体系 | 模型对齐，看板可借鉴 |
| M-F2 | 数据同步 | 数据库/Canal/LDAP Syncer 加 SSH | syncers 域与驱动抽象 | C 高级适配器更多，按需观察 |
| M-F3 | SDK/CLI | README 列 12 个外部 SDK 仓；主仓无 CLI | OpenAPI 生成加 Scalar；cmd/migrate | 生态 C 占优；G 走自有生成 |
| M-F4 | 商业化 | 产品/套餐/定价/订单/13 支付/订阅/券/交易/余额/商店 | 同类域齐全加支付 SPI、计量配额、对账 | G 合规与架构更优，商店 UX 可观察 |
| M-F5 | AI/低代码 | Agent/A2A、MCP 审批记录、Flow/Form/Entry/Integration；无开源 LLM/向量证据 | aigateway/mcpservers/agents/llm_api_keys/gateway 独立上下文（ADR-034） | G 边界清晰；仅借鉴审批与 A2A UX |

---

## 7. 六个重点专题（结论与验收要点）

### 7.1 通知中心：补渠道，但不重建策略层

Casdoor 通知能力的本质是"渠道适配器数量多 + 单层发送函数"，没有模板域、用户偏好、频控、投递记录与站内信；GuliangIAM 的四层策略（事件目录默认渠道与必达/降级、租户覆盖、用户偏好抑制、运行时健康频控）与模板、投递、站内信已经构成更完整的体系。建议只做三件事：在渠道闭集与 Provider SPI 内新增通用 HTTP Webhook、Slack、Microsoft Teams（P0/P1）；补齐渠道配置字段的注册表与生成文档；增加投递详情、失败分类与手动重试。验收要点：新渠道走 `notification-events.yaml` 事件目录、密钥脱敏、签名与重试、SSRF 防护、失败不阻断 mandatory 安全通知的 fallback。

### 7.2 账号中心：坚持独立 IA，补自助闭环

Casdoor 账号中心是"管理端大表单的 self 模式"，优点是字段全、accountItems 可配，缺点是 1431 行耦合与管理/自助视角混杂。GuliangIAM 的 DES-014 与 account 十分区方向正确，应坚持。优先补：会话/设备可读化与远程踢出、第三方绑定解绑与"至少保留一种验证方式"的服务端保护、字段策略端点（DES-014 §12.2）落地核对、语言/主题/通知偏好集中。验收要点：每个写操作可提交、可反馈、可刷新，拒绝路径与最后登录方式保护有测试。

### 7.3 Provider 统一入口：DES-016 收尾与测试连接分级

不模仿 Casdoor 单表多态与巨型编辑页；以 `provider-kinds.yaml`（128 kind）和 `provider-fields.yaml` 为事实源，完成七分区渲染一致性走查，重点是 test 分区：保存前格式校验、保存后探活、错误分类（网络/认证/权限/配额/未开通）、修复建议与申请入口链接。验收要点：明文凭据不回显、测试请求有超时与 SSRF 防护、kind 与注册表零差异、前端 registry 与 i18n 门禁通过。

### 7.4 权限申请与审批：在现有工单/审计上长 JIT

Casdoor Permission 单上的 Submitter/Approver/ApproveTime/State/ExpireTime 是被市场验证的 JIT 雏形，但它与 Casbin 策略、审批通知的耦合较粗。GuliangIAM 应先核实 `tickets` 域与 authz 授予/到期回收现状，再出 spec：申请单状态机、审批人裁决（防自审批/越权审批）、批准后授权写入与到期回收作业、全链路审计与 Outbox 事件。验收要点：拒绝路径、越权审批、过期回收、审批与授权事务一致性测试齐备；不满足证据不得关闭相关开放项。

### 7.5 登录与注册编排：从"能配"到"可预览、可发布"

Casdoor 的优势是登录页与注册项的产品化程度：SigninItems/SignupItems 字段编排、品牌 HTML/CSS 槽位、验证码动态规则、多种登录方式 Tab、实时预览。GuliangIAM 已有 12 个登录原子、`app_signin_config.signin_items`、`app_form_config` 18 列、LoginPreviewPanel 与 DES-015。建议把"编排-预览-发布-版本回滚"闭环做完，并对自定义 HTML/JS/CSS 槽位实施 CSP、预览沙箱与审计；公开投影继续坚持 by-client-id/slug 脱敏哨兵测试。DES-015 建议的 login-config 聚合端点与 ETag 需先核对是否已实现，避免重复建设。

### 7.6 国际化、文案与新手引导：把"功能可用"变成"第一次就会用"

Casdoor 英文语言包 3109 个叶子键，反映其每个表单、错误、提示都有文案；GuliangIAM 有 14 语言与 i18n/help 生成门禁，但键量约 1174，部分新页面可能依赖默认文案。建议：以 Casdoor en/zh 文案做场景与术语对照（Apache-2.0 署名，不复制结构），先打磨 zh-CN/zh-TW/en 三语；建立 Top 错误码三段式文案与空态组件；参考 ConsoleTour 与 EditionTour 做基于路由的可关闭引导（localStorage 记忆、不遮挡关键操作），并在 demo profile 中提供合成示例租户与数据，让评估者 5 分钟内点遍登录、控制台、审计、通知与应用配置主流程。

---

## 8. 证据索引（仓库相对路径）

### 8.1 Casdoor 仓库

- 应用与组织模型：`object/application.go`、`object/organization.go`、`object/user.go`、`object/group.go`、`object/invitation.go`
- 授权模型：`object/role.go`、`object/permission.go`、`object/model.go`、`object/adapter.go`
- 会话与审计：`object/session.go`、`object/record.go`、`object/get-dashboard.go`、`object/get-dashboard-security.go`
- Provider 与通知：`object/provider.go`、`object/webhook.go`、`object/webhook_events.go`、`object/notification.go`、`notification/`（20 渠道）
- 认证与 MFA：`object/verification.go`、`object/verification_ip.go`、`object/mfa_totp.go`、`object/mfa_sms.go`、`object/mfa_push.go`、`object/mfa_radius.go`、`object/mfa_remember.go`、`object/mfa_step_up.go`、`object/kerberos.go`、`object/authzen.go`
- 同步与扩展：`object/syncer.go`、`sync/database.go`、`sync/database_canal.go`
- 商业与 AI：`object/product.go`、`object/plan.go`、`object/pricing.go`、`object/order.go`、`object/order_pay.go`、`object/payment.go`、`object/subscription.go`、`object/subscription_renew.go`、`object/subscription_role.go`、`object/coupon.go`、`object/coupon_apply.go`、`object/transaction.go`、`object/transaction_validate.go`、`object/agent.go`、`object/agent_a2a.go`、`object/agent_connection.go`、`object/flow.go`、`object/flow_action.go`、`object/form.go`、`object/entry.go`、`object/integration.go`
- 控制器与路由：`routers/router.go`、`routers/*_filter.go`、`controllers/base.go`、`controllers/util.go`、`controllers/account.go`、`controllers/consent.go`、`controllers/cas.go`、`controllers/oauth_dcr.go`、`controllers/oauth_par_ciba.go`、`controllers/authzen.go`
- 协议目录：`scim/`、`ldap/`、`radius/`、`idp/`、`captcha/`、`storage/`、`pp/`、`i18n/locales/`、`mcpself/`、`mcp/`
- 前端：`web/src/pages/`（105 个页面）、`web/src/pages/auth/`（17 个认证页）、`web/src/components/auth/`、`web/src/components/application/`、`web/src/components/common/ConsoleTour.tsx`、`web/src/pages/ProviderEditPage.tsx`、`web/src/pages/UserEditPage.tsx`、`web/src/pages/AccountPage.tsx`、`web/src/pages/ThemePreviewPage.tsx`、`web/src/locales/`
- 部署与数据：`Dockerfile`、`docker-compose.yml`、`k8s.yaml`、`manifests/`、`conf/app.conf`、`init_data.json.template`、`object/ormer.go`、`upgrade/`
- 许可证：`LICENSE`（Apache License 2.0）；SDK 列表见 `README.md`

### 8.2 GuliangIAM 仓库

- 工程契约：`AGENTS.md`、`CLAUDE.md`、`docs/GuliangIAM-开发规范.md`、`docs/engineering/review-playbook.md`
- 设计文档：`docs/design/refactor/blueprint.md`（§13）、`docs/design/ux/auth-branding-experience.md`（GL-IAM-DES-015）、`docs/design/ux/profile-information-architecture.md`（GL-IAM-DES-014）、`docs/design/ux/provider-unified-entry.md`（GL-IAM-DES-016）、`docs/design/iam/core.md`、`docs/design/auth/authentication.md`、`docs/design/protocol/protocols.md`、`docs/design/frontend/console.md`、`docs/design/governance/identity-governance.md`
- 注册表：`contracts/registries/provider-kinds.yaml`、`contracts/registries/permissions.yaml`、`contracts/registries/signin-methods.yaml`、`contracts/registries/grant-types.yaml`、`contracts/registries/notification-events.yaml`、`contracts/registries/open-items.yaml`、`contracts/registries/known-red.yaml`、`contracts/registries/env.yaml`
- Schema：`contracts/schema/20_identity.yaml`（applications/app_oauth_config/app_signin_config/app_saml_config/app_form_config/app_network_config/app_client_secrets/app_client_jwks/app_client_jwks_uris/application_provider_bindings/user_mfa_config 等）、`contracts/schema/30_authz.yaml`
- 后端域：`internal/domain/notifications/`（channel/template/policy/delivery/notification/ports/repository）、`internal/domain/privacy/`（consent/dsar/erase/export/repository）、`internal/domain/invitations/invitation.go`、`internal/domain/webhooks/webhook.go`、`internal/domain/syncers/`、`internal/domain/adapters/`、`internal/domain/agents/`、`internal/domain/aigateway/`、`internal/domain/mcpservers/`、`internal/domain/llm_api_keys/`、`internal/domain/gateway/`、`internal/domain/products/`、`internal/domain/plans/`、`internal/domain/pricings/`、`internal/domain/orders/`、`internal/domain/payments/`、`internal/domain/subscriptions/`、`internal/domain/coupons/`、`internal/domain/transactions/`、`internal/domain/metering/`、`internal/domain/pay_recon_items/`
- 应用与传输层：`internal/app/auth/step_up.go`、`internal/app/auth/permissions_query.go`、`internal/transport/http/api/v1/auth/auth_rbac_models.go`、`internal/transport/http/api/v1/applications/handler.go`、`internal/transport/http/api/v1/applications/chi.go`、`internal/transport/http/api/v1/privacy/chi.go`、`internal/transport/http/api/v1/system/chi.go`
- 前端：`web/src/pages/account/`（十个 Section 与 `useAccountPage.ts`）、`web/src/pages/applications/tabs/`、`web/src/pages/audit/`、`web/src/pages/notifications/`、`web/src/pages/notification-providers/`、`web/src/pages/webhooks/`、`web/src/pages/webhook-events/`、`web/src/pages/sessions/`、`web/src/pages/device/`、`web/src/pages/mfa/`、`web/src/pages/risk/`、`web/src/pages/records/`、`web/src/pages/tokens/`、`web/src/pages/tickets/`、`web/src/pages/syncers/`、`web/src/pages/models/`、`web/src/pages/agents/`、`web/src/pages/ai-gateway/`、`web/src/pages/mcp-servers/`、`web/src/pages/gateway/`、`web/src/pages/products/` 等商业页面、`web/src/shared/lib/auth-signin-items.ts`
- 运维与数据：`docker-compose.yml`、`deploy/`、`deploy/alertmanager-rules.yml`、`docs/operations/deployment.md`、`docs/operations/runbook.md`、`docs/operations/backup-and-dr.md`、`docs/operations/rollback.md`、`db/seeds/V1__guliangiam_seed_init.sql`、`internal/bootstrap/`、`cmd/migrate`
- 架构决策：`docs/adr/`（ADR-009 密钥、ADR-012 OpenAPI、ADR-022 声明式 Schema、ADR-023 多方言、ADR-026 工作负载联邦、ADR-027 风险 step-up、ADR-031 MySQL 审计链、ADR-033 Face ID SPI、ADR-034 上下文边界、ADR-035 支付 SPI、ADR-039 上下文边界门禁）

---

## 9. 未验证边界（禁止当作已验收事实）

1. 本报告基于 2026-12-21 两个仓库工作树的静态阅读，未启动服务、未做浏览器端到端验证；所有"已有/存在"均指代码或声明文件层面，不代表运行期行为正确。
2. Casdoor 外部 SDK 仓库、`ee/` 商业目录、官方文档站与托管服务均不在本次只读克隆内；SDK 能力、ee 中 AI/商业能力与许可条款为 L5 未验证，尤其 J11（LLM/向量/Embedding）不得据本报告宣称 Casdoor 开源版具备或不具备完整能力。
3. Casdoor 的 Magic Link、游客登录、插件 SDK、备份工具、HA 部署、Swagger 注解完整度、若干 Provider 测试函数位置未在本轮逐行证实，已在表中明确标注。
4. GuliangIAM 侧：密码历史/过期策略、账号中心语言主题偏好、组织 account_items 端点落地、SCIM 端点完整覆盖、审计哈希链 PG/MySQL 实现细节、保留期清理作业、SIEM 外发、备份脚本、安全看板、forms/entries/actions 能力边界、DCR 组织策略、RAR/Backchannel Logout 等均需回到 Schema、路由与测试核实，报告中以"未验证/以代码为准"标注，不得作为关闭开放项的证据。
5. `OPEN-API-108`（step-up 敏感操作强制覆盖）、DPoP 全 grant 覆盖（open-items 约 1350 行）、`OPEN-API-105/106/112` 等仍处 open；本报告的产品优先级不改变其安全与发布含义。
6. 工作量 S/M/L/XL 为产品侧粗估，未经过技术 spec、依赖分析与团队产能校准。
7. Casdoor 前端当前主栈为 Radix/Tailwind/shadcn 系（`web/package.json` 未见 Ant Design 依赖），旧 `web-old/` 仍在仓；本报告未核实两套前端的构建/发布关系与 `web-old` 是否仍被官方维护。
8. 统计数字（233/100/506/105/17/3109/2891/11、128/123/45/11/941/370/92/14/1174/8/20/26/11/13 等）来自本轮文件计数与注册表阅读，可能随提交变化；引用时应回到对应文件重新计数。
9. 报告未覆盖 Casdoor 全部 100 个控制器与全部前端页面的逐页交互审计；全量交互盘点仍以 GuliangIAM 仓库 `.trae/documents/` 下最新清单与 `docs/engineering/review-playbook.md` 方法为准（若该目录再次因环境重建丢失，需重新运行审计脚本生成）。
10. 本报告不包含任何漏洞扫描、渗透测试或攻击性验证；Casdoor 仓库安全规则将 AI 漏洞扫描视为网络攻击，本报告严格限定于产品功能与架构对标。
11. 本报告不构成法律意见；Apache-2.0 代码/文案复用、第三方支付/AI/短信渠道合规、数据出境与个人信息保护需法务与安全评审。
12. 报告生成的 HTML 为静态自包含阅读视图，未做跨浏览器/打印像素级回归；如需正式发布，应以 Markdown 为事实源重新经受控文档流程生成。

---

## 10. 交接说明

- 本次任务仅新增两个报告文件（Markdown 事实源与由其生成的自包含 HTML）以及在 GuliangIAM 仓库 `artifacts/` 目录的同名备份副本；未修改 Casdoor 与 GuliangIAM 的任何产品代码、Schema、注册表或生成物，未执行 git add/commit/push。
- Casdoor 仓库保持只读、工作树干净；GuliangIAM 仓库除 `artifacts/` 下未跟踪副本（如该目录未被 Git 忽略，`git status` 会显示为 untracked）外无其他变更。
- 后续若进入实施：P0 各项应分别按 AGENTS §4.1 的前端流、Schema 流、API 流或安全流建立 spec 与验收标准；任何 Schema/注册表变更必须同步生成物并通过对应门禁；开放项关闭必须满足 `close_condition` 并附真实证据。
- 本报告是独立产品对标过程文件，不属于 `docs/` 受控 SDLC 文档；若要将其中结论转入正式设计/需求，请在对应受控文档中按文档治理要求编号、评审并记录版本，不要直接把本报告当作已批准设计。


---
doc_id: GL-IAM-SEC-005
title: 身份绑定生命周期安全规格：受控绑定票据、解绑再认证与六类负向测试
version: 1.0.0
status: draft
owner: 安全负责人（文档工程师代笔）
approver: null
baseline: b1d9942
upstream:
- GL-IAM-SEC-000
- GL-IAM-DES-003
downstream:
- GL-IAM-REL-005
related:
- docs/security/README.md
- docs/design/auth/authentication.md
- docs/design/governance/identity-governance.md
- docs/release/negative-test-acceptance-ledger.md
- docs/acceptance-criteria.md
- docs/requirements/data.md
- contracts/schema/20_identity.yaml
- contracts/registries/state-machines.yaml
- contracts/registries/events.yaml
- contracts/registries/open-items.yaml
- contracts/registries/short-lived-state.yaml
- internal/app/auth/social_login.go
- internal/transport/http/api/v1/users/routes.go
- artifacts/04-security-review.md
- scripts/dev/casbin-tenant-ccbupt.sql
classification: internal
---

# 身份绑定生命周期安全规格：受控绑定票据、解绑再认证与六类负向测试

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-24 | 安全负责人（文档工程师代笔） | 吸收外部高校统一身份认证方案评审中已裁决的身份绑定生命周期增量：受控绑定端点与一次性票据目标规格、查重与冲突处置、解绑再认证、状态与审计事件、NEG-01～06 负向测试映射；全部为目标规格，不代表代码存在或验收通过；approver 留空 | 待评审 |

## 1. 目的、范围与证据口径

本文件把外部高校统一身份认证方案架构评审中已裁决吸收的身份绑定安全要求转写为受控安全规格，覆盖统一认证、用户与身份管理、安全审计三个相关域。EduNexus 数据模型、教务/人事业务实体、企业微信项目交付拓扑、商务报价与 AI 网关不在本文件范围。

证据口径沿用 [安全审计导航与判定口径](README.md) 第 3 节的 L1–L6 分级与仓库证据标签：

- [代码事实] 以基线提交 `b1d9942` 的静态阅读与检索为准，未运行构建、测试或真实数据库；静态结论不等同运行验证。
- [契约事实] 以 `contracts/schema/*.yaml`、`contracts/registries/*.yaml` 与路由声明为准。
- [目标规格] 本文件提出的应然要求，是下一迭代的实施与验收依据，不代表基线代码具备对应能力。
- [外部输入] 来自外部高校方案或评审材料的主张（含时限、字段、合规日期），须经联调、法务或安全评审确认。
- [待确认] 尚无权威事实源或须由责任人裁决的事项。

本文件先规格、后实施：本次变更只包含文档与文档 ID 登记，不修改代码、Schema、契约注册表、门禁与生成物（追溯矩阵由文档扫描重生成除外）。新端点、票据表、状态机、事件键与前端入口均属下一迭代目标，实施时必须先走 ADR 裁决，再按 Schema 声明、生成器、契约登记、全量门禁与测试的顺序落地。

六类负向测试与验收条件的逐项台账、证据要求和签署位见 [上线验收台账](../release/negative-test-acceptance-ledger.md)（GL-IAM-REL-005）。

## 2. 事实基线与差距

### 2.1 既有结构与状态机（契约事实）

- `user_identities` 表声明于 [20_identity.yaml](../../contracts/schema/20_identity.yaml)，承载 `user_id`、`provider_id`、`identity_type`、`subject`、`provider_account`、`profile_snapshot`、`linked_at`、`link_state` 等列；唯一约束 `uq_identity_provider_subject (identity_type, provider_id, subject)` 不含租户列。租户隔离经 `user_id → users.organization_id` 子查询实现，在租户隔离分类中属 indirect 类，PostgreSQL RLS 与 MySQL 显式谓词的差异以 ADR-023 与 `contracts/registries/tenant-isolation.yaml` 为准。
- `link_state` 四态 `auto_linked / merge_pending / linked / rejected` 登记于 [state-machines.yaml](../../contracts/registries/state-machines.yaml) 的 `user_identities_merge`，迁移为 `auto_linked → merge_pending → linked | rejected`，`linked` 与 `rejected` 为终态；safeguard 包括：邮箱未验证的外部断言不得自动绑定；`merge_pending` 期间本地账号可正常登录（不阻塞）；确认操作要求本地凭据二次验证。该状态机表达的是登录期账号合并裁决语义，不等同显式绑定事务的生命周期。

### 2.2 既有绑定与解绑路径（代码事实）

- 外部身份绑定主要发生在社交登录解析期：[social_login.go](../../internal/app/auth/social_login.go) 的 `LoginWithProvider`、`loginWithProviderInTx`、`resolveSocialOrganization` 等函数先按 `(provider_id, subject)` 查找并对跨租户命中做拒绝处理，再按 Provider 的绑定规则匹配既有用户；未命中且组织允许自动注册时创建用户，新身份以默认 `auto_linked` 状态落库；并发歧义计数与身份更新在登录事务内处理。
- 自助面已有解绑端点：`DELETE /api/v1/auth/identities/{identityId}`（OperationID `DeleteSelfIdentity`，权限 `auth.identity:delete`，成功响应 204），路由声明位于 [routes.go](../../internal/transport/http/api/v1/users/routes.go)，处理器在同域 `chi_selfservice.go`。管理员侧另有 `PUT /api/v1/users/{id}/identities`（整体替换）与 `DELETE /api/v1/users/{id}/identities/{identityId}` 子资源端点，使用独立的管理员授权。
- 基线路由声明与 OpenAPI 中未发现“已认证会话发起显式绑定/连接新外部身份”的专用 POST 端点，也未发现一次性绑定票据的服务端结构。`/api/v1/auth/social/authorize|callback|login` 属于登录流；其能否承载“绑定意图”必须在实施前以路由声明、处理器与状态语义复核，本规格不预设其已具备绑定事务能力。

### 2.3 同类漏洞修复先例（代码事实与契约事实）

- [OPEN-API-15](../../contracts/registries/open-items.yaml) 已关闭，记录的漏洞类别是：扫码登录场景曾允许请求体自报身份并绑定到既有用户。修复后的要求固化在 `AC-COV-005`：扫码身份只取自可信会话，请求体不得指定被绑定的既有用户，confirm 必须同主体，exchange 一次性消费，并发兑换至多一个成功。该先例证明“匿名或自报身份把外部身份绑定到他人账号”是本仓真实出现并修复过的攻击面，受控绑定规格必须沿用同一信任边界。
- `AC-USER-002` 已规定身份绑定与凭证子资源的基础验收：`(provider_id,subject)` 唯一、重复绑定返回 409、跨租户子资源返回 404、解绑最后登录身份等业务保护生效、全部变更审计。

### 2.4 差距清单（目标规格对照基线）

| 编号 | 差距 | 本文件对应章节 |
|---|---|---|
| G1 | 无“已认证会话 + step-up 发起显式绑定”的专用端点与授权语义 | 3.1、6 |
| G2 | 无一次性、短时、服务端可吊销的绑定票据及其状态机 | 3.2、3.7 |
| G3 | 登录流校验链不等同绑定流；绑定意图下的企业归属、应用绑定、授权码一致性缺少端到端规格 | 3.3 |
| G4 | 绑定前多维查重、跨租户命中、软删除唯一、冲突队列与多方言部分唯一索引缺少统一规格 | 3.4 |
| G5 | 解绑/换绑的再认证强度与“至少保留一种登录方式”需在端点级固定并补负向回归 | 3.6 |
| G6 | 审计事件缺少绑定发起、确认、冲突、拒绝类别；现有事件目录只有 `user.identity.deleted`、`user.identity.replaced` 等邻近键 | 4 |
| G7 | 六类负向测试与 AC、证据等级、签署位未形成受控验收台账 | 第 5 节与 GL-IAM-REL-005 |

## 3. 受控绑定目标规格

本节为 [目标规格]。任何端点、票据、状态、事件、错误码与前端页面的新增或修改均属下一迭代，须按第 6 节顺序实施；本节的存在不构成对基线代码的变更授权。

### 3.1 发起：已认证会话、可信主体与 step-up

1. 绑定发起请求必须携带有效的本地会话与 CSRF 凭据；被绑定的目标用户、组织与租户上下文只能取自服务端可信会话与 `tenantctx`/`authtransport.TrustedOrganizationID`，请求 query/body/header 中的 `organizationId` 与 `userId` 均为不可信输入，不得作为绑定目标（AGENTS 不变量 4）。该要求与 `AC-COV-005` 修复口径一致：请求体不得指定被绑定的既有用户。
2. 发起绑定属于账户敏感操作，必须满足近期认证或 step-up；step-up 完成以 `auth.step_up.completed` 事件与服务端认证时间/AAL 投影为准，认证时效窗口按组织安全策略与 `contracts/registries/limits.yaml` 等注册表执行，本文件不新造数值。
3. 请求必须明确 Provider、应用（client）与回调方式；服务端校验 Provider 属于当前可信组织且处于启用状态、应用与 Provider 的绑定关系存在、redirect URI 与注册值精确匹配。Provider 不存在、未启用或应用不匹配按防枚举要求返回不可区分的错误语义，错误响应统一经 `route.WriteError` 与 `contracts/registries/errors.yaml` 定义，不得自造无状态错误类型。
4. 发起端点必须限流、写审计并嵌入审计/Outbox 同事务边界；不得在日志、URL 或错误信息中记录外部访问令牌、授权码、Provider secret 或票据明文。

### 3.2 一次性短时绑定票据

1. 发起成功后由服务端生成绑定票据：随机熵至少 128 bit，不得使用 UUIDv7 等含时间/结构信息的标识承载安全随机性（与 `AC-OAUTH-001` 对授权码的口径一致）；票据只以 SHA-256 等不可逆摘要落库，明文仅在创建响应或受保护的状态关联中出现一次。
2. 票据必须绑定：发起人 `user_id`、可信 `organization_id`、`provider_id`、应用 `client_id`、OAuth `state`/`nonce`、PKCE verifier 摘要、注册 `redirect_uri`、过期时间、消费状态与可选的企业归属断言（如 corpId/tenant 声明）。
3. 票据为短时状态：具体 TTL 与清理策略实施时在 `contracts/registries/short-lived-state.yaml` 登记，以注册表为唯一数值源；本文件建议的上限是分钟级（不超过 10 分钟），该建议值属 [外部输入] 转 [目标规格]，未经注册表变更与评审不得写成承诺。
4. 票据单次消费：确认/兑换必须原子完成“校验—消费—落库”，重放、过期后确认、并发确认至多一个成功；并发语义对照 `AC-IDEM-003`（并发请求恰好一次副作用）与 `AC-COV-005`（exchange 一次性）。
5. 票据目标状态机：`issued → consumed | expired | revoked`；`consumed`、`expired`、`revoked` 为终态，过期与撤销不得通过任何参数复活。该状态机是目标规格，实施时须登记 `contracts/registries/state-machines.yaml` 与/或 `short-lived-state.yaml`，并同步 CHECK、领域常量、生成类型与测试。
6. 票据不得直接出现在会被日志、Referer 或浏览器历史持久化的位置；浏览器侧通过 OAuth `state` 与服务端票据记录关联，回调只携带标准 `code`/`state`。

### 3.3 外部回调：企业、应用与授权码一致性校验

绑定意图下的外部回调除满足登录流既有校验（[DES-003](../design/auth/authentication.md) 第 8 节：state、nonce、PKCE、issuer、audience、签名、时效、邮箱验证、授权码一次性）外，还必须满足以下绑定专用断言：

1. **票据一致**：回调 `state` 必须命中未消费、未过期的绑定票据，且回调会话主体与票据发起人一致；不允许在无有效票据时把回调转为“隐式绑定到当前邮箱用户”。
2. **企业归属**：外部身份必须属于该 Provider 配置声明的企业/租户目录（例如企业微信 corpId、OIDC 受信 tenant/hd 类声明）；具体 claim 名称、校验方式与厂商字段以真实联调证据和 `contracts/registries/provider-fields.yaml` 为准，未完成真实租户联调前不得宣称互操作已验证。
3. **应用绑定**：回调的 `client_id`/audience、redirect URI 与票据登记的应用完全一致；防止“为应用 A 发起的绑定被应用 B 的回调消费”。
4. **授权码校验**：授权码一次性兑换、PKCE S256 校验、客户端认证按客户端类型执行；兑换失败、重放或过期按 OAuth/OIDC 协议错误契约响应，不使用管理面错误信封。
5. **禁止自动注册旁路**：绑定模式回调不得进入社交登录的“未命中即自动注册新用户”分支；未通过查重、企业归属或邮箱验证的断言进入拒绝或冲突流程（见 3.4），不得创建新用户或新身份。
6. **协议边界**：OIDC/SAML/CAS/SCIM 等协议错误分别经 `WriteOAuthError`/`WriteProtocolError`/`WriteSCIMError` 等既定出口返回；SCIM 冲突的错误体与重复同步语义遵循 `AC-PROTO-006`。

### 3.4 绑定前查重、冲突与多方言约束

1. **三重查重**：
   - 协议主体查重：`(identity_type, provider_id, subject)` 唯一，重复绑定返回确定性 409（`AC-USER-002`）；
   - 业务键查重：同一租户内外部权威业务键（如企业微信 UserID、校方学号/工号对应的 `external_id` 或 `provider_account`）是否已绑定到其他本地用户；
   - 用户侧查重：该本地用户是否已绑定同一 Provider 的其他 subject，以及解绑/换绑后是否仍保留至少一种可用登录方式。
2. **跨租户命中**：跨租户的身份子资源按防枚举口径返回 404 或统一的冲突响应，不得在响应中泄露他租户主体、邮箱或组织信息；跨租户尝试必须写安全审计（对照 `AC-TENANT-001`、`AC-TENANT-002`、`AC-RLS-001`、`AC-RLS-002`）。
3. **并发与唯一约束权威**：应用层查重不能替代数据库唯一约束；并发提交以唯一约束冲突为最终裁决，捕获后返回 409 且不得产生重复身份（`AC-IDEM-002` 同键异体 409、`AC-IDEM-003` 恰好一次副作用）。
4. **软删除记录**：查重与唯一约束设计必须覆盖软删除场景下的业务唯一性，避免“删除—重建—再绑定”产生重复主体或唯一键冲突，验收口径参照 `AC-DATA-005`。
5. **部分唯一索引的方言边界**：若需要“租户内同一外部身份仅存在一条 ACTIVE 绑定”的部分唯一索引，PostgreSQL 可直接表达；MySQL 不支持部分索引（ADR-023 多方言抽象、`OPEN-API-105`、`OPEN-API-106` 的真实库证据边界），必须给出 MySQL 等价方案（生成列、应用事务加显式 `organization_id` 谓词与冲突处理），并在双方言隔离库完成并发与回放验证；不得仅凭 DDL 可生成或进程可启动宣称方言等价。
6. **冲突队列与人工裁决**：同已验证邮箱、同外部业务键或多义匹配等疑似冲突进入 `merge_pending`/冲突队列，沿用既有 safeguard：邮箱未验证的外部断言不得自动绑定；确认必须完成本地凭据二次验证；待裁决期间不授予超出既有账号的权限，也不阻塞本地账号正常登录。人工合并/拒绝/批准属于高风险操作，需要独立授权、step-up 与审计。`OPEN-API-94` 表明产品内高风险审批票的申请/审批通路存在缺口，在该缺口关闭前，不得假设已有产品内审批台账可直接承载绑定冲突裁决；可先以离线审批加受控运维流程过渡，但必须保留审批人、时间、依据与审计证据。
7. **权威源边界**：校方人员权威（EduNexus/教务/人事）属于外部权威源；将外部系统设为身份权威、弱化本地租户边界或绕过职责分离必须按 ADR-030 的复审条件重新裁决。IAM 不复制 `person_affiliation`、教务业务角色等外部模型；教务/教师业务的 DEPT/SELF 与数据范围由外部业务系统闭包裁剪，[代码事实] `scripts/dev/casbin-tenant-ccbupt.sql` 注释明确本仓不存在 `/api/v1/lims/*`、`/api/v1/hrms/*` 路由。

### 3.5 确认落库、状态与审计

1. 确认请求必须由原发起人会话提交，服务端重新比对票据中的用户、组织、应用与回调断言；比对通过后在同一 UnitOfWork 事务内完成票据消费、`user_identities` 写入/更新、审计与 Outbox 事件，不得跨事务产生“票据已消费但绑定未落库”或反向的不一致。
2. `profile_snapshot` 继续承载非结构化 Provider 资料，但禁止存储证明文证件（身份证号、护照号）、证件影像、人脸图像/模板、生物特征或可直接复用的凭据；确需留存的敏感字段必须加密、脱敏并纳入列加密与访问审计（参照 `docs/requirements/data.md` 数据分类与 `scripts/check-encrypted-columns.py` 口径）。
3. 绑定成功后更新会话中的身份投影；后续授权、SCIM 映射与审计以落库身份为准。
4. 审计与事件的目标键见第 4 节；事件 payload 与审计详情不得包含证件号、完整手机号、票据/令牌明文。

### 3.6 解绑、换绑与再认证

1. 自助解绑沿用 `DELETE /api/v1/auth/identities/{identityId}`；处理器必须校验身份属于当前可信用户与可信组织，跨租户或他人身份返回 404，不得通过枚举响应判断身份是否存在。
2. 解绑属于账户敏感操作，必须要求近期认证或 step-up；若实施前复核发现基线端点仅依赖普通会话，step-up 强化属于下一迭代安全要求，以路由/中间件声明与测试固定，本文件不替基线宣称该强度已存在。
3. **最后登录身份保护**：当解绑会导致该用户失去全部可用登录方式（无密码、无可用 MFA/通行密钥、无其他外部身份）时必须拒绝，或按经批准的组织账号恢复流程处理；该保护与 `AC-USER-002` 的“解绑最后登录身份等业务保护生效”一致。
4. 解绑的撤权传播（相关会话、refresh family、access token、下游 SSO 会话、Casbin 缓存）按 [撤权传播矩阵](revocation-propagation-matrix.md)（GL-IAM-SEC-006）“身份解绑/换绑”行执行；解绑审计使用既有 `user.identity.deleted` 事件。
5. 换绑按“新绑定完整走 3.1–3.5 + 旧绑定按本节解绑”的组合事务或带补偿的编排实现；不得通过管理员整体替换端点绕过自助绑定的查重与确认，也不得把管理员端点当作自助端点使用。
6. 管理员身份子资源操作（`PUT`/`DELETE /api/v1/users/{id}/identities[...]`）保持独立的 `users:write` 类授权、跨租户 404、防自我提权与全量审计；其授权模型与自助端点不得混用。

### 3.7 目标状态机与既有合并状态机的关系

基线的 `user_identities_merge` 四态描述“登录期自动链接后的账号合并裁决”，本文件描述的是“显式发起—票据—回调—确认—撤销”的受控绑定关系生命周期，两者重叠但不等价。下一迭代必须以新 ADR 裁决二者关系，候选方向包括：

- 扩展 `link_state` 枚举承载绑定票据与撤销语义（涉及 CHECK、数据迁移、领域常量、前端联合类型与 i18n）；
- 保留合并状态机，另设绑定票据状态机与绑定关系状态（如 `pending_confirmation / active / revoked / conflict`），通过外键或引用关联；
- 以票据状态机加既有身份行 `link_state` 组合表达，避免新增平行身份表。

在 ADR 裁决前，禁止直接新建 `user_identity_link` 之类的平行表或手写迁移形成第二事实源（AGENTS 不变量 1、7 与 ADR-022 的声明式 Schema 流程）。新 ADR 编号以 `contracts/registries/doc-ids.yaml` 与 `docs/adr/` 文件序列的下一可用编号为准，本文件不预占编号。无论选择哪种方向，状态迁移、注册表、CHECK、生成类型、迁移与回滚、四方言 DDL、前端类型与语言键、测试必须在同一变更中提交并通过零差异门禁。

## 4. 审计事件与敏感字段

[契约事实] `contracts/registries/events.yaml` 的 `user` 域已登记 `user.identity.deleted`、`user.identity.replaced`、`user.credentials.updated`、`user.password.reset`、`user.sessions.force_logged_out`、`user.sso_logout` 等键，`auth` 域已登记 `auth.step_up.completed`、`auth.session.revoke`、`auth.password.changed` 等键；目录中不存在绑定发起、绑定确认或绑定冲突类事件键。

下表为 [目标规格]，实施时新增事件键必须先登记 `events.yaml` 并通过事件/生成物一致性门禁：

| 时机 | 建议目标事件键（待登记） | 审计要点（脱敏） | 可复用的既有事件 |
|---|---|---|---|
| 绑定发起 | `identity.binding.initiated` | 发起人、组织、Provider、应用、票据标识哈希、认证时间/AAL | `auth.step_up.completed` |
| 绑定确认成功 | `identity.binding.confirmed` | 票据哈希、Provider subject 摘要、匹配方式、是否经冲突裁决 | `user.identity.replaced`（涉及替换时） |
| 绑定被拒绝/票据重放 | `identity.binding.rejected` | 拒绝原因类别、票据哈希、来源 IP/UA 摘要；不记录令牌与授权码 | `auth.login.failed` 类风险事件 |
| 查重冲突 | `identity.binding.conflict` | 冲突类型（主体/业务键/跨租户/软删除）、涉及身份的不可逆摘要、裁决状态 | `user.identity.replaced` |
| 解绑/换绑 | 沿用并补充明细 | 身份 ID、Provider、是否最后登录方式、step-up 证据、传播范围 | `user.identity.deleted`、`user.sessions.force_logged_out` |

审计记录与登录条目的保留期限以 [数据需求](../requirements/data.md) 第 4.1 节和 `contracts/registries/lifecycle.yaml` 为唯一数值源；安全调查、法律保全或未闭环审计链期间暂停清理。事件与审计详情禁止包含：密码与密码哈希以外的凭据明文、令牌/授权码/票据明文、身份证号与证件影像、人脸图像或模板、完整银行卡号、未经脱敏的手机号与邮箱（脱敏规则按凭据/敏感字段门禁执行）。

## 5. 六类负向测试规格

六类负向测试的完整 Given/When/Then、证据归档、责任签署位见 [GL-IAM-REL-005 台账](../release/negative-test-acceptance-ledger.md)；本节固定攻击模型与必须满足的安全断言。编号采用 `NEG-01`～`NEG-06`，仅为台账索引，不是批次编号。

| 编号 | 负向场景 | 必须成立的安全断言 | 主映射 AC | 建议自动化层级 |
|---|---|---|---|---|
| NEG-01 | 冒用学号/工号绑定他人账号 | 目标主体只取自服务端可信会话；请求体/回调中指定他人用户或他人学号工号被忽略或拒绝；不产生指向他人的绑定；跨主体尝试审计 | `AC-USER-002`、`AC-COV-005`、`AC-TENANT-001`、`AC-TENANT-002` | L4 Go HTTP 集成；学号权威侧为 L5/L6 |
| NEG-02 | 重复绑定、并发回调与票据/授权码重放 | 同一外部身份至多一条有效绑定；票据与授权码原子单次消费；并发回调至多一个成功；重放返回 409/`invalid_grant` 且无重复副作用 | `AC-USER-002`、`AC-IDEM-002`、`AC-IDEM-003`、`AC-OAUTH-001` | L4 并发与重放测试（隔离库 `-p=1`） |
| NEG-03 | 成员离职后登录与访问 | 离职/SCIM DELETE/组成员移除联动用户状态、会话、refresh family 与下游渠道；停用主体重新登录被拒绝；外部企业微信与教务渠道侧注销需外部沙箱证据 | `AC-USER-001`、`AC-SESSION-001`、`AC-RISK-002`、`AC-PROTO-006` | L4 本地链路；L6 外部沙箱 E2E |
| NEG-04 | 毕业身份仍访问教师业务 | IAM 侧角色/组/策略投影与令牌、会话按教育状态变更撤销；教师业务的 DEPT/SELF/ABAC 断言在外部业务系统验证；仓内无教务业务路由，不虚构逐号 AC | `AC-TENANT-001`、`AC-TENANT-002`、`AC-REBAC-002` | L6 EduNexus/教务沙箱端到端 |
| NEG-05 | 停用后旧会话与旧令牌仍有效 | 被撤会话、适用 refresh/access token 在注册传播上界内失效；内省与请求探针记录实际传播时长；按 SID 级联撤销缺口按 GL-IAM-SEC-006 第 5 节专项复验，不得视为已闭环 | `AC-RISK-002`、`AC-SESSION-001`、`AC-SESSION-002`、`AC-SESSION-004`、`AC-TOKEN-006`、`AC-TOKEN-016`、`AC-PDX-010`、`AC-AUTH-009` | L4/L5 隔离 PG 与 MySQL；S-13 四步探针 |
| NEG-06 | SCIM 冲突导致重复建号/重复身份 | 重复请求幂等返回既有对象或确定性 409 uniqueness；并发同步不产生重复用户与重复身份；下游冲突进死信与原因映射，不自动改写外部权威数据 | `AC-PROTO-002`、`AC-PROTO-006`、`AC-COV-013`、`AC-COV-015`、`AC-DATA-005` | L4 SCIM 集成；真实厂商为 L5 |

NEG-01、NEG-02、NEG-05、NEG-06 的本地链路可在本仓以 Go HTTP/应用集成测试自动复验，必须使用新建的隔离 PostgreSQL 18 库（`POSTGRES_TEST_DSN` 指向隔离库，多包共享 DSN 时 `-p=1` 串行；MySQL 用独立隔离库与显式租户谓词），禁止连接共享开发库执行清表或迁移。NEG-03 的企业微信/EduNexus/教务侧与 NEG-04 全链路依赖外部沙箱，属 L5/L6 证据；在外部环境可用前保持“待外部验证”，并在验收台账中写明阻塞原因与可复验步骤，不得为减少开放项数量而关闭（AGENTS 不变量 9）。

## 6. 下一迭代实施边界

以下事项在本次文档变更中均不实施，列为下一迭代候选范围；进入实施需明确授权并按 AGENTS 能力矩阵执行：

1. ADR 裁决：绑定票据形态、绑定关系状态机与 `user_identities_merge` 的关系、登录流自动链接与显式绑定的策略边界、跨租户 subject 与外部业务键处理、方言唯一索引方案。
2. 契约与结构：`contracts/schema/20_identity.yaml` 声明式演进、`state-machines.yaml`、`short-lived-state.yaml`、`events.yaml`、错误码与权限点登记；由生成器产出迁移、回滚、四方言 DDL、OpenAPI 与前端类型，并通过零差异门禁；禁止手改生成物与历史迁移。
3. 后端：绑定发起/确认/查询端点、app 用例、双方言仓储、UnitOfWork 事务、审计与 Outbox、step-up 中间件、限流与防枚举。
4. 前端：绑定/确认/冲突提示页面与 14 语言键、帮助文本与表单模式门禁。
5. 测试与验收：NEG-01～06 自动化、S-13 动态复验（见 GL-IAM-SEC-006）、隔离 PG/MySQL 证据、外部沙箱 E2E 与 `open-items.yaml` 按关闭条件登记。
6. 合规与法务：企业归属 claim、教育状态策略、证件/盲索引方案（评审 A-11 建议的 HMAC 盲索引与密钥分离）须经安全与法务评审；盲索引、证件存储与保留期变更属于契约/加密域变更，不在本文件授权范围。

删除或重命名既有 API、改变安全默认值、新增用户可见文案语言键、修改注册表数值与生产/共享库写操作，仍须按 AGENTS 不变量 10 单独确认。

## 7. 证据等级与未验证边界

- 本文件的仓库事实来自基线 `b1d9942` 的 L1 静态阅读与 L2 契约/注册表核对；未执行 `go build`/`go test`、真实 PostgreSQL/MySQL、迁移重放、前端门禁或浏览器 E2E。
- 外部高校方案中的票据 TTL、撤权 SLA、企业微信字段、教务状态与合规日期均为 [外部输入]，未经真实环境联调、注册表登记或法务/测评机构书面确认前，不构成产品承诺或验收结论。
- 所有 [目标规格] 条目在对应代码、契约、测试与签署证据齐备前状态为“待验证”；本文件为 `draft`，`approver` 为 `null`，不代替安全、架构、测试或发布责任人的批准。
- NEG-03/NEG-04 的外部系统链路、NEG-05 的 S-13 传播语义、NEG-06 的真实 SCIM 厂商互操作，是明确的未验证边界；验收台账 GL-IAM-REL-005 保留对应签署位与证据要求。

## 8. 关联文件

- 安全导航与证据口径：[GL-IAM-SEC-000](README.md)
- 认证设计（外部身份与账号链接、会话令牌撤销）：[GL-IAM-DES-003](../design/auth/authentication.md)
- 身份治理（JML、SSF/CAEP、对账）：[GL-IAM-DES-008](../design/governance/identity-governance.md)
- 撤权传播矩阵：[GL-IAM-SEC-006](revocation-propagation-matrix.md)
- 合规表述基线：[GL-IAM-SEC-007](compliance-claims-baseline.md)
- 上线验收台账：[GL-IAM-REL-005](../release/negative-test-acceptance-ledger.md)
- 验收条件：[acceptance-criteria.md](../acceptance-criteria.md)
- 数据保留与分类：[data.md](../requirements/data.md)
- 结构契约：[20_identity.yaml](../../contracts/schema/20_identity.yaml)
- 状态机注册表：[state-machines.yaml](../../contracts/registries/state-machines.yaml)
- 事件注册表：[events.yaml](../../contracts/registries/events.yaml)
- 开放项注册表：[open-items.yaml](../../contracts/registries/open-items.yaml)
- 社交登录代码：[social_login.go](../../internal/app/auth/social_login.go)
- 身份子资源路由：[routes.go](../../internal/transport/http/api/v1/users/routes.go)
- 安全评审 S-13 来源：[04-security-review.md](../../artifacts/04-security-review.md)
- 高校租户边界脚本：[casbin-tenant-ccbupt.sql](../../scripts/dev/casbin-tenant-ccbupt.sql)

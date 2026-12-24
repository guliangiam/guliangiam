---
doc_id: GL-IAM-SEC-006
title: 撤权传播矩阵：触发源、撤销对象、时限目标与验证方法
version: 1.0.0
status: draft
owner: 安全负责人（文档工程师代笔）
approver: null
baseline: b1d9942
upstream:
- GL-IAM-SEC-000
- GL-IAM-DES-003
- GL-IAM-DES-008
downstream:
- GL-IAM-REL-005
related:
- docs/security/README.md
- docs/security/binding-lifecycle-security-spec.md
- docs/design/auth/authentication.md
- docs/design/governance/identity-governance.md
- docs/acceptance-criteria.md
- docs/requirements/data.md
- docs/requirements/functional.md
- contracts/registries/open-items.yaml
- contracts/registries/events.yaml
- contracts/registries/lifecycle.yaml
- contracts/registries/slo.yaml
- contracts/registries/short-lived-state.yaml
- internal/app/auth/logout.go
- internal/app/auth/token_revocation.go
- internal/app/auth/authorization_code.go
- artifacts/04-security-review.md
classification: internal
---

# 撤权传播矩阵：触发源、撤销对象、时限目标与验证方法

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-24 | 安全负责人（文档工程师代笔） | 吸收外部高校方案评审中的撤权传播增量：六类触发源 × 五类撤销对象矩阵、时限口径（注册表 TTL、RISK-012 测量要求与外部建议 SLA 分层）、验证方法与证据要求；如实登记 S-13 按 SID 级联撤销缺口及隔离复验步骤，不写成已闭环；approver 留空 | 待评审 |

## 1. 目的、口径与证据标签

本文件把“撤权后多久、通过什么路径、如何证明会话与令牌全部失效”整理为可执行的传播矩阵，覆盖统一认证、用户与身份管理、安全审计相关范围，服务于高校试点上线准入与 [GL-IAM-REL-005 上线验收台账](../release/negative-test-acceptance-ledger.md)。

- [代码事实] 基线提交 `b1d9942` 的静态阅读与检索结论，未运行构建、测试或真实数据库。
- [契约事实] 需求、AC、事件、保留期与 SLO 注册表的登记内容。
- [目标规格] 必须达到的撤权传播要求与验证口径，不代表基线代码或运行环境已经满足。
- [外部输入] 外部高校方案提出的时限建议（如 P95 分钟级、高风险秒级），属于待登记、待实测的项目 SLA 候选，不是产品承诺。
- [待确认] 须由架构、安全、SRE 与法务/校方裁决的事项。

本文件不修改任何代码、注册表数值与门禁；S-13 与 `OPEN-API-105/106` 等开放项的状态保持不变，任何关闭必须另有实现、测试或正式裁决证据（AGENTS 不变量 9）。

## 2. 撤销对象与权威源

| 对象 | 权威源与基线机制（代码事实/契约事实） | 撤权要点 |
|---|---|---|
| SSO 服务端会话 | 数据库支撑的会话行与 `gl_sess_` 高熵凭据（ADR-040）；会话状态机含 `active/idle/expired/revoked`（ADR-013）；敏感请求校验会话行、凭据哈希、过期、撤销与用户活性，见 [DES-003](../design/auth/authentication.md) 第 9.1 节 | 撤销以数据库事务提交为权威点；Redis/进程内缓存仅为可重建加速层，不是权威活性源，缓存失效或故障不得让已撤销会话重新获得长期有效性 |
| Refresh token 与 family | refresh token 绑定 client、用户/主体、会话、family、scope 与过期；刷新旋转原子标记旧 token used，已使用 token 重现时按重用策略撤销整族并告警；事件 `refresh_token.revoked`、`token.reuse_detected` | 撤权必须使 refresh 不可续期，并按会话/用户/family 维度成族撤销；仅撤销单个令牌哈希不构成传播闭环 |
| Access token | 不透明 token 以 SHA-256 摘要存储；JWT 仅在适用 profile 校验；无法逐个即时撤回时，通过 introspection、会话活性、短 TTL 与吊销版本收敛（DES-003 第 9.2 节）；RFC 7009 撤销见 `AC-TOKEN-006` | 记录“决定撤销→探针请求被拒”的实际传播时长；内省缓存、JWT TTL 与吊销版本缓存上界必须分别测量，不得用数据库更新时间代替请求拒绝时间（`RISK-012` 口径） |
| Casbin/授权缓存 | ADR-003 确立 Casbin 与租户边界分工；`internal/infra/casbin` 存在 enforce cache 与刷新能力；管理面存在引擎刷新类端点（安全评审 S-06 提示其授权范围需复核，属 Low 级加固项） | 撤权后授权缓存必须按租户/策略版本失效或在短上界内过期；跨副本缓存与数据库权威状态分别记录（`AC-RISK-002`） |
| 下游 SSO/RP 会话与外部渠道 | OIDC Back-Channel Logout（`AC-TOKEN-016`）、SSF/CAEP 事件经 Outbox 投递（`user.sso_logout`、`user.saml_slo`、`provider.logout.requested` 等事件键）、SCIM 下游与企业微信类通知/目录渠道；DES-008 第 7 节明确“接收成功不等于所有下游会话已注销” | 下游传播是异步、可重试、需对账的最终一致过程；Outbox 成功保留 7 天、dead letter 最短保留 30 天（[data.md](../requirements/data.md) 第 4.1 节）；渠道通知成功不等于权限回收 |

## 3. 撤权传播矩阵（总表）

单元格中的“事务内”指与触发动作同一数据库事务提交；“传播上界”指从撤销决定到探针请求被拒的允许时延，其数值口径见第 6 节，未登记前不得手写为承诺 SLA。

| 触发源 | SSO 会话 | Refresh family | Access token / 内省 | Casbin/授权缓存 | 下游 SSO/RP 与外部渠道 | 验证主方法 |
|---|---|---|---|---|---|---|
| 修改密码 / 管理员重置密码（4.1） | 事务内撤销其他会话，保留或要求当前会话重新认证（按组织策略） | 事务内撤销适用 family，旧 refresh 不可续期 | 短 TTL + 内省/会话活性校验；吊销版本推进 | 按用户/租户策略版本失效 | SSF CAEP 凭据变更事件、Back-Channel Logout、通知渠道 | 改密后旧 Cookie/refresh/access 探针；`AC-USER-001`、`AC-TOKEN-006`、`AC-SESSION-002` |
| 用户停用/禁用/锁定（4.2） | 用户活性校验拒绝；活动会话清零或批量 revoked | 停用主体 refresh 刷新被拒，family 联动 | 内省/请求路径在传播上界内 `active=false` 或拒绝 | 用户/角色投影与策略缓存失效 | SCIM 下游停用、SSF 事件、企微类渠道禁用/移出部门（出站适配器） | 禁用后旧会话访问 `/account`、refresh 换新、内省；`AC-USER-001`、`AC-RISK-002`；`OPEN-API-105` 有限证据 |
| 身份解绑/换绑（4.3） | 仅撤销与该外部身份相关的会话；保留其余登录方式与会话（按策略） | 撤销绑定该身份/应用的 family；不得误撤用户全部会话 | 相关应用令牌按 client/会话维度撤销或在 TTL/内省上界收敛 | 该身份带来的角色/属性投影失效后刷新缓存 | 向对应 IdP/RP 发起 logout；审计 `user.identity.deleted`/`user.identity.replaced` | 解绑后该身份重新登录、旧应用令牌、其他登录方式回归；`AC-USER-002`、GL-IAM-SEC-005 |
| 离职/JML/SCIM DELETE/组成员移除（4.4） | 停用加会话撤销；JML 检查点记录来源、外部 ID、幂等键与错误 | 同停用路径；SCIM DELETE 无论解释为停用、软删或硬删都必须处理令牌、绑定、组成员与审计 | 同停用路径 | 组成员与角色绑定投影撤销（`user.group_membership.removed`），ReBAC 一致性按 `AC-REBAC-002` | SCIM 下游 DELETE/PATCH、SSF、企微/目录连接器、对账与死信；外部权威源变更须经 ADR-030 复审条件 | 隔离 SCIM 服务端 + JML 编排测试；外部 EduNexus/企微沙箱 L6；`AC-PROTO-006`、`AC-COV-013` |
| 管理员撤销/强制下线/踢出（4.5） | 单会话/组织级批量 revoked；当前会话与最后管理员保护；批量限速、独立授权、step-up、审计 | 被踢会话 refresh 不可续期；批量结果按目标 organization 解析 | 旧 access 在传播上界内失效；内省探针 | 踢出触发相关缓存版本推进 | `user.sessions.force_logged_out`、`session.revoked.others`、Back-Channel/SSF | 单/批量踢出、跨租户 404/403、refresh 续期尝试；`AC-PDX-010`、`AC-RISK-002` |
| Family 重用/风险降级（4.6） | 风险降级可吊销会话或要求 step-up；劫持嫌疑 `session.hijack_suspected` | 检测到 used token 重用即撤销整族并告警（`token.reuse_detected`） | 同 family 已签发令牌联动撤销/拒绝 | 风险决策驱动授权收紧与缓存失效 | 风险/CAEP 事件经 Outbox 通知接收方 | 并发刷新与重用注入测试；`AC-TOKEN-001/005/006`、`AC-SESSION-003`、`AC-RISK-002` |

## 4. 触发源分项规格

### 4.1 修改密码与管理员重置

- 需求基线：`AC-USER-001` 要求管理员改密走独立端点并使既有会话/令牌失效；DES-003 第 9.2 节把修改密码列为必须联动 access token、refresh family、会话、remember-me、信任设备、授权码和协议 logout 的触发源。
- 验证步骤：密码登录建立会话并走授权码取得令牌 → 执行改密/管理员重置 → 立即用旧会话 Cookie 调用户信息端点、旧 refresh 调 token endpoint、旧 access 调受保护 API、旧令牌调 introspect → 记录各探针首次失败的时间戳；再验证新密码登录与新 family 不受影响。
- 审计与事件：`auth.password.changed`、`user.password.reset`、`user.credentials.updated` 与 `user.sessions.force_logged_out` 按实际路径落库；审计不得记录新密码或重置口令明文。

### 4.2 用户停用、禁用与锁定

- 需求基线：用户主状态机与 `AC-USER-001`、`AC-RISK-002`；停用/删除用户必须联动会话与令牌。
- [实测证据的范围] `OPEN-API-105` 处置记录包含真实 MySQL HTTP 证据：用户被 PATCH 为 disabled 后，其旧会话访问 `/account` 返回 401、活动会话清零、被禁用用户重新登录返回 401，而管理员会话保持 200。该证据是单库、单流程结果，不覆盖全跨租户矩阵、DPoP、region/crypto 路径、MySQL 调度器与所有撤销对象，不能外推为全链传播已验证。
- 验证步骤：在隔离 PG 与独立 MySQL 库分别建立“用户—会话—family—access—内省缓存”链路 → 停用 → 多探针轮询并记录传播分位 → 重新启用后确认旧凭据不会自动复活（如需恢复必须重新登录/重新授权）。

### 4.3 身份解绑与换绑

- 解绑端点、再认证与最后登录身份保护按 [GL-IAM-SEC-005 第 3.6 节](binding-lifecycle-security-spec.md) 执行。
- 撤权范围以“该外部身份建立的会话与该应用/client 的令牌”为最小充分集合；若产品策略选择解绑即撤销该用户全部会话，必须在组织安全策略与测试中固定，不得在代码中隐式扩大或缩小范围。
- 验证必须包含负向回归：解绑后其他登录方式仍可登录；被解绑 Identity Provider 的旧回调不能重新建立会话（票据/state 失效）；审计含身份 ID、操作者、step-up 证据与传播范围。

### 4.4 离职、JML 编排与 SCIM DELETE

- JML 编排要求每一步记录来源、外部 ID、幂等键、状态与错误，并可从检查点重试（DES-008 身份治理章与 ADR-030）；SCIM DELETE 无论被解释为停用、软删除还是硬删除，都必须处理会话令牌、身份绑定、组成员与审计（DES-004 协议设计）。
- 外部权威边界：将 EduNexus/人事/教务系统设为人员权威或改变租户边界，属于 ADR-030 明确的重新裁决条件；本矩阵只规定 IAM 侧撤权传播，不把教育状态（毕业、休学、校友、离校宽限期）硬编码进产品核心枚举。教育状态与宽限策略应为组织级配置或外部系统策略。
- 验证分两层：L4/L5 用隔离 SCIM 服务端与 JML 检查点测试覆盖幂等、重试、死信；L6 与真实 EduNexus/企业微信/目录厂商的离职回调、部门移除和下游会话注销必须在外部沙箱联调，证据按 GL-IAM-REL-005 归档。

### 4.5 管理员强制下线、踢出与批量撤销

- `AC-PDX-010` 给出会话可读化与踢出闭环的目标验收：单会话/批量踢出、当前会话与最后管理员保护、传播延迟后失效、refresh 不可续期、跨租户返回 404/403 且无副作用；该 AC 在文件中明确标注为目标验收、尚无执行证据。
- `AC-RISK-002` 要求批量操作限速、独立授权、step-up 与审计，不得误撤其他租户；撤销传播时延按 `RISK-012` 采集分位并纳入 SLO/告警。
- 验证必须覆盖：踢出当前会话、踢出最后一个管理员（保护逻辑）、批量限速与部分失败、跨租户会话 ID、踢出后 refresh 换新被拒与 access 探针时延。

### 4.6 Family 重用与风险降级

- Refresh token 重用检测到旧 token 再次出现时撤销整族并告警（DES-003 第 9.2 节、`AC-TOKEN-006`）；并发刷新、网络重试与响应丢失必须区分合法的一次重试与真正重用，宽限与幂等语义由测试固定。
- 风险降级、设备/IP 异常与会话劫持嫌疑（`session.hijack_suspected`、`AC-SESSION-003`）按登记策略要求 step-up、限制或吊销；风险信号不可用时按登记策略 fail-close，不得只在登录时评估。

## 5. S-13 缺口与排期建议（不得视为已闭环）

### 5.1 来源与基线代码事实

S-13 来自仓库受版本管理的安全评审报告 [04-security-review.md](../../artifacts/04-security-review.md)：定性为“SSO 登出与 OAuth 令牌撤销的传播语义待验证 — 疑似（潜在 Medium）”，原文结论是需隔离环境动态证实/证伪、不阻塞评审时的周末上线、建议上线后首个迭代优先验证；若证实 refresh token 长期有效且完全无撤销传播，应升级为 High 并在上线前重新评估。该定性在本次文档变更中保持不变，本文件不关闭 S-13。

基线 `b1d9942` 静态核对到的事实：

- [代码事实] `internal/app/auth/logout.go` 的 `Logout` 在数据库事务内调用会话仓储的 `Revoke(sessionID, now)`，写登出审计，并经 Outbox 发送 SSF CAEP revocation 事件（reason 为 logout 类）；事务外以 best-effort 方式执行 Provider 登出入队与 Back-Channel Logout 通知。
- [代码事实] 基线检索未发现按 SSO 会话/SID 批量撤销 OAuth access/refresh token 的 `RevokeBySession` 类调用链；令牌撤销入口 `internal/app/auth/token_revocation.go` 的 `RevokeToken` 实现 RFC 7009 按令牌哈希（SHA-256）与客户端认证撤销；令牌哈希工具位于 `internal/platform/crypto/token_hash.go`。
- [代码事实] 授权码结构包含 `Sid` 字段（见 `internal/app/auth/authorization_code.go`），OIDC `sid` 与双令牌一致性、Back-Channel Logout 由 `AC-TOKEN-016` 承载目标验收；令牌签发后自省/鉴权路径是否回查 SSO 会话状态，静态阅读未完整追平，列为动态验证项。

因此，“按 SID 级联撤销会话下全部令牌”在基线代码中无对应调用链，属于待补齐缺口；静态无调用链不能证明运行期行为（例如短 TTL + 内省回查可能在事实上收敛风险），也不能把 S-13 写成已修复或已关闭。

### 5.2 隔离环境四步复验（沿用 S-13 验证设计）

1. 在新建隔离库环境以密码登录并走授权码 + PKCE 流程，取得 access token 与 refresh token，记录会话 ID/SID、令牌 `sid` 声明（如适用）与时间基准。
2. 携带会话 Cookie 调用 `POST /api/v1/auth/logout`，记录响应、会话行状态、审计事件与 Outbox/SSF 行。
3. 立即并用递增时间间隔重复：用原 access token 调用受保护 API 与 introspect 端点；用原 refresh token 调用 token endpoint 的 `grant_type=refresh_token`；记录每次 HTTP 状态码、错误码、`active` 值（内省）与持续时长。
4. 对“修改密码、管理员踢出会话、关闭/停用账号、refresh family 重用”路径重复同样的探针矩阵；跨副本场景在至少两个应用副本与共享 PG/Redis 拓扑下重测。

数据库必须使用新建隔离库，执行前以 `SELECT current_database()` 核对库名，禁止指向开发库；PG 多包共享 DSN 时 `-p=1` 串行。MySQL 路径使用独立隔离库，不与 PG 重放同一库。

### 5.3 结果判定矩阵

| 探针观察 | 判定含义 | 处置方向 |
|---|---|---|
| 登出后 access 在注册传播上界内被拒/内省 `active=false`，refresh 立即返回 `invalid_grant` 且不可换新 | 统一登出传播在该环境成立；仍需补自动化回归与跨副本分位证据 | 固化 L4/L5 测试，按 `RISK-012` 登记指标 |
| access 在短 TTL 内仍可用但到期后失效，refresh 立即失效 | 风险可由短 TTL + family 撤销收敛；需记录 TTL、内省缓存上界与残余窗口 | 风险接受须安全/架构批准；补内省/会话活性回查证据 |
| refresh 在登出后仍可成功换新，或新 access 持续可访问受保护 API | 证实 S-13 缺口；公共终端场景下被窃取的长寿命 refresh 可在过期前续期 | 升级严重级，按 5.4 修复方向排入优先迭代，试点上线前重新评估 |
| 单副本通过、跨副本出现超上界延迟 | 缓存/版本号传播或 Redis 失效缺口 | 补 DB 版本号/缓存失效机制与 `RISK-012` 分位告警 |
| Back-Channel/SSF 已投递但下游 RP 会话仍有效 | 下游注销语义/对账缺口（DES-008：接收成功≠注销） | 事件确认与对账闭环，登记外部 RP 证据 |

### 5.4 若证实缺口的修复方向（目标设计，须另行立项与授权）

1. 为令牌/授权码行补充或启用 `session_id/sid` 索引与关联（结构变更走 `contracts/schema/*.yaml` 声明、生成器与零差异门禁，禁止手改迁移）。
2. 登出/踢出/停用事务内按 SID 批量撤销该会话的 refresh token 与 family，并使关联授权码、remember-me、信任设备失效；access token 以短 TTL、撤销名单/吊销版本或内省回查收敛。
3. 明确 OP 登出对 OAuth 令牌的语义并写入 DES-003/DES-004 与 OpenAPI；补 `AC-TOKEN-016`、`AC-SESSION-004` 的自动化证据。
4. 传播时延按 `RISK-012` 从“决定时刻”到“请求被拒时刻”采集跨副本分位，进入 SLO/告警与运维看板（DES-008 已列会话吊销时延、SSF 投递看板项）。
5. 与 Back-Channel Logout、SSF CAEP 投递回执和定期对账联动；MySQL 方言与 Outbox 故障恢复受 `OPEN-API-105`、`OPEN-API-106` 约束，须有真实双方言证据。

### 5.5 排期建议（建议性质，非已批准排期）

[目标规格] 建议把 S-13 动态复验作为高校试点准入的下一迭代优先事项：先以 L4/L5 隔离环境完成 5.2 四步复验并归档证据，再由安全、架构、测试与发布负责人按 5.3 判定矩阵定级；若证实 refresh 长寿命且无传播，应在试点上线前完成 5.4 的最小修复与回归；若风险可由 TTL/内省/family 收敛，则形成带复验条件与到期日的风险接受记录，并补齐自动化测试与传播指标。排期、严重级与风险接受均须责任人签署（见 GL-IAM-REL-005 第 5 节签署位）；本文件不代替该裁决，也不预占开放项编号。

## 6. 时限目标与测量口径

时限相关数字分属三个不同事实层，不得互相替代：

1. **注册表 TTL/保留期（契约事实）**：access token 60 分钟、refresh 最大 30 天、session 30 天/短会话 24 小时、审计记录最短 365 天（商业合规目标 ≥3 年）、登录条目 180 天、Outbox 成功 7 天/dead 最短 30 天等，统一以 [data.md](../requirements/data.md) 第 4.1 节、`contracts/registries/lifecycle.yaml` 与 `short-lived-state.yaml` 为唯一数值源；本文件不复制全量数值，也不调整任何数值。
2. **传播时延测量要求（需求事实）**：`RISK-012`（P1）要求提供吊销传播时延指标并纳入 SLO 监控；`AC-RISK-002` 要求采集分位指标并纳入 SLO/告警，跨副本缓存与数据库权威状态分别记录。[契约事实] 静态核对 `contracts/registries/slo.yaml` 未发现撤权/吊销传播时延的数值条目，因此不存在已登记的传播 SLO 数值。
3. **外部建议 SLA（外部输入）**：外部高校方案提出“撤权 P95 < 5 分钟、高风险 < 30 秒”一类目标。该数值是项目交付建议，不是产品承诺、不是已登记 SLO、也不是实测结果；只有在 `RISK-012` 指标落地、隔离与真实跨副本环境完成分位测量、经产品/SRE/安全与校方批准并完成 `slo.yaml` 等注册表变更后，才可写入发布基线或合同。

测量必须覆盖：决定撤销的 DB 事务时间、缓存/版本号失效时间、首个被拒探针时间、内省 `active` 翻转时间、SSF/Back-Channel 投递与回执时间、下游对账确认时间；所有时钟使用同一 NTP 基准并记录偏移。

## 7. 验证方法与证据要求

| 层级 | 方法 | 关键要求 |
|---|---|---|
| L1 静态 | 调用链审查：`logout.go`、`token_revocation.go`、会话/令牌仓储、Casbin 缓存失效、Outbox/SSF 投递 | 记录文件、函数与检索命令；静态结论不得写成运行通过 |
| L2 契约 | 核对 `state-machines.yaml`、`events.yaml`、`lifecycle.yaml`、`slo.yaml`、`open-items.yaml`、AC 与路由声明 | 注册表是数值与状态唯一源；差异走变更流程 |
| L3 门禁 | `check-layers.sh`、`check-module-boundaries.sh --strict`、`check-doc-*`、生成物零差异 | 本文件为纯文档变更，适用文档门禁；代码门禁在实施变更时执行 |
| L4 集成 | Go HTTP/应用测试：`./internal/app/auth`、`./internal/app/sessions`、`./internal/app/tokens`、`./internal/app/risk`、`./internal/transport/http/api/v1/...`；PG 隔离库 `-p=1`，MySQL 独立库 | 记录 DSN 类别（脱敏）、`current_database()`、命令、退出码、用例名与时间戳；禁止开发库与并行重放 |
| L5 真实环境 | 双应用副本 + 共享 PG/Redis、负载均衡、内省缓存、Outbox worker、时钟偏移与传播分位 | 记录拓扑、版本 SHA、副本数、Redis 配置、分位原始数据与异常 |
| L6 外部联调 | 企业微信/EduNexus/教务沙箱、真实 SCIM 厂商、RP 应用 Back-Channel 接收端、SSF 接收方 | 记录厂商、版本、账号类型、沙箱有效期、回执与对账；外部不可用项保持开放并写可复验步骤 |

每条撤权证据至少包含：精确提交 SHA、隔离环境标识、命令与完整结果位置、探针时间序列（决定时刻/各探针时刻/首次拒绝时刻）、审计与 Outbox 记录标识、失败用例与处置、证据归档路径。证据登记与签署位统一使用 GL-IAM-REL-005。

## 8. 既有证据与能力边界

- `OPEN-API-105`（open/high）：含真实 MySQL 禁用后旧会话 401 等单流程证据，但组合根覆盖、调度、跨租户矩阵、DPoP、region/crypto 与 MySQL 调度器仍未闭环。
- `OPEN-API-106`（open/high）：MySQL Outbox fencing、死锁/断连/未知提交注入与双实例 E2E 未完成；撤权事件经 Outbox 的 at-least-once 副作用边界受此约束，消费侧必须幂等。
- `OPEN-API-112`：GaussDB/openGauss、KingbaseES 属 PostgreSQL 复用部分适配，真实实例兼容未核实，撤权 SQL 与锁行为不得外推。
- `AC-PDX-010`、`AC-SESSION-003` 等为目标验收，尚无完整执行证据；不得把 AC 文本或代码存在当作测试通过。
- 安全评审 S-06 提示的 Casbin 引擎刷新端点授权范围属 Low 级加固项，矩阵中作为授权缓存失效路径引用，其处置以安全评审与后续代码变更为准。
- 国家网络身份认证（NCI）相关撤权与事件不在本文件范围：AUTH-077～080 为规划态需求，未获显式批准前不落地任何代码、契约、注册表或前端入口。

## 9. 关联文件

- 安全导航与证据口径：[GL-IAM-SEC-000](README.md)
- 绑定生命周期规格：[GL-IAM-SEC-005](binding-lifecycle-security-spec.md)
- 合规表述基线：[GL-IAM-SEC-007](compliance-claims-baseline.md)
- 上线验收台账：[GL-IAM-REL-005](../release/negative-test-acceptance-ledger.md)
- 认证设计第 9 节：[authentication.md](../design/auth/authentication.md)
- 身份治理第 7 节：[identity-governance.md](../design/governance/identity-governance.md)
- 验收条件：[acceptance-criteria.md](../acceptance-criteria.md)
- 数据保留：[data.md](../requirements/data.md)
- 功能需求（RISK-012）：[functional.md](../requirements/functional.md)
- 开放项：[open-items.yaml](../../contracts/registries/open-items.yaml)
- 事件目录：[events.yaml](../../contracts/registries/events.yaml)
- 保留期注册表：[lifecycle.yaml](../../contracts/registries/lifecycle.yaml)
- SLO 注册表：[slo.yaml](../../contracts/registries/slo.yaml)
- 登出事务代码：[logout.go](../../internal/app/auth/logout.go)
- RFC 7009 撤销代码：[token_revocation.go](../../internal/app/auth/token_revocation.go)
- 授权码 Sid：[authorization_code.go](../../internal/app/auth/authorization_code.go)
- S-13 来源：[04-security-review.md](../../artifacts/04-security-review.md)

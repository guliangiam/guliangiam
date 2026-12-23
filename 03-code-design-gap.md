# 03 · 代码 vs 设计 功能差距审计（启动就绪评估）

- **审计基线**：`origin/develop` tip = `e3a221f566dfb2087c389402650d61aa7fd47a22`（短 SHA `e3a221f`，提交时间 2026-12-23 21:01:11 +0800，提交信息 `feat: update workspace (#18)`；2026-12-23 当日 `git fetch origin develop` 获取）。
- **证据树**：为保证行号与基线严格一致，在 `/tmp/iam-audit-e3a221f` 建立了指向该 SHA 的 detached worktree，全部 `文件:行号` 均取自该树（仓库内相对路径，可直接在 GitHub `e3a221f` 树定位）。审计结束后该 worktree 保留在沙箱 `/tmp`，未改动仓库代码、未切换分支、未提交。
- **重要环境提示**：交付工作区 `/workspace/guliangiam-vhrayzkj` 当前在本地分支 `trae/agent-eafac57acbc57942`（HEAD `43f4ec2`），与 `origin/develop` **无共同祖先**（`git merge-base` 失败，两树差异约 1131 文件 / 50.5 万行，工作区是另一份旧快照，例如缺少 `docs/design/auth/authentication.md` 等文件）。**本报告所有结论与行号均针对 `origin/develop@e3a221f`，不要用工作区当前检出文件复核行号。**
- **审计性质**：只读静态审计（Grep/Glob/Read + 实际运行 1 个只读门禁 `scripts/check-permission-keys.py`）。未运行 `go build/test`、未做真实 PG/E2E 验证。"已实现"指**存在完整的运行期代码路径与接线证据**，不等同 L1–L6 测试或生产验证；标注的"待验证"均指此边界。
- **设计基线**：`docs/design/auth/authentication.md`、`docs/design/protocol/protocols.md`、`docs/design/iam/core.md`、`docs/design/governance/identity-governance.md`、`docs/design/infrastructure/notification.md`、`docs/design/infrastructure/platform.md`，以及 `docs/adr/` 47 份 ADR、`contracts/registries/open-items.yaml`（136 条，其中 **36 条 open**）、`events.yaml`、`notification-events.yaml`、`permissions.yaml` 等注册表。

## 判定图例

| 标记 | 含义 |
|---|---|
| ✅ 已实现 | 有运行期路径（非仅测试/文档/生成产物），关键语义有代码证据 |
| 🟡 部分实现 | 主链路存在，但缺关键安全语义、接线、前端面或 L6/多方言验证 |
| 📄 仅文档 | 设计/ADR/注册表有承诺，代码无对应运行路径 |
| ❌ 缺失 | 按记录的检索式在 `e3a221f` 树无实现命中 |
| ⚪ 未深入 | 本轮范围/时间未覆盖，不给结论 |

**工作量口径**：单位"人日（PD）"，按 1 名熟悉本仓库的工程师 + AI 辅助估算，含对应门禁与最小回归；不含产品/安全裁决、外部审批与等待时间。**P0 = 两天内可上线**（≤2 PD、局部、可回归、无产品裁决/外部依赖）；P1 = 3–10 PD 或需小设计裁决/数据迁移；P2 = >10 PD、跨域、外部依赖或需正式安全裁决。

---

# 一、总体结论

1. **"点名能力"的主链路绝大多数已在 `e3a221f` 落地，纯缺失项很少**。认证/OIDC/OAuth2、PKCE、会话哈希凭据、refresh family 重用撤销、TOTP/WebAuthn/恢复码、SCIM 入站、RLS（V1 中 **154 条 CREATE POLICY 与 154 处 FORCE ROW LEVEL SECURITY**）、Casbin 租户域、邀请/多级审批/访问评审、27 种通知渠道与完整通知子系统、哈希审计链、DSAR 后端、Outbox+Webhook 死信重放、分布式限流、SSRF 统一防护均有运行期代码，而非纸面设计。
2. **差距的主要形态是"最后一公里"与"安全语义深度"，不是"从零开发"**，集中在五类：
   - **前端面缺失**：DSAR/隐私中心后端有 10 个端点但 `web/src` 无对应控制台页面；通知投递台账的 retry/attempts 仅有 API 路径常量，页面交互未确认。
   - **撤销级联待补证**：自助"撤销其他会话"只看到撤销 session 行 + SSF 事件，**未见同事务撤销 refresh family / remember-me**（对比 SCIM 删除路径有完整 `RevokeUserAccessWithoutLeaver`）。
   - **强制策略不完整**：组织级 MFA 的 Disabled/继承/失败关闭已生效，但 per-type Required 强制与可观测错误码未完成（`OPEN-API-98`）；Step-up/AAL2 未覆盖自助改密、恢复码重置等操作矩阵（`OPEN-API-108`）；TOTP 未见步级重放持久化列。
   - **已登记开放项的验证债**：Casbin 策略投影一致性（`OPEN-API-110`）、PG 非超级用户跨租户矩阵、MySQL 调度/Outbox 恢复（`OPEN-API-105/106`）、SCIM 深分页（`OPEN-API-89`）、Provider 探测私网策略（`OPEN-API-119`）、DPoP 传播（`OPEN-API-121`）。
   - **大型合规/高级协议能力**：DSAR 自动擦除执行编排器、BYOK/HYOK（`OPEN-API-39`）、SM4 字段加密/国密全栈、PAR/JAR/JARM/CIBA/RAR（`OPEN-API-81`，实测检索 0 命中）、审计外部锚定/WORM、区域驻留控制面（`OPEN-API-78`）。
3. **文档台账已落后于代码的典型样本**：`docs/design/infrastructure/notification.md` v1.1.0（2026-12-22，基线 `9b93ddaf`）中的 G-01～G-17 差距台账描述的是**旧通知模型**；`e3a221f`（次日 #18）已合入 V34 完整新子系统（模板版本/渠道策略/投递台账/尝试/租约/退避/死信/重试/幂等键/密钥表 + worker/reconciler 装配）。该台账多处结论（"无模板实体""无死信/重放""无幂等键"）在当前 tip **已不成立**，建议文档治理尽快刷新，避免启动决策误判。
4. **前后端权限 key 一致性实测通过**：运行 `python3 scripts/check-permission-keys.py` → `PASS: 278 处权限声明全部可解析；未登记 key 0 处；基线覆盖 122 处；基线条目 47 条；不可判定 20 处`，另有 26 个 mirror 前缀未登记（脚本明确归类为 G-2 注册表覆盖缺口，由基线控管）。
5. **可直接进入"两天作战包"的低成本项约 7 个**（见第三节），其中 DSAR 控制台、撤销级联核验、SCIM 分页、SSRF allowlist、TOTP 重放、发码用途绑定、DPoP 传播均为局部改动。

---

# 二、能力矩阵

## 1. 认证与会话（OIDC/OAuth2、PKCE、ID Token、会话、刷新、登出、固定防护）

| 能力 | 判定 | 关键证据（`e3a221f` 树） | 缺口 / 备注 |
|---|---|---|---|
| 授权码流程 + PKCE 强制 S256（拒绝 plain） | ✅ | `internal/app/auth/authorize.go:37-41`（注释明确任何 client 校验 CodeChallenge/Method）；`internal/app/auth/authorization_code.go:13-28`（唯一接受 S256，plain 永远无效）、`:117-128` `validatePKCEBinding` 缺 challenge 或非 S256 即拒；ADR-004 | — |
| OAuth2 端点全集（authorize/token/revoke/introspect/device/exchange/back-channel） | ✅ | `internal/transport/http/api/v1/auth/routes.go:23-49`（authorize、tokens/exchange）、`:115-160`（logout、JWT bearer、token exchange、introspection、back-channel logout、DPoP nonce）；`internal/app/auth/device_auth.go`、`client_credentials.go`、`jwt_bearer` 流程、`rfc8693_token_exchange.go` | 高级授权请求特性缺失，见下两行 |
| 客户端认证：secret_basic/post/none、private_key_jwt、mTLS | ✅ | `internal/app/auth/client_auth.go`、`client_assertion.go`（JWKS URI 校验有对应测试 `client_assertion_jwks_uri_test.go`）、`client_auth_mtls.go` | — |
| PAR / JAR（request/request_uri）/ JARM / CIBA / RAR / FAPI | ❌ | 检索 `pushed_authorization_request|request_uri|ciba|authorization_details|require_signed_request`（`internal/`，`-i`）**无匹配**；与 `OPEN-API-81`（open，code_reference `internal/app/auth/authorize.go`）一致 | 高级金融级 profile 未实现，P2 |
| DPoP | 🟡 | `internal/platform/dpop`、`internal/app/auth/dpop.go`、路由 `auth/routes.go:115-160` 含 DPoP 校验/nonce，并有 `dpop_conformance_test.go` | DPoP 证明向 refresh_token / client_credentials 路径传播不完整：`OPEN-API-121`（open） |
| ID Token 签发（iss/aud/exp/nonce/auth_time/amr/sid/kid） | ✅ | `internal/infra/jwt/issuer.go:60-75` `IssueIDToken`/`issueIDTokenInner` 构造 `IDTokenClaims`；签名算法含 SM2/SM3（`internal/platform/jwks/id_token_algorithms.go:14`） | 声明完整性的逐字段测试未在本轮核验 |
| ID Token 校验（入站联邦：JWKS 验签、iss/aud/nonce/exp） | ✅ | `internal/infra/idp/oidc.go:94-132`：`SetExpectedNonce` 绑定授权时 nonce，回调 `GetUserInfo` 拒绝缺失/不匹配 nonce 的 id_token；`:132` 调 `verifyOIDCIDToken(...expectedNonce, JWKS kid 回调)` | 出站作为 OP 的 ID Token 由 Discovery/JWKS 暴露给第三方，我方不"自校验"，属正常分工 |
| OIDC Discovery + JWKS（含 GM JWKS） | ✅ | `internal/transport/http/api/v1/wellknown/routes.go:7-38`（Discovery、应用级 Discovery、JWKS、GM JWKS）；`wellknown/jwks_gm_endpoint_test.go` | — |
| 不透明会话凭据 `gl_sess_` + Cookie `__Host-`/Secure/SameSite=Strict | ✅ | `internal/transport/http/api/v1/auth/cookie.go:13-28`（安全模式 `__Host-session`，名字与 Secure 同开关）；`cookie_test.go:58`、`:139-140` 断言 `__Host-`、Strict、无 Domain；ADR-040 | `session_credentials` 仅存 SHA-256 的表/仓储本轮未逐行复核（ADR-040 与设计 §4.1 明确，`internal/domain/sessions` 与 PG sessions 仓储存在） |
| 会话固定防护（登录成功轮换 SessionID） | ✅ | 密码登录成功分支新建会话并签发新凭据：`internal/app/auth/login_flow.go:497-545`（`IssueCredential` 于新 session）；特权变更轮换 `internal/app/auth/session_rotation.go:105` `RotateCurrentSession`（改密/MFA 变更等调用，调用点见同目录 grep） | 登录前不建立匿名会话行，结构上不沿用旧 ID；建议补一条显式 fixation 回归测试作为 L6 证据 |
| 会话 idle/absolute 过期与并发会话策略 | ✅ | `internal/app/sessionpolicy/`（独立用例包）；`internal/app/auth/session_control.go:22`（`require_mfa` 动作）、`:92-127`（revoke_oldest/reject_new/require_mfa 与创建前 MFA 预检）、`:244` | 多副本下策略计数一致性未做运行验证 |
| Refresh Token 旋转 + family 重用检测 + 并发宽限 | ✅ | `internal/app/tokens/refresh_token.go:14-17`（10s 并发旋转宽限）、`:42-67`（旧行 family 兜底、宽限内失败不撤销 family、过期重用 `revokeTokenFamilyByUoW` 整族撤销 + `auditTokenFamilyReuse`，提交后返回 401） | 宽限窗口的安全权衡已有注释与 `OPEN-API-47` 背景，属已知设计决策 |
| 当前会话登出（撤销+审计+SSF 同事务，上游登出 best-effort） | ✅ | `internal/app/auth/logout.go:18-70`：同事务 `Sessions().Revoke` + `user.logout` 审计 + SSF revocation outbox；`:72-75` 自定义 OAuth Provider 登出仅 outbox 投递，不占事务 | — |
| Back-channel / Front-channel / CAS 登出 | ✅ | `internal/app/auth/backchannel_logout.go`、`frontchannel_logout.go`、`cas_logout.go`；路由 `auth/routes.go:115-160` | — |
| 全局撤销：自助"撤销其他会话" | 🟡 | 路由 `internal/transport/http/api/v1/sessions/routes.go:17-19` `POST /api/v1/sessions/current/revoke-others`；服务 `internal/app/sessions/revoke_other_sessions.go:13-54`：同事务 `RevokeByUserExcept` + SSF 事件 + 审计；前端常量 `web/src/shared/api/paths.ts:276`，页面 `web/src/pages/sessions/SessionsPage.tsx` | **该服务只撤销 session 行，未见同事务撤销 refresh family / remember-me / 信任设备**（文件全文 55 行无 token 调用）；对比 SCIM 删除有 `internal/app/scim/service_user.go:339` 与 `:407` `jml.RevokeUserAccessWithoutLeaver`。需先验证 `RevokeByUserExcept` 仓储是否级联（检索 `RevokeByUserExcept` 实现），若不级联则补同一 UoW 内 family 撤销，估 0.5–1 PD（P0） |
| 管理员强制下线 / 用户禁用联动 | ✅（机制）/ 🟡（矩阵） | `sessions/routes.go:49-51` `POST /sessions/{id}/revoke`；用户状态变更同事务吊销会话/refresh/access token 的自述见 `OPEN-API-102`；SCIM 停用联动见 `service_user.go:339,407` 与测试 `service_user_delete_test.go:16-45` | 各入口（禁用/删除/改密/降级/SCIM/JML）的统一撤销矩阵建议做一次专项 L6 走查 |
| Remember-me 设备指纹 / recovered 降级等级 | 🟡 | 域与轮换/重用事件存在（`contracts/registries/events.yaml:22` 登记 remember_me.issued/rotated/reuse_detected/revoked）；`OPEN-API-90`（open）明确：无设备指纹字段、`sessions.authentication_level` 无 `recovered` 等级，AC-AUTH-010 未落地 | P2 增强 |

## 2. MFA（TOTP / WebAuthn / 恢复码 / 强制策略）

| 能力 | 判定 | 关键证据 | 缺口 / 备注 |
|---|---|---|---|
| TOTP 注册/校验/管理员重绑 | ✅（功能）/ 🟡（重放语义） | 平台包 `internal/platform/mfatotp/`；自助方法路由 `internal/transport/http/api/v1/users/routes.go:580` `/api/v1/auth/mfa-methods`、`:142` `/users/{id}/mfa-methods`；平台管理员重绑 `:464-466` `/platform/users/{id}/mfa/totp/admin-rebind`；登录校验 `internal/app/auth/login_mfa.go:134-135` | **步级重放持久化缺失**：`contracts/schema` 全量检索 `last_totp|totp_last|last_used_step|replay_window` 0 命中；`20_identity.yaml:220` 仅有 `totp_secret`。当前主要依赖 `mfa_challenges` 一次性消费，同一 30s 窗口内用新 challenge 重放同一 TOTP code 是否被拒缺证据。建议加 `last_used_step` 条件更新（Schema 流），1–1.5 PD（P0） |
| WebAuthn / Passkey 注册+断言 ceremony | ✅ | `internal/transport/http/api/v1/webauthn/routes.go:5-56`：credentials 列表/删除、registration begin/finish、authentication begin/finish 六个端点与独立权限点；平台实现 `internal/platform/webauthn/`；自助/管理 begin-finish 均经 MFA 策略（`OPEN-API-108` 自述确认 passkey 分支调 `appmfa.EnsureMethodEnabled`） | challenge 一次性、origin/RP ID、signCount 校验细节本轮未逐行复核（平台包 + conformance 测试存在） |
| 恢复码（仅哈希、用后失效、明文仅一次） | ✅ | 表 `db/postgresql/V1__guliangiam_schema_init.sql:853` `recovery_code_hashes TEXT[]`、`:867` 注释"Argon2id hashes of one-time recovery codes; plaintext never stored"；消费 `internal/app/auth/login_mfa.go:459-468` 逐哈希比对后从切片删除（一次性）；签发 `internal/app/users/mfa_setup.go:32` `RecoveryCodes []string`（仅返回一次）、transport `users/handler.go:339`；事件 `events.yaml:43` `mfa.recovery_code.used/exhausted` | 批量重生/管理员查看状态的产品交互可再核；安全模型正确 |
| 组织级强制 MFA 策略（Disabled/继承/失败关闭） | ✅（Disabled 侧） | `internal/app/mfa/policy.go:215` 继承链解析（PG 根连接 system 作用域窄读祖先，MySQL 同构）；登录流 `login_flow.go:246` `requiredMfaSetupTypes`、`:303/:450/:481` 返回 `mfa_required/required_mfa_setup`；并发会话策略 `session_control.go:119-127` | **per-type Required 强制未完成**：`OPEN-API-98`（open）①`security.mfaPolicy.required` 与 `mfaItems.Required` 优先级待产品/安全裁决；③可观测错误码与登录响应契约未完成；④公共 `/auth/verification-code/send` 无用途/挑战绑定，禁用因子仍可能经该端点产生短信/邮件发送 |
| Step-up / AAL2 / scope 证明消费 | 🟡 | `internal/app/auth/step_up.go` Begin/Finish 校验 session/user/org、challenge TTL、scope 与 TOTP/Passkey 并提升 `AssuranceLevel`；`internal/app/users/mfa_step_up.go` + `replace_mfa_methods.go` 在任何 MFA/令牌写入前校验 `mfa.replace_methods:<targetUserID>` scope 并同 UoW 条件 Consume challenge 防重放 | `OPEN-API-108`（open）：自助改密、WebAuthn 恢复/删除、恢复码重置等操作矩阵，统一 `RequireStepUp`/最近认证时间/AAL2 有效窗口尚未覆盖；缺跨浏览器/跨租户 L6 矩阵 |

## 3. SCIM 与账号开通（入站 SCIM、字段白名单、幂等、错误映射、出站/JML）

| 能力 | 判定 | 关键证据 | 缺口 / 备注 |
|---|---|---|---|
| SCIM v2 端点全集 + Bearer 鉴权（非匿名） | ✅ | `internal/transport/http/api/v1/scim/routes.go:5-135`：Users/Groups/ServiceProviderConfig/ResourceTypes/Schemas，数据接口绑定 `scim.users/groups/discovery` 权限；`scim/chi.go:13-76` 强制 `Authorization: Bearer` + organizationId + `ValidateSCIMBearerToken`，验证后把可信组织注入上下文；`:78-114` 中间件仅挂 `/scim/v2` 子树 | — |
| 创建/更新/PUT/PATCH/停用/删除 + 协议错误映射 | ✅ | `scim/handler.go:93-193`：POST/PUT/DELETE 经 `resolveOrgID(r)` 取可信租户，DELETE 返回 204，错误经 `scimStatusCodeFromError` 映射；`internal/app/scim/service_user.go:120-121` 用户名冲突 → `CodeConflict`（409），`:176/:216` externalId 映射 | — |
| 字段 / filter / sort 白名单（防属性与 SQL 注入） | ✅ | `internal/app/scim/filter.go:99-197` `translateListFilter`：用户/组可过滤字段白名单 + 操作符 + 布尔/时间戳/UUID 值校验 | sort 白名单复用 `internal/platform/sorting.Spec`（`OPEN-API-05` 关闭证据） |
| 幂等 / 并发（重复 POST、externalId、PATCH 原子、ETag） | 🟡 | 冲突映射 409 与 externalId 落库如上；DELETE 带 `revision++`（`service_user_delete_test.go:16-45`） | **深分页/分页边界**：`OPEN-API-89`（open）；完整 ETag/`If-Match` 乐观锁本轮未见专门实现证据。建议补 limit 钳制 + keyset 游标，1–2 PD（P0） |
| DELETE=停用并联动会话/refresh 吊销 | ✅ | `internal/app/scim/service_user.go:339` 与 `:407` 同事务调 `jml.RevokeUserAccessWithoutLeaver`；`service_user_delete_test.go:16-45` 断言 `is_forbidden`、revision++、会话与 refresh token 同事务吊销 | — |
| 出站 SCIM + JML 编排 + 调和工具 | 🟡 | `internal/outbound/scim/handler.go:50-118`：从 outbox headers 解析 connector/org/path，跳过 disabled connector，按 eventType 推导请求并带 Bearer 投递，含失败分类/重试/死信；`internal/app/jml/`（Joiner/Mover/Leaver 多文件 + 检查点/幂等）；`cmd/scim-reconcile/main.go` 离线调和；ADR-030 | 多副本调度、跨租户矩阵、Outbox 故障恢复在 MySQL 方言仍受限：`OPEN-API-105`、`OPEN-API-106`（open）；真实下游 SCIM 服务的 L6 互操作未验证 |

## 4. 多租户与隔离（解析、RLS、越权防护）

| 能力 | 判定 | 关键证据 | 缺口 / 备注 |
|---|---|---|---|
| 可信租户解析（不信任 query/body/header 的 org id） | ✅ | `internal/transport/http/api/v1/auth/context.go:86` `TrustedOrganizationID(r, requested)`；SCIM 独立走 `chi.go` 验证后注入；平台层 `internal/platform/tenantctx/`、`internal/transport/http/middleware/tenant_resolution.go` | 抽样反例（handler 直读 body org）本轮未做全量扫描；建议用 grep 门禁固化 |
| PostgreSQL RLS 强制（policy + FORCE + 事务级 GUC） | ✅ | `db/postgresql/V1__guliangiam_schema_init.sql` 中 **154** 条 `CREATE POLICY`、**154** 处 `FORCE ROW LEVEL SECURITY`（如 `:128` platform_admins、`:171` platform_admin_scopes、`:223` organizations、`:256` organization_auth_config）；策略取租户 `:53` `NULLIF(current_setting('app.current_organization_id', true),'')::uuid`；GUC 常量 `internal/platform/db/rls.go:13` `RLSGUCOrganizationID = "app.current_organization_id"`；超管/跨租户窄读用事务级 `set_config(..., true)`：`infra/postgres/organizations/repository.go:253,283`、`platform_admins/repository.go:71-76`、`dashboard/repository.go:34-39` | 迁移期 GUC 处理见 `platform/db/migrate.go:476,509` |
| 跨租户越权防护（ScopeAuthorizer + 审计事件） | ✅（机制）/ 🟡（验证） | `internal/platform/scopeauthorizer/`；越权拒绝事件 `contracts/registries/events.yaml:24` `authz.cross_tenant_denied`、`authz.users_admin_denied`；门禁 `scripts/check-rls.sh`、`check-rls-policy-content.py` | **真实 PostgreSQL 非超级用户集成矩阵未完成**：`OPEN-API-98`② 明确 PG 仅连接作用域 sqlmock，MySQL 有真实 inherit/override/lock 用例；建议启动前用隔离库跑一次跨租户拒绝矩阵 |
| MySQL 等无 RLS 方言的显式 `organization_id` 过滤 | 🟡 | 仓储按 AGENTS 不变量 4 显式过滤；MySQL 独立仓储 `internal/infra/mysql/` | `OPEN-API-105/106`：组合根覆盖、调度、跨租户矩阵与 Outbox 故障恢复仍开放；GaussDB/KingbaseES 仅 PG 复用部分适配（`OPEN-API-112`） |
| 平台管理员跨租户（platform admin + scope 票据） | 🟡 | `platform_admins`/`platform_admin_scopes` 表均 FORCE RLS（V1:128/171）；`internal/domain/platform_admins/`、`internal/app/platform_admins/`；`internal/domain/cross_tenant_operations/` | 跨租户票据的**审批/运营面缺失**：`OPEN-API-94`（open） |

## 5. 权限模型（Casbin、permission keys、角色/数据范围、ReBAC）

| 能力 | 判定 | 关键证据 | 缺口 / 备注 |
|---|---|---|---|
| Casbin 策略执行（租户域 dom 隔离、PG adapter、缓存/指标） | ✅（执行）/ 🟡（一致性） | `internal/infra/casbin/manager.go:105` 与 `:403` `casbin.NewEnforcer(m, adapter)`；同包 `policy_store.go:13-20` 持久化 Adapter 接口、缓存 `cache_extra_test.go`、指标 `internal/platform/casbinmetrics/`；ADR-003 | **DB 绑定/策略变更后 enforcer 投影同步与失败处理**：`OPEN-API-110`（open）；`OPEN-API-111` 亦开放，建议启动前确认单副本加载与重载失败语义 |
| permission keys 前后端一致性 | ✅（实测门禁通过） | 本轮实跑 `python3 scripts/check-permission-keys.py`：**PASS，278 处前端权限声明全部可解析、未登记 key 0、基线 47 条、不可判定 20 处**；契约 `contracts/registries/permissions.yaml`（350 行）；前端守卫 `web/src/shared/ui/PermissionGuard.tsx:32-36`（hasAction/hasResource） | 26 个 mirror 前缀（agent/coupon/dashboard/ldaps/order/payment/plan/pricing/product/radius-*/record/resource/rules/server/session/site/subscription/sync/ticket/token/transaction/user(s):password/webhook）未登记，脚本归为 G-2 覆盖缺口、由基线控管；20 处不可判定建议逐个人工确认 |
| 角色层级与数据范围（all/tenant/subtree/self） | ✅ | Casbin `g` 角色继承 + `internal/platform/scopeauthorizer/` 数据范围裁决；前端 `PermissionGuard` 与 `CrudListPage.tsx:222`、`ResourceFormPage.tsx:456,524` 按钮/批量/提交权限接入 | subtree 与组织父子移动（`internal/app/organizations/parent_move.go:52` 策略链、`tree_validation.go:24`）联动的边界用例建议专项回归 |
| ReBAC（关系元组 check/expand/batch/listobjects） | 🟡 | `internal/app/rebac/`、`internal/domain/rebac/`；ADR-024；事件/API 路由存在（`internal/transport/http/api/v1/` 下 rebac 模块） | 设计自述的"内存全量元组求值器、通配符未实现、缺索引/规模验证"需以当前代码复核；大规模性能未验证，P1/P2 |
| 角色/权限/管理员前端页面 | ✅ | `web/src/pages/roles/`、`permissions/`、`enforcers/`、`groups/` 等成套页面；后端路由模块 `internal/transport/http/api/v1/roles` 等 | — |

## 6. 邀请 / 入驻 / 审批（含 IGA、JML 见第 3 节）

| 能力 | 判定 | 关键证据 | 缺口 / 备注 |
|---|---|---|---|
| 邀请生命周期（创建/重发/撤销/发送/校验/接受） | ✅ | `internal/transport/http/api/v1/invitations/routes.go:9-60`：列表/创建/详情/`:id/revoke`/`:id/resend`/`:id/send`/公开 `GET /invitations/verify`；接受服务 `internal/app/invitations/accept_invitation.go:55-56` `AcceptInvitation`（命令对象 `service.go:51`，服务端装配，不信任客户端角色）；前端 `web/src/pages/invitations/`（列表/创建/详情 + controller） | 一次性 token 哈希存储/过期原子消费的逐行证据本轮未展开（域 `internal/domain/invitations/` 与状态机 check 约束存在）；建议补一条过期/重放回归 |
| 自助注册 / 入驻协议 | ✅ | `web/src/pages/auth/SignupPage.tsx`、`SignupFormItems.tsx`、`SignupAgreementModal.tsx`（同意记录接 consent）；注册登录流在 `internal/app/auth/`（contact/consent 等） | "租户入驻审批流"若产品要求注册即建租户并人工审批，本轮未发现独立审批队列，建议产品确认是否属范围 |
| 访问申请 + 多级审批 + 自审禁止 + SoD | ✅（后端+前端） | `internal/transport/http/api/v1/iga/routes.go`（access-requests、`/approve`、`/reject`、多级流转、SOD 规则、Campaign、特权会话、生命周期等路由）；`internal/app/iga/`；前端五 Tab 齐全：`web/src/pages/iga/IgaPage.tsx`、`IgaAccessRequestsTab.tsx`、`IgaAccessCampaignsTab.tsx`、`IgaSODRulesTab.tsx`、`IgaPrivilegedSessionsTab.tsx`、`IgaAccessLifecycleTab.tsx`；事件 `events.yaml:39`（iga.ticket.approved/rejected、jit.*、pam.session_started 等） | 多级审批/自审禁止的具体规则引擎细节与到期 Campaign 处置 worker 本轮未逐行验证，建议 L6 走查 |
| JIT 访问 / 特权会话（PAM） | 🟡 | 路由与事件如上（`iga.jit.granted/expired/revoked/revoke_failed`、`iga.pam.operation/session_started`）；`internal/app/tickets/` 承载审批单 | 会话录制/命令级审计等深度 PAM 能力未核实，可能仅票据+审计层 |

## 7. Provider 体系（验证码 / 通知 / IDV / 统一注册 / 密钥）

| 能力 | 判定 | 关键证据 | 缺口 / 备注 |
|---|---|---|---|
| 验证码 Provider 与登录强制 | ✅ | `internal/infra/captcha/`（多厂商）；`internal/app/auth/captcha_enforce.go`、`captcha_generate.go`、`captcha_status.go`；装配 `internal/bootstrap/runtime_captcha.go`（由代理取证） | 公共发码端点缺用途/挑战绑定（`OPEN-API-98`④，见 MFA 行）；测试/固定码绕过限非生产的开关需在启动配置核查 |
| 通知渠道 Provider（27 种真实 sender） | ✅ | `internal/bootstrap/runtime_notification.go:15-209` 注册 email/sms/dingtalk/lark/wecom/slack/discord/rocketchat/teams/bark/pushover/line/matrix/pushbullet/viber/webpush/twitter/reddit/customhttp/googlechat/ntfy/serverchan/pagerduty/opsgenie/gotify/wecom_app/wechat_official；选择器 `internal/app/notifications/provider_select.go:13-203`（enabled/健康/熔断过滤 + priority/weight 加权随机 + failover）；统一发送契约 `internal/infra/notification/provider.go:15-29` `Send(ctx,*Notification)` | 各渠道真实送达率/回执差异需实网验证；"Provider 接受 ≠ 送达" |
| IDV / 实名 / OCR / 人脸证件适配 | ✅（适配层）/ 🟡（实机） | `internal/infra/idv/`：`aliyun_idv.go`、`aliyun_ekyc.go`、`aliyun_ocr.go`、`tencent_idv.go`、`tencent_ocr.go`、`jumio.go`、`onfido.go`、`persona.go`、`veriff.go`、`callback.go`、`verifier.go`（阿里云/腾讯有对应 `_test.go`）；应用层 `internal/app/idv/`；事件 `events.yaml:38`（idv.verification.initiated/completed/callback/refreshed） | 境外厂商（Jumio/Onfido/Persona/Veriff）文件存在但本轮未核实现网凭证与回调验签；证件/人脸材料加密与独立授权见 `OPEN-API-85/86/87`（已关闭，建议抽验） |
| 统一 Provider 中心（ADR-037） | 🟡 | 注册表 `contracts/registries/provider-kinds.yaml`、`provider-fields.yaml`；统一列表聚合 captcha/notification/face-id，专用列表 301 到 `/providers?category=` | **kind 收敛未完成**：统一 `/api/v1/providers` 对 delegated kinds 的创建/改 kind/启用/轮换返回 422（`internal/app/providers/delegated.go`），数据仍走专用 API/表：`OPEN-FE-09`（open，含二选一关闭条件）；另见 `OPEN-FE-10/11` |
| Provider "测试连接" 与 SSRF | 🟡 | 前端 `web/src/shared/ui/TestConnectionButton.tsx`、`provider-probe-presentation.ts`；统一出站 `internal/platform/outboundhttp/` | 私网/内网 Provider（自建 IdP/JWKS/SMTP/Webhook）探测默认被 SSRF 私网策略拦截，缺产品化 allowlist/开关：`OPEN-API-119`（open）；可复用 `internal/platform/ssrf/allowlist_registry.go` 与 `SafeTransportWithAllowlist`，0.5–1 PD（P0） |
| Provider 密钥信封加密 / 掩码 / 轮换 / 回填 | ✅ | 读模型 `SecretSet`+`SecretMasked` 模式（如 `internal/app/webhooks/dto.go:87`）；`cmd/reencrypt-worker/main.go`；回填工具 `cmd/migrate/credential_secrets_backfill.go`、`notification_secrets_backfill.go`、`faceid_secrets_backfill.go`、`pii_sealed_backfill.go`、`sealed_payload_backfill.go`；V34 专表 `notification_provider_secrets`（`db/postgresql/V34__...sql:470`） | **BYOK/HYOK 未接运行链**：`OPEN-API-39`（open）——`encryption_keys` 无写入方/管理面/种子行，P2 |

## 8. 通知（渠道编排、模板、台账、worker、死信、幂等、偏好）

> 本节是"文档台账 vs 当前代码"偏差最大的域：`docs/design/infrastructure/notification.md:104-137` 的 G-01～G-17 写于旧模型；`e3a221f` 已落地 V34 新子系统，下列多数能力在代码中成立。

| 能力 | 判定 | 关键证据 | 缺口 / 备注 |
|---|---|---|---|
| 模板实体 + 版本/审批发布/预览 + 多语言渲染 | ✅ | 表 `notification_templates`（V34:49）、模板版本表；路由 `notifications/routes.go:102-159`：模板 CRUD、`/versions/{versionId}`、`/submit`、`/publish`、`/retire`、`/preview`；渲染 `internal/app/notifications/render.go:441` `templateLocaleChain`；前端 `NotificationTemplatesPage.tsx`、`NotificationTemplateDrawer.tsx` | 模板变量转义/沙箱的安全测试建议抽验（设计 N-R 系列关注点） |
| 渠道策略 + 事件目录（默认渠道/必达/降级/模板键） | ✅ | 表 `notification_channel_policies`（V34:212）；路由 `:169-185`；目录 `contracts/registries/notification-events.yaml`（**16 个事件**，含 default_channels/mandatory/fallback_eligible/template_key/recipients）；运行期目录 `internal/app/notifications/catalog_generated.go`、`quota_generated.go` | 事件覆盖仍少于设计愿景（大量业务事件未登记通知计划），属增量运营工作 |
| 投递台账 + 每次尝试（接收人掩码） | ✅ | 表 `notification_deliveries`（V34:281）、`notification_delivery_attempts`（V34:358）；路由 `GET /api/v1/notifications`（`:7-14`，摘要明确 recipient masked）、`GET /{id}/attempts`（`:57-64`）；兼容旧表 `/notifications/legacy`（`:15-22`） | 前端 API 常量已有（`web/src/shared/api/paths.ts:432` attempts、`:434` retry），但通知页面目录 grep 未见消费 retry/attempts 的组件，**需核验页面是否已接线**，缺则补抽屉+按钮（0.5–1 PD，P0） |
| Worker：租约领取/回收、指数退避、死信、熔断故障转移 | ✅ | `internal/app/notifications/worker.go:29-52`（租约安全系数与 TTL 推导）、`:180-188`（过期租约回收）、`:221-234`（leaseTTL）、`:249/:276/:282` `finishDead`、`:285`+`:370-371` 指数退避；装配 `internal/bootstrap/runtime_notification.go:202-207`（Worker + Reconciler，`SetSystemTxRunner`） | 多副本租约的真实并发仍建议集成测试 |
| 手动重试/重放（原因必填、审计） | ✅（后端） | `POST /api/v1/notifications/{id}/retry`（`routes.go:65-72`，仅 dead/failed 可重放，见 `replay_test.go:52`）；直发/广播/测试发送 `:39-81` | 前端交互待核验（同上） |
| 幂等键（事件级 + 投递级派生） | ✅ | `internal/app/notifications/publisher.go:77-78`（请求可传 IdempotencyKey）、`:190-198`（空则按事件/来源/实例派生）、`:494` 与 `:695`（按 event+recipient+channel 派生投递键）、`:1026` 派生函数 | 唯一约束与冲突返回的端到端测试建议确认 |
| 配额 / 频控 | ✅（运行期存在） | `internal/app/notifications/limiter.go`、`quota_generated.go`、`quota_test.go`；事件级配额注册表（生成器 `scripts/gen_notification_quota.py` 体系） | 与全局限流中间件是两层，运维需理解边界 |
| 用户偏好/订阅/退订 + 站内信收件箱 | ✅ | `GET/PUT /api/v1/me/notification-subscriptions`（`routes.go:195-203`）；`internal/app/usernotifications/`（InboxEventHandler、Broadcast handler、ExpiryReminderWorker，`wire_outbox.go:152-159`、`wire_expiry_reminders.go:107`）；前端 `NotificationInboxPage.tsx`、`NotificationSubscriptionsPanel.tsx`、`NotificationListPage.tsx` | 渠道绑定验证流程（V34 `notification_channel_bindings`）的"绑定恒为已验证"旧 G-14 问题需在新表结构下复核 |
| Provider 回执 / 真实送达状态（delivered/bounce/complaint） | 🟡 | 台账状态机与 attempts 记录 Provider 返回；webhook/IM 回调入口部分渠道存在 | 统一回执归一化、退信/投诉抑制列表（V34 有 suppressions 表，见迁移对象清单）的运行期消费需逐渠道验证 |

## 9. 审计与取证（写入、哈希链、外部留存、查询）

| 能力 | 判定 | 关键证据 | 缺口 / 备注 |
|---|---|---|---|
| 审计写入 + Outbox 嵌入 + 统一 actor | ✅ | `internal/platform/auditoutbox/`、`internal/platform/actorctx/`；登录/登出/管理写操作嵌入审计（如 `logout.go:41-50`、`revoke_other_sessions.go:33-48`）；门禁 `scripts/check-audit-actor.py` | 全量 handler 审计覆盖率仍建议跑门禁报告 |
| 哈希链（prev/entry hash、chain_seq、锚点推进同 CTE） | ✅ | 写入器 `internal/platform/outbox/providers/audit/chain.go:57-61` `NewAuditChainWriter`、`:240` 锚点与推进同一 data-modifying CTE；SQL `internal/infra/postgres/records/chain_sql.go:49-65`（chain_seq/prev_hash/entry_hash/chain_algo 重算口径）、`:84-85` `DefaultChainSQL`；仓储装配 `infra/postgres/records/repository.go:27`；worker 装配 `internal/bootstrap/wire_outbox.go:202` | — |
| 链验证 / 重链 / 导出 CLI | ✅ | `cmd/audit-verify/main.go`（含 `integration_test.go`）、`cmd/audit-rechain/main.go`、`cmd/audit-export/main.go`；运行期完整性核验 `internal/app/risk/service.go:1086-1210`（`auditChainVerifier`：count/consume/matchAnchors/finish）与 `validation.go:144` | 重链属高权限操作，需双人/审批与备份流程（运维侧） |
| Syslog / OTel 外发 | ✅（适配器） | `internal/infra/audit/syslog.go`、`emitter.go`、`otel_emitter.go`；`internal/bootstrap/outbox_syslog.go`（AGENTS 提及） | 真实 SIEM 对接/TLS 双向认证需现场验证 |
| 外部不可篡改锚定（RFC3161 TSA / WORM 对象锁 / 区块链） | ❌ | 检索 `RFC3161|timestamp authority|TSA|WORM|object.?lock|immutable`（`internal/`，`-i`）命中均为 HTTP 缓存不可变/安全头/无关测试，**无锚定适配器**；事件 `audit.chain_anchored`/`audit.chain_broken` 已在 `events.yaml:21` 登记（属事件契约先行） | 设计 `platform.md` 与 ADR-031 的外部锚定/区域驻留深度未落地，P1/P2（合规驱动） |
| 审计查询前端（操作/登录/错误日志） | ✅ | `web/src/pages/audit/OperationLogsPage.tsx`、`LoginLogsPage.tsx`、`ErrorLogsPage.tsx`、`AuditFilterBar.tsx`、`audit-display.ts` | 链完整性状态在 UI 的展示入口建议确认 |

## 10. DSR / 隐私（DSAR、同意、擦除、加密）

| 能力 | 判定 | 关键证据 | 缺口 / 备注 |
|---|---|---|---|
| DSAR 六类请求 + 状态机 + 逾期 + 证据导出 + 擦除复核（后端） | ✅ | 类型约束 `db/postgresql/V1__guliangiam_schema_init.sql:5620`（access/rectify/freeze/erase/portability/withdraw_consent）；服务 `internal/app/privacy/dsar_service.go:68` Create、`:116` Transition、`:174/:194` Get/List、`:221` ListOverdue、`:243` Export（EvidencePackage）、`:330` ReviewErasure（返回 EraseScope）；路由 `internal/transport/http/api/v1/privacy/routes.go:10-87`（dsar CRUD、`/overdue`、`/exports/{id}`、`/erase-review`、`/transition`、consents GET/POST/withdraw）；erase-review 专属权限钉选 `internal/bootstrap/chi.go:206-208`（`privacy:erase`） | 后端流程完整度高，但**自动擦除执行缺失**（下一行） |
| 擦除自动执行编排（跨表匿名化、会话/令牌吊销、对象存储删除、导出包清理、部分失败续跑） | ❌ | 检索 `ExecuteErasure|applyErasure|EraseUserData|AnonymizeUser|RunErasure`（`internal/`）**仅命中测试** `internal/bootstrap/privacy_ac_integration_test.go:75,127`；`internal/bootstrap/privacy_runner.go` 经 Read 确认为 UoW `TransactionRunner` 适配器（事务执行器），**不是擦除 worker**；`internal/bootstrap` 下 grep `erase/anonymize` 仅 `chi.go:206-208` 权限注释与上述测试 | 当前擦除停在"复核出 EraseScope + 人工/外部执行"，无编排器与续跑状态，P2（5–10 PD） |
| 同意管理（后端） | ✅ | `internal/domain/consents/`；路由 `privacy/routes.go:70-87`；事件 `events.yaml:16`（privacy.consent.granted/withdrawn、data_erased/exported、erasure.reviewed）与 `:28` | 注册协议同意已接 `SignupAgreementModal.tsx` |
| 隐私 / DSAR 控制台 | ❌（前端缺失） | `web/src` 全量检索 `privacy|dsar`（`*.tsx`，`-i`）仅命中 `pages/auth/SignupAgreementModal.tsx` 等注册协议与 `applications/tabs/BasicTab.tsx`；`web/src/pages/` 目录列表**无 privacy/dsar 目录**；而后端有 10 个端点 | **P0 首选**：用现有 `CrudListPage/ResourceFormPage` 模式做 DSAR 列表+详情+状态流转+导出下载+同意查看，1.5–2 PD（含 i18n 与前端门禁）；擦除执行按钮在编排器落地前应保持禁用/走人工 |
| 字段级加密 / PII 密封 | ✅（平台） | `internal/platform/crypto/`；`cmd/migrate/pii_sealed_backfill.go`、`sealed_payload_backfill.go`；门禁 `scripts/check-encrypted-columns.py`；通知密钥专表 V34:470 | — |
| 国密 SM2/SM3/SM4 | 🟡 | SM2/SM3 JWT 签名算法与 GM JWKS 端点存在：`internal/platform/jwks/id_token_algorithms.go:14` `SigningAlgorithmSM2SM3`、`wellknown/jwks_gm_endpoint_test.go`；检索 `sm2|sm4|国密` 命中集中在 JWKS/JWT | **SM4 字段级加密与国密全栈（TLS/证书/KMS）未见运行实现**；设计侧 PRIV-009 要求缺失时拒绝启用国密，建议以注册表/设计原文复核后列入合规 P2 |

## 11. Webhook / 事件 / SSF

| 能力 | 判定 | 关键证据 | 缺口 / 备注 |
|---|---|---|---|
| Webhook endpoint CRUD + 签名密钥仅返回一次 + 掩码 | ✅ | `internal/app/webhooks/crud.go:36-39`（secret 仅创建响应返回）、`:102-111`（生成）、`:163`（空串清除=禁用签名）；`dto.go:87` SecretSet/SecretMasked；无 secret 拒投 `delivery_outbox.go:108` | — |
| HMAC 签名头（t/v1，防重放时间戳） | ✅ | `internal/app/webhooks/delivery_outbox.go:186-187`：`GuliangIAM-Signature: t=<unix_sec>,v1=<hmac_sha256(t+'.'+body)>`，签名由统一 Sender 生成 | 接收方 SDK/文档示例需配套（文档工作） |
| 事件扇出 + Outbox 可靠投递 + 重试/死信/重放 | ✅ | `internal/app/webhooks/domain_outbox.go:168-189`（校验 org/event/payload 并查订阅）、`:224-279`（确定性 delivery ID + 批量建 `webhook_events` + enqueue）；`delivery_outbox.go:26-39`（webhook outbox 唯一处理器，单次尝试，重试退避死信由 `platform/outbox.Worker` 驱动）、`:158-179`（实际发送+超时，默认 10s）；worker 死信 `internal/platform/outbox/errors.go:7`（不可恢复错误直送死信表）、`worker_test.go:137,216-261` MarkDead 行为；重放端点 `internal/transport/http/api/v1/webhooks/routes.go:68-70` `POST /api/v1/webhook-events/{eventId}/replay`；前端 `web/src/pages/webhook-events/WebhookEventsPage.tsx`、`pages/webhooks/` | 死信管理的批量重放/告警可增强；多副本 worker 锁已有 `LockedBy/AvailableAt`（`platform/outbox/outbox.go:16-40`） |
| 事件目录（机器可读 + 门禁双向比对） | ✅ | `contracts/registries/events.yaml:14-45+`：version 2、**63 个域**，覆盖 privacy/dsar/actions/ai/application/audit/auth/authz/b2b/iga/invitation/mfa/order 等；`scripts/check-registry-sync.py` 承载代码引用双向校验 | 事件实际发布点覆盖度需跑注册表同步门禁确认（本轮未运行该脚本） |
| 投递 SSRF 防护 + 响应体限制 | ✅ | `internal/infra/webhook/http_sender.go:36-57`：`ssrf.SafeHTTPClient(timeout)` + 发送前 `ssrf.ValidateURL(targetURL)`，响应体限读 4096 字节 | 重定向/DNS rebinding 防护由统一 ssrf 包保证（见第 12 节） |
| SSF / CAEP（跨租户会话吊销事件流） | 🟡 | 域 `internal/domain/ssf/`、出站 `internal/outbound/ssf/`、签名 `internal/platform/ssf/`（含算法测试）；登出/撤销同事务构造并 enqueue SSF 事件：`logout.go:54-65`、`revoke_other_sessions.go:29` | SSF Stream 管理面（创建/验证/轮转/状态）、接收方传输与互操作完整度未核实，P1 |

## 12. 限流、账号锁定、SSRF 与出站安全

| 能力 | 判定 | 关键证据 | 缺口 / 备注 |
|---|---|---|---|
| 分布式限流（进程内/Redis 桶，失败保守回退，分场景默认策略） | ✅ | `internal/platform/middleware/ratelimit.go:38-81`（通用 API/认证/注册/密码重置/token endpoint/OTLP 默认参数）、`:341-389`（进程内 vs Redis 选择与 Redis 故障保守回退）、`:415-470`（Redis Lua 令牌桶 + RateLimit headers）；ADR-019；域 `internal/domain/ratelimit/`（`limiter.go`、`headers.go`、`local/`） | 多副本 Redis 不可用时的容量退化需在部署预案说明 |
| 账号锁定（原子失败计数/锁定级别，先锁后验密） | ✅ | `internal/infra/postgres/lockoutattempts/sql.go:26-96`：单条 `INSERT ... ON CONFLICT` 原子更新 attempts/locked_until/lockout_level；应用 `internal/app/auth/account_lockout.go`；表 `db/postgresql/V5__lockout_attempts.sql` | 锁定与验证码阈值联动的运营参数需在启动配置核查 |
| IP 允许/拒绝规则 + 可信代理 XFF | 🟡 | 装配与测试存在：`internal/bootstrap/chi_ip_rules_test.go`、service IP limit wiring；`internal/transport/http/middleware/` 有 IP 规则相关中间件 | 可信代理跳数/XFF 解析配置本轮未逐行核验，错误配置可导致限流/审计 IP 伪造，建议启动前安全复核（0.5 PD） |
| 统一 SSRF 防护（scheme、私网/环回/链路本地/组播拒绝、DNS rebinding 固定 IP、重定向控制、超时） | ✅ | `internal/platform/ssrf/ssrf.go:41-60` `SafeTransport`/`SafeTransportWithAllowlist` 在 dial 阶段校验；`:69-103` 仅允许 tcp/tcp4/tcp6，解析后拒绝不可达 IP 并直接以 numeric IP dial；`:214-223` `SafeHTTPClient` 带超时与 `CheckRedirect`；`allowlist_registry.go` | — |
| SSRF 组件在各出站调用点的复用覆盖 | 🟡 | 已确认复用：Webhook `infra/webhook/http_sender.go:36-57`、AI 上游 `internal/infra/aiupstream/ssrf_client.go` | **待穷尽核查**：JWKS URI（`infra/jwksuri/`）、外部 IdP（`infra/federation/idp/`）、CAS pgtUrl、出站 SCIM（`outbound/scim/`）、通知 IM/Webhook、Provider 测试连接、LDAP/RADIUS。检索方式：`Grep -rn "http.Client{" internal --include=*.go` 后逐个确认是否经 `ssrf.SafeHTTPClient` 或 `outboundhttp`；内网 Provider 场景受 `OPEN-API-119` 制约 |
| CORS（精确源回显 + 凭据，非白名单不回显） | ✅ | `internal/transport/http/middleware/cors_test.go:46-72`（ExactOriginIsEchoedWithCredentials / UnlistedOriginIsNotEchoed）；配置 `CORSConfig.AllowedOrigins/AllowCredentials` | 生产 `CORS_ALLOWED_ORIGINS` 不得配 `*` + 凭据，需部署核查 |
| 安全响应头 | ✅（存在） | `internal/transport/http/middleware/security_headers.go` | CSP 策略与前端内联脚本兼容性建议上线前用浏览器实测 |
| CSRF 防护 | ⚪ | 本轮未深入（Bearer/`__Host-` SameSite=Strict Cookie 模式下风险面不同；需确认 Cookie 认证写接口的 CSRF token/Origin 校验覆盖） | 建议作为两天内的一次专项核验（0.5 PD，仅审计+补测试） |

---

# 三、Gap 清单：优先级与粗估工作量

## P0 — 两天内可上线（局部、低耦合、可回归；建议按序）

| # | Gap | 关联 | 证据 | 建议动作 | 工作量 |
|---|---|---|---|---|---|
| P0-1 | **DSAR/隐私控制台缺失**：后端 10 端点齐备，无前端页面 | 本报告 §10 | `privacy/routes.go:10-87`；`web/src/pages/` 无 privacy 目录；检索仅命中注册协议 | 新建 `pages/privacy/DsarListPage+DetailDrawer`：列表/筛选/详情/状态流转（transition）/证据包下载（`/privacy/exports/{id}`）/同意只读列表；复用 `CrudListPage`、i18n 三语、权限点 `privacy:read`/`privacy:erase`；**擦除执行按钮在 P2 编排器前保持禁用并提示人工流程**；跑前端 typecheck/lint/test/build + `check-frontend-coverage.py` | 1.5–2 PD |
| P0-2 | **"撤销其他会话"未显式撤销 refresh family/remember-me（待证+补级联）** | 潜在新 Gap；对照 `OPEN-API-102` | `internal/app/sessions/revoke_other_sessions.go:13-54` 仅 `RevokeByUserExcept`+SSF；对比 `scim/service_user.go:339,407` 调 `RevokeUserAccessWithoutLeaver` | 先读 `Sessions().RevokeByUserExcept` PG/MySQL 实现确认是否级联；若不级联，在同一 UoW 内追加 refresh family 批量撤销 + remember-me/信任设备撤销（复用 `internal/app/tokens` family 撤销），补"撤销后旧 refresh 换新被拒"集成测试 | 0.5–1 PD |
| P0-3 | **SCIM 深分页/分页边界与乐观并发** | `OPEN-API-89` | 过滤白名单 `scim/filter.go:99-197`；冲突映射 `service_user.go:120` | list 强制 limit 上限（如 ≤100）+ offset 上限或 keyset 游标；补分页/越界/并发 PATCH 回归；同步 SCIM 契约文档 | 1–2 PD |
| P0-4 | **Provider/IdP 探测与内网出站的 SSRF allowlist 产品化** | `OPEN-API-119` | `platform/ssrf/ssrf.go:41-60,214-223`、`allowlist_registry.go`；探测入口 `TestConnectionButton.tsx` | 增加按组织/全局可配置的私网主机/网段 allowlist（默认仍拒绝），所有探测/JWKS/IdP/SCIM 出站统一走 `SafeTransportWithAllowlist`；补 DNS rebinding 与 allowlist 绕过测试 | 0.5–1 PD |
| P0-5 | **TOTP 步级防重放持久化** | 补强 MFA（`OPEN-API-98` 邻接） | `contracts/schema/20_identity.yaml:220` 仅 `totp_secret`；检索无 last-step 列；消费在 `login_mfa.go:134` | 走 Schema 流：声明层加 `last_used_step`（或 last_counter）→ 生成迁移/回滚与四方言 → 校验时条件更新（同 step 拒绝）→ `check-migrations/schema-parity/generated-zero-diff`；补同窗口重放拒绝测试 | 1–1.5 PD |
| P0-6 | **公共发码端点用途/挑战绑定（最小版）** | `OPEN-API-98`④ | `OPEN-API-98` 自述：`/auth/verification-code/send` 同时服务注册/登录/找回/绑定/MFA，无可信用途绑定 | 先出极简方案（服务端签发短期 setup-purpose 令牌或绑定 mfa_challenge/contact 流程），再实现发码前校验 + 契约/错误码 + 测试；**若安全评审认为需完整契约设计，则降级 P1，不抢上线** | 1.5–2 PD（含评审） |
| P0-7 | **DPoP 证明传播到 refresh_token / client_credentials** | `OPEN-API-121` | `internal/app/auth/dpop.go`、`platform/dpop/` 已存在；缺口见注册表 | 按 `OPEN-API-121` close_condition 在 token endpoint 各 grant 统一校验 DPoP nonce/htm/htu/jti；补 conformance 用例；注意不破坏无 DPoP 客户端 | 1–1.5 PD |
| P0-8 | **通知死信/尝试的前端接线核验与补齐** | 通知子系统收尾 | API 齐备：`notifications/routes.go:57-72`；前端仅见路径常量 `paths.ts:432,434`，通知页面未 grep 到 retry/attempts 消费 | 先核验 `NotificationListPage`/详情是否已用；缺则加"投递尝试时间线抽屉 + 死信重试（原因必填）"，接 `notifications:write` 与审计反馈 | 0.5–1 PD |

> 两天内并行建议：一人做 P0-2/P0-4/P0-8（小补丁组，合计约 1.5–3 PD 可并行穿插），一人做 P0-1（前端整包），P0-3/P0-5 因涉及 Schema/契约生成流需预留门禁时间；P0-6/P0-7 以安全评审通过为前提。

## P1 — 本周至两周（3–10 PD，或需小裁决/数据迁移）

| # | Gap | 关联 | 要点 | 粗估 |
|---|---|---|---|---|
| P1-1 | MFA per-type Required 强制 + 可观测错误码/登录响应契约 | `OPEN-API-98`①③ | 先做产品/安全裁决（全局 required vs `mfaItems.Required` 优先级），再改 `login_flow.go`/`mfa/policy.go` 与契约 | 2–4 PD（不含裁决等待） |
| P1-2 | Step-up/AAL2 操作矩阵（改密、WebAuthn 恢复/删除、恢复码重置） | `OPEN-API-108` | 统一 `RequireStepUp`+最近认证时间窗口+scope 证明；补跨浏览器/跨租户矩阵 | 3–5 PD |
| P1-3 | 邮箱唯一性归一 + 邮箱验证闭环/联系信息歧义 | `OPEN-API-109`、`OPEN-API-115`、`OPEN-API-116` | 含存量数据审计/合并迁移与登录歧义处理（`internal/app/auth/contact*.go` 已有部分） | 3–5 PD |
| P1-4 | 跨租户运营票据的审批/管理面 | `OPEN-API-94` | 复用 IGA 审批+`cross_tenant_operations` 域+platform_admin scope | 3 PD |
| P1-5 | Casbin 策略投影一致性/重载失败语义 | `OPEN-API-110`、`OPEN-API-111` | 绑定变更→投影刷新→失败重试/状态可观测；补故障注入测试 | 2–4 PD |
| P1-6 | 审计外部锚定（TSA 或对象锁 WORM）+ SIEM 落地核验 | ADR-031；`events.yaml:21` 已有事件 | 新增锚定适配器与周期 worker，复用 chain writer；先核验 syslog/OTel 实接 | 3–5 PD |
| P1-7 | 通知真实送达回执/投诉退信抑制 + 渠道配额运营 | 通知 §8 | 统一回执归一化到 delivery_attempts，消费 suppressions，配额看板 | 3–5 PD |
| P1-8 | SSF/CAEP Stream 管理面与互操作 | §11 | Stream CRUD/验证/轮转、传输重试、与登出/撤销事件联调 | 3–5 PD |
| P1-9 | ReBAC 通配符/索引/规模验证 | ADR-024 | 替换内存全量求值热点，补 listobjects 分页与基准 | 5 PD+ |
| P1-10 | Provider 统一中心 kind 收敛（或产品裁决拆分流程） | `OPEN-FE-09`、`OPEN-FE-10`、`OPEN-FE-11` | 按注册表二选一关闭条件执行，含原生行+目录行同事务 | 3–5 PD |
| P1-11 | 邀请/注册→接受→建号端到端 L6 证据；CSRF/Origin 专项核验 | 本报告 §6/§12 | 真实 PG 隔离库 + E2E；Cookie 写接口 CSRF 覆盖审计 | 1–2 PD |
| P1-12 | SCIM 出站/JML 多副本调度与 Outbox 故障恢复（MySQL 优先） | `OPEN-API-105`、`OPEN-API-106` | 调度锁、跨租户矩阵、Outbox 恢复演练 | 5 PD+ |

## P2 — 大型/合规/外部依赖（>10 PD 或需正式裁决）

| # | Gap | 关联 | 说明 |
|---|---|---|---|
| P2-1 | **DSAR 自动擦除编排器**：跨表匿名化、会话/令牌/remember-me/信任设备吊销、对象存储删除、导出包过期清理、部分失败断点续跑 | 本报告 §10（当前 ❌） | 5–10 PD，需隐私/法务确认擦除范围与保留例外（审计链法定留存） |
| P2-2 | BYOK/HYOK 与 KMS 生产适配器 | `OPEN-API-39`、ADR-009/015 | `encryption_keys` 无写入方/管理面；含密钥轮换/区域/租户范围 |
| P2-3 | 国密全栈（SM4 字段加密、SM2 证书/TLS、KMS） | PRIV-009（设计引用）；当前仅 SM2/SM3 JWT | 合规驱动，需实机密码机/合规验证 |
| P2-4 | PAR/JAR/JARM/CIBA/RAR/FAPI 高级协议 profile | `OPEN-API-81`（实测 0 命中） | 金融级合规，含完整 conformance 套件 |
| P2-5 | 区域驻留控制面（租户区域迁移/驻留裁决） | `OPEN-API-78`、ADR-031 | 数据驻留、跨区复制与删除证明 |
| P2-6 | MySQL 方言能力等价与 GaussDB/KingbaseES 实机适配 | `OPEN-API-105/106/112`、ADR-023 | 真实实例兼容认证，非纯代码工作 |
| P2-7 | 自适应风险/外部威胁情报落地 | `OPEN-API-77`、ADR-027 | 当前有 `internal/app/auth/anomaly_detection.go` 基础，缺外部情报与闭环 |
| P2-8 | 邮件/域名唯一性等历史数据治理的破坏性合并 | `OPEN-API-109` 数据面 | 需备份、灰度与正式变更批准（不变量 10） |

---

# 四、"两天作战包"建议上线顺序与最小验证

1. **第 0 步（0.5 PD，安全核验）**：在隔离 PG 库跑通基线：`go build ./... && go vet ./...`、`python3 scripts/check-permission-keys.py`、`bash scripts/check-layers.sh`、`bash scripts/check-module-boundaries.sh --strict`、`bash scripts/check-migrations.sh`；用 `POSTGRES_TEST_DSN` 跑 auth/sessions/scim/notifications/privacy 相关包。所有结论以 `e3a221f` 树为准。
2. **P0-2 撤销级联**（先证后改，0.5–1 PD）→ 补"revoke-others 后 refresh 家族换新被拒"测试。
3. **P0-4 SSRF allowlist**（0.5–1 PD）→ 复用现有 `ssrf` 包，不新造 HTTP 客户端。
4. **P0-8 通知重试 UI 核验/补齐**（0.5–1 PD）。
5. **P0-1 DSAR 控制台**（1.5–2 PD，可与 2–4 并行）→ 严格复用既有页面骨架与权限/国际化门禁；擦除按钮保持人工流程提示。
6. **P0-3 SCIM 分页** 与 **P0-5 TOTP 重放**（各 1–2 PD，涉 Schema/契约生成器，必须跑零差异门禁与四方言检查）。
7. **P0-7 DPoP 传播 / P0-6 发码绑定**：仅在安全评审当日通过时纳入，否则移入 P1，不得为赶上线放宽安全语义。
8. 每批结束按 `AGENTS.md §8` 交接模板核对：目标回归、适用门禁、Schema/OpenAPI/注册表/生成物零差异、`CHANGELOG.md`、未验证边界；**本审计为只读，未修改任何代码、未提交**，后续修复需另开任务与分支。

---

# 五、缺失项/未决项的检索记录（可复验，均在 `/tmp/iam-audit-e3a221f` 或同 SHA 仓库执行）

| 结论 | 检索式（工具/Grep，路径默认仓库根） | 结果 |
|---|---|---|
| PAR/JAR/CIBA/RAR 缺失 | Grep `-i "pushed_authorization_request|request_uri|ciba|authorization_details|require_signed_request"` 于 `internal/`（files_with_matches） | No matches found |
| DSAR 自动擦除执行器缺失 | Grep `ExecuteErasure|applyErasure|EraseUserData|AnonymizeUser|RunErasure` 于 `internal/` | 仅 `internal/bootstrap/privacy_ac_integration_test.go:75,127` 测试命中；`privacy_runner.go` Read 确认为事务 Runner |
| 隐私控制台缺失 | Grep `-i "privacy|dsar"` 于 `web/src`（glob `*.tsx`）+ `LS web/src/pages` | 仅注册协议/应用页命中；无 privacy/dsar 页面目录 |
| TOTP 步级重放列缺失 | Grep `last_totp|totp_last|last_used_step|replay_window` 于 `contracts/schema` | No matches；`20_identity.yaml:220` 仅 `totp_secret` |
| 外部审计锚定/WORM 缺失 | Grep `-i "RFC3161|timestamp authority|TSA|WORM|object.?lock|immutable"` 于 `internal/` | 仅 HTTP 缓存/安全头/无关测试命中 |
| 国密 SM4 字段加密未见 | Grep `-i "sm2|sm4|guomi|国密"` 于 `internal/` | 命中仅 JWT SM2/SM3 算法与 GM JWKS 端点（`jwks/id_token_algorithms.go:14` 等），无 SM4 存储加密 |
| 权限 key 一致性 | `python3 scripts/check-permission-keys.py`（实跑） | PASS：278 声明可解析、0 未登记、基线 47、不可判定 20、mirror 未登记前缀 26 |
| RLS 规模 | `grep -c 'CREATE POLICY'` / `grep -c 'FORCE ROW LEVEL SECURITY' db/postgresql/V1__guliangiam_schema_init.sql` | 均为 154 |
| 事件目录规模 | PyYAML 解析 `contracts/registries/events.yaml` 的 `domains` | 63 个事件域；`notification-events.yaml` 16 个通知事件 |
| 开放项规模 | PyYAML 解析 `contracts/registries/open-items.yaml` | 136 条，status=open 36 条（含 OPEN-FE-09/10/11，OPEN-API-77/78/81/89/90/94/98/102/105/106/108/109/110/111/112/114/115/116/118-122/124/125 等） |
| SSRF 调用覆盖待穷尽 | 建议：`Grep -rn "http.Client{" internal --include=*.go` 逐个核对是否经 `platform/ssrf` 或 `platform/outboundhttp` | 本轮仅确认 webhook、aiupstream 两个点，其余列为待核，不作"已防护/有漏洞"的绝对结论 |

## 审计限制

1. 未编译/未测试/未连真实 PostgreSQL 与外部 Provider；所有"已实现"是**静态运行路径存在性**结论，功能正确性与性能需按第四节验证。
2. 行号基于 `e3a221f` detached 树；后续 `origin/develop` 新提交会使行号漂移，请以符号名（函数/路由 OperationID）为主索引。
3. 子代理并行取证覆盖了大部分文件线索，关键结论（PKCE、会话/Cookie、refresh family、SCIM 鉴权与删除、RLS、Casbin、通知 V34、审计链、DSAR、Webhook、限流、SSRF、恢复码、WebAuthn、邀请/IGA 路由、权限门禁）均由主审计员用 Read/Grep/Shell 二次核验；少数子代理提供的装配行（如 `runtime_captcha.go`、部分 `runtime_notification.go` 渠道注册区间）未逐行复读，引用时已注明。
4. `web/src` 前端交互深度（按钮是否真正接线、表单校验、E2E）只做了文件/常量级抽样，不能替代前端 D1–D7 与全量交互审计（`docs/engineering/review-playbook.md`）。
5. 本报告不构成安全合规认证；国密、区域驻留、审计 WORM、隐私擦除范围等需法务/安全正式裁决。

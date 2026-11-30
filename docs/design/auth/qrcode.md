# QR Code 登录时序

> 设计锚点：[DESIGN:auth/qrcode]

> 目标态规范「QR Code 登录时序」；写作约束见 [docs/README.md](../../README.md)。

---

## 四步时序

PC 端创建二维码并轮询，扫码端（移动设备）扫码确认，PC 端以确认结果换取令牌与会话。路由声明见 `internal/transport/http/api/v1/auth/routes.go`。

| 步骤 | 端点 | 请求体 | 响应体 | 匿名可达 |
|------|------|--------|--------|---------|
| 1 创建 | `POST /api/v1/auth/qrcode` | `{organizationId, applicationId}` | `{codeId, code, expiresIn, interval}`（201） | 是 |
| 2 扫码 | `POST /api/v1/auth/qrcode/scan` | `{code, username?, displayName?}` | `{status:"ok", isNewUser}` | 是 |
| 3 确认 | `POST /api/v1/auth/qrcode/confirm` | `{code, approved}` | `{status:"ok"}` | 否（确认者须有会话） |
| 轮询 | `GET /api/v1/auth/qrcode/{codeId}/status` | — | `{status, codeId, expiresIn?}` | 是 |
| 4 换取 | `POST /api/v1/auth/qrcode/exchange` | `{codeId, responseType?, redirectUri?, state?, nonce?, scope?}` | 登录结果 + **会话 cookie** | 是 |

## 句柄分工

- `code` 是二维码载荷（随机串，扫码端唯一持有的句柄），`scan`/`confirm` 按它寻址
- `codeId` 是发起端的交换句柄，只出现在 `create` 响应与 `poll`/`exchange` 中
- 二维码里不放 `codeId`（否则任何看到二维码的人都能抢先 `exchange`）
- 服务端**不返回 `qrUrl`**：`code` 必须由客户端编码成二维码图形

## 扫码者身份

- 调用方已有会话 → 身份只取自会话，请求体身份字段一概不读；与二维码会话所属组织不一致的账号被拒绝；绑定前必须在同一事务内复核账号锁定、用户状态、组织/应用开关、应用标签与付费权益
- 调用方匿名 → 只允许**自动注册一个尚不存在的账号**（`username` 必填），按组织 `DisableSignup`/`DisableSignin`、应用禁用与应用标签限制门控；命中既有账号一律 403
- 匿名注册成功时同时为扫码端签发会话（响应 `Set-Cookie`）
- `confirm` 只接受扫码绑定的那个人
- 扫码与 exchange 的 IP、User-Agent 只由服务端从可信 socket peer/代理链与请求头解析，请求体不得提供或覆盖；扫码请求体包含 `ipAddress`/`userAgent` 时按未知字段拒绝

## 访客账号与设备记忆

- 匿名扫码注册出来的是**访客账号**（`user_type = guest`，无密码凭据，`register_type = QR Code Scan`）
- 同一设备下次扫码时 `scan` 走已认证路径、身份取自会话，直接复用同一访客账号
- 访客账号可通过 `PATCH /api/v1/auth/account` 自助编辑资料并绑定联系方式升级为可找回的正常账号

## 公共租户解析与事务边界

创建、扫码、轮询与换取均为匿名公开入口，不能把公开请求中间件注入的 `built-in` 作用域当作二维码或应用的真实租户。服务端先按高熵 `code`/`code_id` 或应用 ID 做仅返回 `organization_id` 的受限公共解析，再以该组织建立 strict 租户作用域，并在正式 UnitOfWork 事务内重读完整对象、校验组织一致性；请求体 `organizationId` 只作一致性校验，不能决定租户作用域。PostgreSQL 公共解析使用独立事务内的 transaction-local `super_admin` 并回滚，不得提升连接池中复用的连接。`confirm` 使用已认证扫码端的可信租户上下文。

待扫码会话的 `qr_code_sessions.user_id` 可为 NULL，仓储必须保留该语义；匿名创建写入 NULL，读取不得将 NULL 扫描进非空字符串。匿名扫码的 pre-login 策略拒绝审计在外层事务回滚后独立写入，actor 使用 NULL，访客身份保留在审计 metadata 中，避免未提交用户外键与审计链锁阻塞。

exchange 的一次性消费与发起端会话签发必须处于同一事务：先按 `code_id + revision` 将 `confirmed` 原子抢占为 `exchanged`，再依次执行准入、付费权益、风险、pre-login actions 与会话签发；仅在全链路成功后删除二维码记录。风险拒绝、策略拒绝、会话创建或旧会话撤销失败都必须整体回滚，二维码保持 `confirmed` 可供重试，且不得留下新会话或撤销记录。并发 exchange 依赖条件更新的乐观锁只允许一个提交者，其余请求不得额外签发会话。

验收锚点：`internal/app/auth/qrcode_runtime_pg_test.go::TestAnonymousQRCodeLifecyclePostgres`、`::TestAnonymousQRCodePolicyDenialAuditPostgres`、`::TestAnonymousQRCodeExchangeRiskDenialPreservesConfirmedCodePostgres`、`::TestAnonymousQRCodeConcurrentExchangeSingleWinnerPostgres`；清理失败传播见 `internal/app/auth/qrcode_test.go::TestConfirmQRCodeRejectionPropagatesCleanupFailure`。

## 契约约束

| 约束 | 值 |
|------|-----|
| 轮询节奏 | 由服务端给定（`interval` + `expiresIn`），客户端不得自造更密节奏 |
| 状态闭集 | `pending → scanned → confirmed`；过期或被拒绝为 `expired`；`exchanged` 不是轮询可见状态——一次性凭据 |
| 拒绝即销毁 | 第 3 步 `approved=false` 删除会话，PC 侧轮询随即得到 `expired`；删除失败必须返回错误并回滚，不得静默留下可继续确认的扫码会话 |
| 统一风险门 | 扫码端会话签发与 exchange 发起端会话签发是两条独立边界，均须在各自签发事务内、pre-login actions 与会话创建之前调用 `evaluateLoginRisk`，通道为 `qrcode`；扫码端已评估不得替代 exchange 评估。匿名扫码的风险门必须先于访客账号创建，且拒绝证据使用空 `user_id`，不得引用调用方事务内尚未提交的用户；已认证扫码使用会话用户。扫码绑定与 exchange 还必须在各自事务内复核应用组织、common login admission 与 paid-user 权益；匿名扫码无用户标签，因此标签受限应用不得自动注册。无 step-up 路径时，`deny`/`challenge` 映射为 401，评估器故障返回 503，均不得更新二维码绑定状态、签发会话或创建匿名账号。exchange 中新会话创建后旧会话撤销失败时，新会话与撤销记录必须一并回滚。验收锚点：`internal/app/auth/channel_risk_gate_test.go::TestQRCodeSessionIssuanceRequiresRiskAllow`、`internal/app/risk/risk_runtime_pg_test.go::TestAnonymousRiskRejectionEvidencePostgres`、`internal/app/auth/channel_admission_gate_test.go::TestQRCodeScanRechecksAdmissionBeforeBinding`、`::TestSessionChannelsRecheckAdmissionAndEntitlementAtIssuance`、`::TestSessionChannelsRollBackIssuedSessionWhenPreviousSessionRevokeFails` |
| 令牌形态 | **会话 Cookie + 登录结果（LoginResponse）**：exchange 在事务内为发起端创建会话并经 `handleLoggedIn` 收口，按应用 responseType/grant 配置可携带 `code`/`redirectTo`/`idToken`/`refreshToken`/`accessToken` 等协议字段；不自行签发一次性 access token（OPEN-API-16/17，`internal/app/auth/qrcode.go` 的 `ExchangeQRCode`） |
| 限流 | 扫码端点在认证面限流组内（`RATE_LIMIT_AUTH_RATE`/`BURST`） |

## 完整时序图

```
PC 端（匿名）                 GuliangIAM                     扫码端（可匿名）
 │──1 POST /qrcode─────────>│                                   │
 │<─{codeId, code,          │                                   │
 │   expiresIn, interval}───│                                   │
 │──把 code 渲染为二维码      │                                   │
 │──轮询 GET …/status───────>│                                   │
 │<─pending─────────────────│<──2 POST /qrcode/scan {code, …}───│
 │                          │───（匿名则自动注册 + 签发会话）────>│
 │<─scanned─────────────────│<──3 POST /qrcode/confirm {code}───│
 │<─confirmed───────────────│                                   │
 │──4 POST /qrcode/exchange─>│                                   │
 │<─Set-Cookie + 登录结果────│                                   │
 │  （协议上下文下可携带      │                                   │
 │   code/redirectTo/idToken/│                                   │
 │   refreshToken 等字段）    │                                   │
```

## 协议域声明

完整 OAuth2/OIDC 协议扩展见《design/protocol/oauth2.md》。

# 联邦 / workload 主体令牌交换边界修复（FULLCHAIN-BE-047）

## 变更范围

- 代码：`internal/app/auth/rfc8693_token_exchange.go`（新增 `isFederatedSubject` 守卫，写库前返回 400 `unsupported_grant_type`）、`internal/app/auth/rfc8693_shortlived_test.go`（改为断言拒绝且零落库）。
- 文档：`docs/design/protocol/oauth2.md` §14.24.3（主体边界）、`docs/adr/ADR-038-access-token-subject-model.md`（现行封堵事实补记联邦路径）、`CHANGELOG.md`。
- 未改：Schema、路由、权限点、注册表、生成物。

## 缺陷事实

`resolveJWTSubjectTokenForOrganization` 对外部联邦 JWT 返回 `syntheticFederationToken`，其中 `UserID = sub`（外部字符串，如 `okta-user-abc`）、`ID = "fed:"+sub`。`GetTokenExchangeToken` 随后以 `subjectToken.UserID` 构造并写入 `access_tokens`，且写审计 `records.actor_id`；两列均为非空 `UUID` 且外键指向 `users(id)`（`contracts/schema/40_session.yaml`、`contracts/schema/60_audit.yaml`）。真实库写入会因 `22P02`（非法 UUID）或 `23503`（外键）失败，对外表现为 5xx。既有单测使用内存仓储，未暴露该失败。

## 修复语义

- 与 ADR-038 步骤 1 既有封堵一致：主体模型（`principal_type='workload'`）落地前，token endpoint 对无法表达的主体就地返回 400 `unsupported_grant_type`（"token subjects are limited to users"），不以写库失败暴露 5xx。
- 该守卫位于 subject token 有效性校验之后、任何令牌/审计写入之前；不写 access/refresh 令牌。
- 用户主体（本地 access token / 本地 JWT）的 token exchange 不受影响，Refresh Token 流程保留（R1）。

## 证据（命令与结果）

- `go build ./...` → exit 0
- `go vet ./...` → exit 0
- `go test ./internal/app/auth/... ./internal/infra/federation/... ./internal/app/tokens/... -count=1` → 全绿
  - RED（实现前）：`TestTokenExchange_FederatedSubjectRejectedBeforePersist` 报 "An error is expected but got nil"。
  - GREEN（实现后）：该用例与 `TestTokenExchange_LocalSubjectStillGetsRefreshToken`、`TestIsFederatedSubject`、`TestTokenExchange_FederatedTrustMustMatchCallerOrganization` 全绿。
- `bash scripts/check-layers.sh` → 0
- `bash scripts/check-migrations.sh` → 0
- `bash scripts/verify-docs.sh` → 0（文档锚点/链接/红线/AC 门禁全通过）

## 未验证边界 / 后续

- 未做真实联邦 IdP 的端到端交换（当前能力即为「明确拒绝」，无需真实 IdP 即可判定拒绝语义）。
- 目标态（`principal_type='workload'` 与 `external_subject` 列）仍由 ADR-038 持有，本批不解封；解封后应把联邦交换纳入隔离库真实签发用例。

# 支付回调五阶段管线生产接通（BE-C-08 / 任务 #49）

## 变更

- 范围：`internal/app/payments`、`internal/infra/payment`、`internal/infra/{postgres,mysql}/uow`、`internal/bootstrap`、`internal/transport/http/api/v1/payments`、`docs/design/commerce/payment.md` §5。
- 关键事实：
  - 验签先行：`ChannelGateway.ParseCallback` 直接消费原始字节；Alipay(RSA2)/Stripe(HMAC+容差)/WeChat V3(平台证书+AEAD) 均有独立验签实现与测试。
  - 可信租户：验签成功后按 `(channel, out_trade_no)` 在 system RLS 作用域读取服务端支付单解析 `organization_id`；不采信 URL/query/body/header 组织参数；支付单不存在时拒绝且不写租户域收件。
  - 收件落库：`received → verified → normalized` 每步独立租户事务；`payload_sha256` 全局去重，`event_key` 命中终态时本收件置 `duplicated`。
  - 阶段 5 单事务：锁读支付单 → 租户归属校验（跨租户 `CodeForbidden`）→ `INSERT pay_attempts(attempt_type='callback')` → 更新支付状态与 `attempt_count` → 同事务写审计 record 与 Outbox（`payment.captured` / `payment.charge.failed` / `payment.notified`）→ 收件 `accepted`/`duplicated`；副作用能力缺失即 `CodeInternal` 回滚。
  - Transport：注入 `CallbackPipeline` 后不再自行验签、不回退旧 `OrderService` 路径；错误映射 401（验签/未授权）/503（渠道不可用）/failure（其余），仅管线成功返回成功 ACK。
  - 生产组合根：`wire_transport.go` 注入 `GatewayRegistry` 与 `CallbackRunner`（system/tenant 两种 RLS 作用域），`Attempts()/Outbox()/Records()` 通过窄能力接口获取，并加编译期接口断言。
- 文档：`docs/design/commerce/payment.md` §5.2 阶段顺序改为与实现一致（去重查重 → 验签 → 租户解析与收件落库 → 单事务状态迁移），并说明验签失败不写租户域收件的原因。

## 证据

- `go build ./...` exit 0；`go vet`（app/payments、transport payments、bootstrap、两个 uow 包）exit 0。
- `go test ./internal/app/... ./internal/transport/... ./internal/infra/... -count=1` exit 0，0 FAIL。
- 新增/更新用例：`TestCallbackPipeline_Stage5WritesAttemptOutboxAndAudit`、`TestCallbackPipeline_Stage5FailsClosedWithoutSideEffects`、`TestCallbackPipeline_ResolvesTenantFromServerPayment`、`TestCallbackPipeline_UnknownPaymentIsRejectedWithoutReceipt`、`TestCallbackPipeline_TenantMismatchInStage5Forbidden`、`TestNotify_PipelineOwnsVerificationAndGetsRawBytes`、`internal/infra/payment/callback_verify_test.go` 6 用例。
- 门禁：`bash scripts/check-layers.sh` PASS；`bash scripts/check-migrations.sh` PASS。

## 未验证边界 / 遗留

- 退款渠道异步通知（`refund.*`）尚未投影到 `pay_refunds` 双金额：当前 Stripe `charge.refunded` 等事件不会改写支付状态，但也不会更新退款记录；退款结果收敛仍以 `Refund`/`QueryRefund` 路径为主（设计 §6）。接入需先为 `CallbackEvent` 增加退款单号/事件类型判别并复用 §6.C 锁内状态守卫。
- 未使用真实渠道沙箱做端到端回调（无凭证）；验签以官方向量/自签向量在包测中证明。
- 未跑前端与 E2E（本批无前端改动）。

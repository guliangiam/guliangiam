package payments

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"

	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// CallbackTx 暴露回调管线在单个事务内需要的仓储。
type CallbackTx interface {
	Payments() domain.Repository
	Receipts() domain.CallbackReceiptsRepo
	Attempts() domain.AttemptsRepo
}

// CallbackOutbox / CallbackRecords 是阶段 5 同事务副作用所需的窄能力，
// 避免依赖完整仓储接口；组合根与测试替身都可直接实现。
type CallbackOutbox interface {
	Enqueue(ctx context.Context, item *domainoutbox.OutboxEvent) error
}

type CallbackRecords interface {
	Create(ctx context.Context, record *domainrecords.Record) error
}

// CallbackEffects 是事务可选的同事务副作用能力。
// 阶段 5 必须同时具备 Outbox 与审计写入能力，缺失即失败回滚。
type CallbackEffects interface {
	Outbox() CallbackOutbox
	Records() CallbackRecords
}

// CallbackRunner 提供回调管线需要的两种事务作用域：
//   - WithSystemTx：super_admin RLS，用于按 (channel, out_trade_no) 解析可信租户；
//   - WithTenantTx：受限租户 RLS，用于写收件与推进支付状态。
//
// 生产组合根必须注入；未注入时管线仅使用直接仓储（单元测试路径）。
type CallbackRunner interface {
	WithSystemTx(ctx context.Context, fn func(ctx context.Context, tx CallbackTx) error) error
	WithTenantTx(ctx context.Context, organizationID string, fn func(ctx context.Context, tx CallbackTx) error) error
}

// CallbackPipeline 实现五阶段回调管线：
//
//	阶段 1 收件去重：按 (channel, payload_sha256) 全局查重
//	阶段 2 验签解密：ChannelGateway.ParseCallback 校验原始字节
//	阶段 3 租户解析：验签通过后按 (channel, out_trade_no) 从服务端支付单解析租户
//	阶段 4 收件落库：received → verified → normalized（每步独立持久化）
//	阶段 5 状态迁移：单 UoW 内锁读支付单、推进状态、收件终结
//
// 租户从不采信回调 URL/query/body/header 中的组织参数：验签失败或支付单不存在时
// 无法确定租户，直接拒绝且不写租户域收件、不返回成功 ACK。
type CallbackPipeline struct {
	Clock    clock.Clock
	UUID     uuid.Generator
	Registry *GatewayRegistry
	Runner   CallbackRunner

	// Payments/Receipts/Attempts/Outbox/Records 仅在 Runner 为 nil 时使用（单元测试）。
	Payments domain.Repository
	Receipts domain.CallbackReceiptsRepo
	Attempts domain.AttemptsRepo
	Outbox   CallbackOutbox
	Records  CallbackRecords
}

// GatewayRegistry 维护 channel name → domain.ChannelGateway SPI 的映射。
type GatewayRegistry struct {
	adapters map[string]domain.ChannelGateway
}

func NewGatewayRegistry() *GatewayRegistry {
	return &GatewayRegistry{adapters: map[string]domain.ChannelGateway{}}
}

func (r *GatewayRegistry) Register(name string, gw domain.ChannelGateway) {
	r.adapters[name] = gw
}

func (r *GatewayRegistry) Get(name string) (domain.ChannelGateway, bool) {
	gw, ok := r.adapters[name]
	return gw, ok
}

func (r *GatewayRegistry) Names() []string {
	names := make([]string, 0, len(r.adapters))
	for n := range r.adapters {
		names = append(names, n)
	}
	return names
}

type staticCallbackTx struct {
	payments domain.Repository
	receipts domain.CallbackReceiptsRepo
	attempts domain.AttemptsRepo
	outbox   CallbackOutbox
	records  CallbackRecords
}

func (s staticCallbackTx) Payments() domain.Repository           { return s.payments }
func (s staticCallbackTx) Receipts() domain.CallbackReceiptsRepo { return s.receipts }
func (s staticCallbackTx) Attempts() domain.AttemptsRepo         { return s.attempts }
func (s staticCallbackTx) Outbox() CallbackOutbox                { return s.outbox }
func (s staticCallbackTx) Records() CallbackRecords              { return s.records }

func (p *CallbackPipeline) systemTx(ctx context.Context, fn func(context.Context, CallbackTx) error) error {
	if p.Runner != nil {
		return p.Runner.WithSystemTx(ctx, fn)
	}
	return fn(ctx, staticCallbackTx{payments: p.Payments, receipts: p.Receipts, attempts: p.Attempts, outbox: p.Outbox, records: p.Records})
}

func (p *CallbackPipeline) tenantTx(ctx context.Context, organizationID string, fn func(context.Context, CallbackTx) error) error {
	if p.Runner != nil {
		return p.Runner.WithTenantTx(ctx, organizationID, fn)
	}
	return fn(ctx, staticCallbackTx{payments: p.Payments, receipts: p.Receipts, attempts: p.Attempts, outbox: p.Outbox, records: p.Records})
}

// Process 是管线入口。返回 receiptID 与是否推进了支付状态机；
// 只有返回 nil 错误时 Transport 才可返回成功 ACK。
func (p *CallbackPipeline) Process(ctx context.Context, channel string, payload []byte, headers map[string][]string, clientIP string) (receiptID string, advanced bool, err error) {
	if len(payload) == 0 {
		return "", false, apperrors.NewInvalidArgument("callback payload is empty")
	}
	now := p.Clock.Now()
	h := sha256.Sum256(payload)
	sha := hex.EncodeToString(h[:])

	// ─── 阶段 1 收件去重（全局唯一键，按 system 作用域查） ────────────────
	existing, err := p.lookupReceiptByHash(ctx, channel, sha)
	if err != nil {
		return "", false, err
	}
	if existing != nil {
		if terminalReceipt(existing.ProcessState) {
			return existing.ID, false, nil
		}
		return existing.ID, false, apperrors.NewWithMeta(
			apperrors.CodePaymentVerificationFailed,
			"callback receipt is still non-terminal",
			map[string]any{"field": "processState", "value": existing.ProcessState},
		)
	}

	// ─── 阶段 2 验签解密 ────────────────────────────────────────────────
	gw, ok := p.Registry.Get(channel)
	if !ok {
		return "", false, domain.ErrChannelUnavailable
	}
	event, parseErr := gw.ParseCallback(ctx, domain.CallbackRequest{
		Channel:  channel,
		Payload:  payload,
		Headers:  headers,
		ClientIP: clientIP,
	})
	if parseErr != nil {
		return "", false, apperrors.Wrapf(apperrors.CodePaymentVerificationFailed, parseErr, "parse callback: %v", parseErr)
	}
	if event.OutTradeNo == "" {
		return "", false, apperrors.NewInvalidArgument("callback carries no out_trade_no")
	}

	// ─── 阶段 3 租户解析（服务端可信支付单） ─────────────────────────────
	organizationID, err := p.resolveTenant(ctx, channel, event.OutTradeNo)
	if err != nil {
		return "", false, err
	}

	// ─── 阶段 4 收件落库 received → verified → normalized ────────────────
	id, err := p.UUID.NewString()
	if err != nil {
		return "", false, apperrors.WrapInternalf(err, "generate receipt id")
	}
	receipt := &domain.CallbackReceipt{
		ID:             id,
		OrganizationID: organizationID,
		Channel:        channel,
		PayloadSHA256:  sha,
		Payload:        payload,
		ReceivedAt:     now,
		ProcessState:   domain.ReceiptStateReceived,
		CreatedAt:      now,
		UpdatedAt:      now,
		Revision:       1,
	}
	if clientIP != "" {
		receipt.ClientIP = &clientIP
	}
	if err := p.createReceipt(ctx, organizationID, receipt); err != nil {
		// 并发同报文：Create 撞唯一键后回读既有收件。
		if dup, lookupErr := p.lookupReceiptByHash(ctx, channel, sha); lookupErr == nil && dup != nil {
			return existingResult(dup)
		}
		return "", false, apperrors.Wrap(apperrors.CodePaymentReceiptStorageFailed, err, "create callback receipt")
	}

	evtKey := event.EventKey
	outTradeNo := event.OutTradeNo
	receipt.EventKey = &evtKey
	receipt.OutTradeNo = &outTradeNo
	receipt.RawEvent = map[string]any{
		"rawStatus": event.RawStatus,
		"state":     string(event.State),
	}
	if err := p.advanceReceipt(ctx, organizationID, receipt, domain.ReceiptStateVerified); err != nil {
		return receipt.ID, false, err
	}
	if err := p.advanceReceipt(ctx, organizationID, receipt, domain.ReceiptStateNormalized); err != nil {
		return receipt.ID, false, err
	}

	// ─── 阶段 4b 事件键去重 ─────────────────────────────────────────────
	if evtKey != "" {
		dup, dupErr := p.lookupReceiptByEventKey(ctx, channel, evtKey)
		if dupErr != nil {
			return receipt.ID, false, dupErr
		}
		if dup != nil && dup.ID != receipt.ID {
			if !terminalReceipt(dup.ProcessState) {
				return receipt.ID, false, apperrors.NewWithMeta(
					apperrors.CodePaymentVerificationFailed,
					"duplicate event key is still non-terminal",
					map[string]any{"field": "eventKey", "value": evtKey},
				)
			}
			if err := p.advanceReceipt(ctx, organizationID, receipt, domain.ReceiptStateDuplicated); err != nil {
				return receipt.ID, false, err
			}
			return receipt.ID, false, nil
		}
	}

	// ─── 阶段 5 单事务状态迁移 ──────────────────────────────────────────
	advanced, err = p.applyPayment(ctx, organizationID, channel, receipt, event)
	if err != nil {
		p.rejectReceipt(ctx, organizationID, receipt, err)
		return receipt.ID, false, err
	}
	return receipt.ID, advanced, nil
}

func existingResult(rec *domain.CallbackReceipt) (string, bool, error) {
	if terminalReceipt(rec.ProcessState) {
		return rec.ID, false, nil
	}
	return rec.ID, false, apperrors.NewWithMeta(
		apperrors.CodePaymentVerificationFailed,
		"callback receipt is still non-terminal",
		map[string]any{"field": "processState", "value": rec.ProcessState},
	)
}

func terminalReceipt(state string) bool {
	return state == domain.ReceiptStateAccepted || state == domain.ReceiptStateDuplicated
}

func (p *CallbackPipeline) lookupReceiptByHash(ctx context.Context, channel, sha string) (*domain.CallbackReceipt, error) {
	var out *domain.CallbackReceipt
	err := p.systemTx(ctx, func(ctx context.Context, tx CallbackTx) error {
		recs := tx.Receipts()
		if recs == nil {
			return apperrors.NewInternal("callback pipeline: receipts repository unavailable")
		}
		rec, err := recs.GetByPayloadHash(ctx, channel, sha)
		if err != nil {
			if apperrors.FromError(err).Code == apperrors.CodeNotFound {
				return nil
			}
			return apperrors.WrapInternalf(err, "lookup callback receipt by payload hash")
		}
		out = rec
		return nil
	})
	return out, err
}

func (p *CallbackPipeline) lookupReceiptByEventKey(ctx context.Context, channel, eventKey string) (*domain.CallbackReceipt, error) {
	var out *domain.CallbackReceipt
	err := p.systemTx(ctx, func(ctx context.Context, tx CallbackTx) error {
		recs := tx.Receipts()
		if recs == nil {
			return apperrors.NewInternal("callback pipeline: receipts repository unavailable")
		}
		rec, err := recs.GetByEventKey(ctx, channel, eventKey)
		if err != nil {
			if apperrors.FromError(err).Code == apperrors.CodeNotFound {
				return nil
			}
			return apperrors.WrapInternalf(err, "lookup callback receipt by event key")
		}
		out = rec
		return nil
	})
	return out, err
}

func (p *CallbackPipeline) resolveTenant(ctx context.Context, channel, outTradeNo string) (string, error) {
	var organizationID string
	err := p.systemTx(ctx, func(ctx context.Context, tx CallbackTx) error {
		pay, err := tx.Payments().GetByOutTradeNo(ctx, channel, outTradeNo)
		if err != nil {
			if apperrors.FromError(err).Code == apperrors.CodeNotFound {
				return apperrors.NewInvalidArgument("callback references unknown payment")
			}
			return apperrors.WrapInternalf(err, "resolve callback tenant")
		}
		if pay.OrganizationID == "" {
			return apperrors.NewInternalf("payment %s has no organization", pay.ID)
		}
		organizationID = pay.OrganizationID
		return nil
	})
	if err != nil {
		return "", err
	}
	return organizationID, nil
}

func (p *CallbackPipeline) createReceipt(ctx context.Context, organizationID string, receipt *domain.CallbackReceipt) error {
	return p.tenantTx(ctx, organizationID, func(ctx context.Context, tx CallbackTx) error {
		recs := tx.Receipts()
		if recs == nil {
			return apperrors.NewInternal("callback pipeline: receipts repository unavailable")
		}
		return recs.Create(ctx, receipt)
	})
}

// advanceReceipt 在一个租户事务里持久化单步状态迁移。
func (p *CallbackPipeline) advanceReceipt(ctx context.Context, organizationID string, receipt *domain.CallbackReceipt, state string) error {
	return p.tenantTx(ctx, organizationID, func(ctx context.Context, tx CallbackTx) error {
		if err := receipt.TransitionTo(state); err != nil {
			return apperrors.WrapInternalf(err, "transition receipt to %s", state)
		}
		receipt.UpdatedAt = p.Clock.Now()
		recs := tx.Receipts()
		if recs == nil {
			return apperrors.NewInternal("callback pipeline: receipts repository unavailable")
		}
		if err := recs.Update(ctx, receipt); err != nil {
			return apperrors.WrapInternalf(err, "update receipt %s", state)
		}
		return nil
	})
}

// applyPayment 在同一租户事务里锁读支付单、推进状态，并同事务写
// pay_attempts(attempt_type='callback')、Outbox 领域事件与审计记录，最后把收件置为终态。
// 任一写入失败即回滚，绝不产生"状态已推进但无尝试/事件/审计"的静默缺口。
func (p *CallbackPipeline) applyPayment(ctx context.Context, organizationID, channel string, receipt *domain.CallbackReceipt, event *domain.CallbackEvent) (bool, error) {
	var advanced bool
	err := p.tenantTx(ctx, organizationID, func(ctx context.Context, tx CallbackTx) error {
		pay, err := tx.Payments().GetByOutTradeNo(ctx, channel, event.OutTradeNo)
		if err != nil {
			return apperrors.WrapInternalf(err, "load payment for callback")
		}
		if pay.OrganizationID != organizationID {
			return apperrors.NewForbidden("callback payment does not belong to the resolved tenant")
		}
		attempts := tx.Attempts()
		effects, ok := tx.(CallbackEffects)
		if attempts == nil || !ok || effects.Outbox() == nil || effects.Records() == nil {
			return apperrors.NewInternal("callback pipeline: stage-5 side-effect capabilities unavailable")
		}
		outbox := effects.Outbox()
		records := effects.Records()

		adv, err := advancePaymentFromEvent(pay, event)
		if err != nil {
			return err
		}
		now := p.Clock.Now()

		attemptID, err := p.UUID.NewString()
		if err != nil {
			return apperrors.WrapInternalf(err, "generate callback attempt id")
		}
		state := event.State
		if state == "" {
			state = domain.AttemptStatePending
		}
		attempt := &domain.PayAttempt{
			ID:             attemptID,
			OrganizationID: organizationID,
			PaymentID:      pay.ID,
			Channel:        channel,
			AttemptType:    domain.AttemptTypeCallback,
			AttemptNo:      pay.AttemptCount + 1,
			State:          state,
			OccurredAt:     now,
		}
		if event.ChannelOrderNo != "" {
			channelOrderNo := event.ChannelOrderNo
			attempt.ChannelOrderNo = &channelOrderNo
		}
		if event.Amount != nil {
			attempt.Amount = event.Amount
		}
		if pay.Currency != "" {
			currency := pay.Currency
			attempt.Currency = &currency
		}
		if err := attempts.Create(ctx, attempt); err != nil {
			return apperrors.WrapInternalf(err, "record callback attempt")
		}

		pay.AttemptCount++
		pay.UpdatedAt = now
		pay.Revision++
		if err := tx.Payments().Update(ctx, pay); err != nil {
			return apperrors.WrapInternalf(err, "persist payment state advance")
		}

		eventType := callbackEventType(pay.State)
		auditID, err := p.UUID.NewString()
		if err != nil {
			return apperrors.WrapInternalf(err, "generate callback audit id")
		}
		payload, err := json.Marshal(map[string]any{
			"paymentId": pay.ID,
			"channel":   channel,
			"receiptId": receipt.ID,
			"eventKey":  event.EventKey,
			"state":     pay.State,
		})
		if err != nil {
			return apperrors.WrapInternalf(err, "marshal callback outbox payload")
		}
		org := organizationID
		outboxEvent := &domainoutbox.OutboxEvent{
			ID:             auditID,
			OrganizationID: &org,
			AggregateType:  "payment",
			AggregateID:    pay.ID,
			EventType:      eventType,
			EventVersion:   1,
			Payload:        payload,
			MaxAttempts:    3,
			AvailableAt:    now,
		}
		record := &domainrecords.Record{
			ID:             auditID,
			OrganizationID: organizationID,
			ActorID:        "system",
			Action:         eventType,
			ResourceType:   "payment",
			ResourceID:     pay.ID,
			Surface:        domainrecords.SurfaceProtocol,
			Metadata: map[string]any{
				"channel":   channel,
				"receiptId": receipt.ID,
				"eventKey":  event.EventKey,
				"state":     pay.State,
			},
			CreatedAt: now,
		}
		if err := records.Create(ctx, record); err != nil {
			return apperrors.WrapInternalf(err, "write callback audit record")
		}
		if err := outbox.Enqueue(ctx, outboxEvent); err != nil {
			return apperrors.WrapInternalf(err, "enqueue callback outbox event")
		}

		target := domain.ReceiptStateDuplicated
		if adv {
			target = domain.ReceiptStateAccepted
		}
		if err := receipt.TransitionTo(target); err != nil {
			return apperrors.WrapInternalf(err, "transition receipt to %s", target)
		}
		receipt.UpdatedAt = now
		recs := tx.Receipts()
		if recs == nil {
			return apperrors.NewInternal("callback pipeline: receipts repository unavailable")
		}
		if err := recs.Update(ctx, receipt); err != nil {
			return apperrors.WrapInternalf(err, "update receipt %s", target)
		}
		advanced = adv
		return nil
	})
	return advanced, err
}

// callbackEventType 把支付单最终状态映射到已登记的 payment 领域事件。
func callbackEventType(state string) string {
	switch state {
	case domain.StateSucceeded:
		return "payment.captured"
	case domain.StateFailed:
		return "payment.charge.failed"
	default:
		return "payment.notified"
	}
}

// rejectReceipt 尽力把非终态收件标记为 rejected；失败只告警，不影响失败响应。
func (p *CallbackPipeline) rejectReceipt(ctx context.Context, organizationID string, receipt *domain.CallbackReceipt, cause error) {
	msg := cause.Error()
	if err := p.tenantTx(ctx, organizationID, func(ctx context.Context, tx CallbackTx) error {
		if err := receipt.TransitionTo(domain.ReceiptStateRejected); err != nil {
			return err
		}
		receipt.ErrorMessage = &msg
		receipt.UpdatedAt = p.Clock.Now()
		recs := tx.Receipts()
		if recs == nil {
			return apperrors.NewInternal("callback pipeline: receipts repository unavailable")
		}
		return recs.Update(ctx, receipt)
	}); err != nil {
		slog.WarnContext(ctx, "callback receipt mark-rejected failed",
			"receipt_id", receipt.ID, "state", receipt.ProcessState, "error", err)
	}
}

// advancePaymentFromEvent 根据 channel 回调事件推进 payment 状态机。
// 返回 (是否实际变更, error)。幂等：如果 payment 已在目标状态则返回 false。
func advancePaymentFromEvent(payment *domain.Payment, event *domain.CallbackEvent) (bool, error) {
	if event.Amount != nil && !amountConsistent(*event.Amount, payment.Price) {
		return false, apperrors.NewWithMeta(
			apperrors.CodePaymentConsistencyMismatch,
			"callback amount does not match payment amount",
			map[string]any{"field": "amount", "value": *event.Amount, "expected": payment.Price},
		)
	}
	target := attemptStateToPaymentState(event.State)
	if target == "" || target == payment.State {
		return false, nil // 无变更
	}
	if err := validatePaymentTransition(payment, target); err != nil {
		return false, err
	}
	payment.State = target
	payment.ChannelOrderNo = event.ChannelOrderNo
	payment.Message = event.RawStatus
	return true, nil
}

// attemptStateToPaymentState 把 adapter 的 AttemptState 映射到 Payment.State。
func attemptStateToPaymentState(s domain.AttemptState) string {
	switch s {
	case domain.AttemptStateSucceeded:
		return domain.StateSucceeded
	case domain.AttemptStateFailed:
		return domain.StateFailed
	case domain.AttemptStatePending:
		return domain.StateProcessing
	case domain.AttemptStateRejected, domain.AttemptStateUnknown:
		return "" // 不推进状态机
	}
	return ""
}

// ReceiptNormalized 序列化收件的归一化事件（诊断用）。
func (p *CallbackPipeline) ReceiptNormalized(receipt *domain.CallbackReceipt) (string, error) {
	b, err := json.Marshal(receipt.RawEvent)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func amountConsistent(a, b float64) bool {
	return domain.AmountsEqual(a, b)
}

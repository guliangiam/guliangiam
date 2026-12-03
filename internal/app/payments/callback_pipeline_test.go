package payments

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"testing"

	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/uuid"
	"github.com/stretchr/testify/require"
)

// ─── 内联 stub ─────────────────────────────────────────────────────────

type stubReceiptsRepo struct {
	existing    *domain.CallbackReceipt
	lookupErr   error
	createErr   error
	updateErr   error
	createdRec  *domain.CallbackReceipt
	updatedRecs []*domain.CallbackReceipt
}

func (s *stubReceiptsRepo) Create(ctx context.Context, r *domain.CallbackReceipt) error {
	cp := *r
	s.createdRec = &cp
	return s.createErr
}
func (s *stubReceiptsRepo) GetByPayloadHash(ctx context.Context, channel, payloadHash string) (*domain.CallbackReceipt, error) {
	if s.lookupErr != nil {
		return nil, s.lookupErr
	}
	if s.existing == nil {
		return nil, nil
	}
	cp := *s.existing
	return &cp, nil
}
func (s *stubReceiptsRepo) GetByEventKey(ctx context.Context, channel, eventKey string) (*domain.CallbackReceipt, error) {
	return nil, nil
}
func (s *stubReceiptsRepo) Update(ctx context.Context, r *domain.CallbackReceipt) error {
	cp := *r
	s.updatedRecs = append(s.updatedRecs, &cp)
	return s.updateErr
}
func (s *stubReceiptsRepo) List(ctx context.Context, orgID string, limit, offset int) ([]*domain.CallbackReceipt, int64, error) {
	return nil, 0, nil
}

type stubPaymentsRepo struct {
	payment     *domain.Payment
	getErr      error
	updateErrs  []error
	updateCalls int
	updated     []*domain.Payment
}

func (s *stubPaymentsRepo) GetByID(ctx context.Context, id string) (*domain.Payment, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return s.clonePayment(), nil
}
func (s *stubPaymentsRepo) GetByIDForOrganization(ctx context.Context, id, organizationID string) (*domain.Payment, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	p := s.clonePayment()
	if p == nil || p.OrganizationID != organizationID {
		return nil, errors.New("not found")
	}
	return p, nil
}
func (s *stubPaymentsRepo) GetByChannelOrderNo(ctx context.Context, channel, orderNo string) (*domain.Payment, error) {
	return s.GetByID(ctx, orderNo)
}
func (s *stubPaymentsRepo) GetByOutTradeNo(ctx context.Context, channel, outTradeNo string) (*domain.Payment, error) {
	return s.GetByID(ctx, outTradeNo)
}
func (s *stubPaymentsRepo) List(ctx context.Context, q domain.ListQuery) ([]*domain.Payment, int64, error) {
	return nil, 0, nil
}
func (s *stubPaymentsRepo) Create(ctx context.Context, p *domain.Payment) error { return nil }
func (s *stubPaymentsRepo) Update(ctx context.Context, p *domain.Payment) error {
	cp := *p
	s.updated = append(s.updated, &cp)
	if s.updateCalls < len(s.updateErrs) {
		err := s.updateErrs[s.updateCalls]
		s.updateCalls++
		return err
	}
	return nil
}
func (s *stubPaymentsRepo) Delete(ctx context.Context, id, organizationID string) error { return nil }
func (s *stubPaymentsRepo) clonePayment() *domain.Payment {
	if s.payment == nil {
		return nil
	}
	p := *s.payment
	return &p
}

type stubAttemptsRepo struct {
	created   []*domain.PayAttempt
	createErr error
}

func (s *stubAttemptsRepo) GetByID(ctx context.Context, id string) (*domain.PayAttempt, error) {
	return nil, apperrors.NewNotFound("attempt not found")
}
func (s *stubAttemptsRepo) GetByIDForOrganization(ctx context.Context, id, organizationID string) (*domain.PayAttempt, error) {
	return nil, apperrors.NewNotFound("attempt not found")
}
func (s *stubAttemptsRepo) ListByPayment(ctx context.Context, paymentID string) ([]*domain.PayAttempt, error) {
	return nil, nil
}
func (s *stubAttemptsRepo) ListByPaymentForOrganization(ctx context.Context, paymentID, organizationID string) ([]*domain.PayAttempt, error) {
	return nil, nil
}
func (s *stubAttemptsRepo) ListByRefund(ctx context.Context, refundID string) ([]*domain.PayAttempt, error) {
	return nil, nil
}
func (s *stubAttemptsRepo) Create(ctx context.Context, a *domain.PayAttempt) error {
	if s.createErr != nil {
		return s.createErr
	}
	cp := *a
	s.created = append(s.created, &cp)
	return nil
}

type stubOutbox struct {
	enqueued []*domainoutbox.OutboxEvent
	err      error
}

func (s *stubOutbox) Enqueue(ctx context.Context, item *domainoutbox.OutboxEvent) error {
	if s.err != nil {
		return s.err
	}
	cp := *item
	s.enqueued = append(s.enqueued, &cp)
	return nil
}
func (s *stubOutbox) EnqueueBatch(ctx context.Context, items []*domainoutbox.OutboxEvent) error {
	for _, item := range items {
		if err := s.Enqueue(ctx, item); err != nil {
			return err
		}
	}
	return nil
}

type stubRecords struct {
	created []*domainrecords.Record
	err     error
}

func (s *stubRecords) Create(ctx context.Context, r *domainrecords.Record) error {
	if s.err != nil {
		return s.err
	}
	cp := *r
	s.created = append(s.created, &cp)
	return nil
}

type stubGateway struct {
	parseFunc  func(ctx context.Context, req domain.CallbackRequest) (*domain.CallbackEvent, error)
	refundFunc func(ctx context.Context, req domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError)
	domain.ChannelGateway
}

func (s *stubGateway) Refund(ctx context.Context, req domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError) {
	if s.refundFunc != nil {
		return s.refundFunc(ctx, req)
	}
	return &domain.RefundResult{State: domain.AttemptStateSucceeded, ChannelRefundNo: "ch-refund-1"}, nil
}

func (s *stubGateway) ParseCallback(ctx context.Context, req domain.CallbackRequest) (*domain.CallbackEvent, error) {
	if s.parseFunc != nil {
		return s.parseFunc(ctx, req)
	}
	return &domain.CallbackEvent{
		OutTradeNo:     "order-123",
		ChannelOrderNo: "ch-456",
		State:          domain.AttemptStateSucceeded,
		RawStatus:      "paid",
	}, nil
}
func (s *stubGateway) Metadata() domain.ChannelMetadata {
	return domain.ChannelMetadata{Channel: "stub", SupportsCharge: true, SupportsRefund: true, SupportsQuery: true, SupportsCallback: true}
}

func strPtr(s string) *string { return &s }

// ─── 测试辅助 ─────────────────────────────────────────────────────────────

func newPipeline(receipts domain.CallbackReceiptsRepo, payments domain.Repository, registry *GatewayRegistry) *CallbackPipeline {
	return &CallbackPipeline{
		Clock:    clock.SystemClock{},
		UUID:     uuid.V7Generator{},
		Payments: payments,
		Receipts: receipts,
		Attempts: &stubAttemptsRepo{},
		Outbox:   &stubOutbox{},
		Records:  &stubRecords{},
		Registry: registry,
	}
}

// ─── 五阶段管线测试 ────────────────────────────────────────────────────────

func TestCallbackPipeline_NormalPath(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	payments := &stubPaymentsRepo{
		payment: &domain.Payment{
			ID:             "pay-1",
			OrganizationID: "org-1",
			OutOrderId:     "order-xyz",
			State:          domain.StateProcessing,
			Provider:       "stripe",
		},
	}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	p := newPipeline(receipts, payments, reg)

	payload := []byte(`{"out_trade_no":"order-xyz"}`)
	receiptID, advanced, err := p.Process(context.Background(), "stripe", payload, nil, "127.0.0.1")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if receiptID == "" {
		t.Error("receiptID should not be empty")
	}
	if !advanced {
		t.Error("payment should advance from processing → succeeded")
	}
	// Create 被调用（initial state = received）
	if receipts.createdRec == nil {
		t.Fatal("receipt Create not called")
	}
	if receipts.createdRec.ProcessState != domain.ReceiptStateReceived {
		t.Errorf("receipt initial state = %s, want received", receipts.createdRec.ProcessState)
	}
	if receipts.createdRec.CreatedAt.IsZero() || receipts.createdRec.UpdatedAt.IsZero() {
		t.Error("receipt audit timestamps must be initialized")
	}
	if receipts.createdRec.Revision != 1 {
		t.Errorf("receipt initial revision = %d, want 1", receipts.createdRec.Revision)
	}
	// 最终阶段 5 Update 进 accepted
	lastUpdate := receipts.updatedRecs[len(receipts.updatedRecs)-1]
	if lastUpdate.ProcessState != domain.ReceiptStateAccepted {
		t.Errorf("receipt final state = %s, want accepted", lastUpdate.ProcessState)
	}
}

func TestCallbackPipeline_DuplicatePayload(t *testing.T) {
	payload := []byte(`{"out_trade_no":"dup"}`)
	h := sha256.Sum256(payload)
	sha := hex.EncodeToString(h[:])
	receipts := &stubReceiptsRepo{
		existing: &domain.CallbackReceipt{
			ID:            "existing-1",
			PayloadSHA256: sha,
			ProcessState:  domain.ReceiptStateAccepted,
		},
	}
	payments := &stubPaymentsRepo{}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	p := newPipeline(receipts, payments, reg)
	receiptID, advanced, err := p.Process(context.Background(), "stripe", payload, nil, "")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if receiptID != "existing-1" {
		t.Errorf("receiptID = %s, want existing-1 (short-circuit)", receiptID)
	}
	if advanced {
		t.Error("duplicate should not advance state machine")
	}
	// Create 不应被调用 — 幂等短路
	if receipts.createdRec != nil {
		t.Error("duplicate payload should NOT create new receipt")
	}
}

func TestCallbackPipeline_DuplicateNonTerminalFails(t *testing.T) {
	payload := []byte(`{"out_trade_no":"dup"}`)
	sum := sha256.Sum256(payload)
	receipts := &stubReceiptsRepo{existing: &domain.CallbackReceipt{
		ID: "existing-1", PayloadSHA256: hex.EncodeToString(sum[:]),
		ProcessState: domain.ReceiptStateNormalized,
	}}
	p := newPipeline(receipts, &stubPaymentsRepo{}, NewGatewayRegistry())
	_, advanced, err := p.Process(context.Background(), "stripe", payload, nil, "")
	if err == nil {
		t.Fatal("non-terminal duplicate must not be acknowledged")
	}
	if advanced {
		t.Fatal("non-terminal duplicate must not advance a payment")
	}
}

func TestCallbackPipeline_NoAdapter(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	payments := &stubPaymentsRepo{}
	reg := NewGatewayRegistry() // 空

	p := newPipeline(receipts, payments, reg)
	_, _, err := p.Process(context.Background(), "unknown-channel", []byte(`{}`), nil, "")
	if err == nil {
		t.Fatal("expected ErrChannelUnavailable")
	}
	if err != domain.ErrChannelUnavailable {
		t.Errorf("err = %v, want ErrChannelUnavailable", err)
	}
	if code := apperrors.FromError(err).Code; code != apperrors.CodePaymentChannelUnavailable {
		t.Errorf("code = %s, want %s", code, apperrors.CodePaymentChannelUnavailable)
	}
	// 无适配器时无法验签、也无法解析可信租户：不得写租户域收件
	if receipts.createdRec != nil {
		t.Fatal("receipt must NOT be created when the channel has no adapter")
	}
}

func TestCallbackPipeline_ParseCallbackFails(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	payments := &stubPaymentsRepo{}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{
		parseFunc: func(ctx context.Context, req domain.CallbackRequest) (*domain.CallbackEvent, error) {
			return nil, errors.New("signature mismatch")
		},
	})

	p := newPipeline(receipts, payments, reg)
	_, _, err := p.Process(context.Background(), "stripe", []byte(`{}`), nil, "")
	if err == nil {
		t.Fatal("expected error from ParseCallback")
	}
	if code := apperrors.FromError(err).Code; code != apperrors.CodePaymentVerificationFailed {
		t.Fatalf("code = %s, want %s", code, apperrors.CodePaymentVerificationFailed)
	}
	// 验签失败时租户尚不可信：不落租户域收件，也不返回成功 ACK
	if receipts.createdRec != nil {
		t.Fatal("receipt must NOT be created for an unverified callback")
	}
}

func TestCallbackPipeline_PaymentNotFound(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	payments := &stubPaymentsRepo{} // nil payment → clonePayment 返回 nil → Process 会调 GetByOutTradeNo

	// 直接让 GetByOutTradeNo 返回错误
	payments.getErr = errors.New("payment not found")

	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	p := newPipeline(receipts, payments, reg)
	_, _, err := p.Process(context.Background(), "stripe", []byte(`{}`), nil, "")
	if err == nil {
		t.Fatal("expected payment not found")
	}
}

func TestCallbackPipeline_StateConflict(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	payments := &stubPaymentsRepo{
		payment: &domain.Payment{
			ID:             "pay-1",
			OrganizationID: "org-1",
			OutOrderId:     "order-xyz",
			State:          domain.StateRefunded, // terminal
			Provider:       "stripe",
		},
	}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	p := newPipeline(receipts, payments, reg)
	_, _, err := p.Process(context.Background(), "stripe", []byte(`{}`), nil, "")
	if err == nil {
		t.Fatal("expected state machine conflict error")
	}
}

func TestCallbackPipeline_AlreadyAtTargetIdempotent(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	payments := &stubPaymentsRepo{
		payment: &domain.Payment{
			ID:             "pay-1",
			OrganizationID: "org-1",
			OutOrderId:     "order-xyz",
			State:          domain.StateSucceeded, // already target
			Provider:       "stripe",
		},
	}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	p := newPipeline(receipts, payments, reg)
	_, advanced, err := p.Process(context.Background(), "stripe", []byte(`{}`), nil, "")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if advanced {
		t.Error("already at target state should report advanced=false")
	}
}

// ─── advancePaymentFromEvent 纯函数 ──────────────────────────────────────

func TestAdvancePaymentFromEvent(t *testing.T) {
	cases := []struct {
		name      string
		state     string
		event     domain.AttemptState
		wantAdv   bool
		wantState string
		wantErr   bool
	}{
		{"processing→succeeded", domain.StateProcessing, domain.AttemptStateSucceeded, true, domain.StateSucceeded, false},
		{"processing→failed", domain.StateProcessing, domain.AttemptStateFailed, true, domain.StateFailed, false},
		{"succeeded→succeeded no-op", domain.StateSucceeded, domain.AttemptStateSucceeded, false, domain.StateSucceeded, false},
		{"succeeded→failed conflict", domain.StateSucceeded, domain.AttemptStateFailed, false, "", true},
		{"refunded→succeeded blocked", domain.StateRefunded, domain.AttemptStateSucceeded, false, "", true},
		{"pending no-op", domain.StateProcessing, domain.AttemptStatePending, false, "", false},
		{"unknown no-op", domain.StateProcessing, domain.AttemptStateUnknown, false, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := &domain.Payment{State: c.state}
			evt := &domain.CallbackEvent{State: c.event}
			gotAdv, err := advancePaymentFromEvent(p, evt)
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr=%v", err, c.wantErr)
			}
			if gotAdv != c.wantAdv {
				t.Errorf("advanced = %v, want %v", gotAdv, c.wantAdv)
			}
			if c.wantState != "" && p.State != c.wantState {
				t.Errorf("state = %s, want %s", p.State, c.wantState)
			}
		})
	}
}

func TestAttemptStateToPaymentState(t *testing.T) {
	cases := []struct {
		state domain.AttemptState
		want  string
	}{
		{domain.AttemptStateSucceeded, domain.StateSucceeded},
		{domain.AttemptStateFailed, domain.StateFailed},
		{domain.AttemptStatePending, domain.StateProcessing},
		{domain.AttemptStateRejected, ""},
		{domain.AttemptStateUnknown, ""},
	}
	for _, c := range cases {
		if got := attemptStateToPaymentState(c.state); got != c.want {
			t.Errorf("attemptStateToPaymentState(%q) = %q, want %q", c.state, got, c.want)
		}
	}
}

// ─── GatewayRegistry ──────────────────────────────────────────────────────

func TestGatewayRegistry_RegisterGetNames(t *testing.T) {
	reg := NewGatewayRegistry()
	gw := &stubGateway{}
	reg.Register("stripe", gw)
	reg.Register("alipay", gw)

	if g, ok := reg.Get("stripe"); !ok || g == nil {
		t.Error("Get(stripe) should return registered adapter")
	}
	if _, ok := reg.Get("unknown"); ok {
		t.Error("Get(unknown) should return false")
	}
	names := reg.Names()
	if len(names) != 2 {
		t.Errorf("Names() = %v, want 2 entries", names)
	}
}

// 确保 fmt 在错误场景被触发时有 import
var _ = fmt.Sprintf

func TestCallbackPipeline_ReceiptStorageFailed(t *testing.T) {
	receipts := &stubReceiptsRepo{createErr: errors.New("db down")}
	payments := &stubPaymentsRepo{
		payment: &domain.Payment{
			ID:             "pay-1",
			OrganizationID: "org-1",
			OutOrderId:     "order-xyz",
			State:          domain.StateProcessing,
			Provider:       "stripe",
		},
	}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	p := newPipeline(receipts, payments, reg)
	_, _, err := p.Process(context.Background(), "stripe", []byte("{}"), nil, "")
	if err == nil {
		t.Fatal("expected receipt storage error")
	}
	if code := apperrors.FromError(err).Code; code != apperrors.CodePaymentReceiptStorageFailed {
		t.Fatalf("code = %s, want %s", code, apperrors.CodePaymentReceiptStorageFailed)
	}
	if receipts.createdRec == nil {
		t.Fatal("Create should have been attempted")
	}
}

func TestAmountConsistentUsesExactDecimalUnits(t *testing.T) {
	require.True(t, amountConsistent(0.3, 0.3000))
	require.False(t, amountConsistent(100.0001, 100))
	require.False(t, amountConsistent(99.9999, 100))
}

func TestCallbackPipeline_AmountMismatch(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	payments := &stubPaymentsRepo{
		payment: &domain.Payment{
			ID:             "pay-1",
			OrganizationID: "org-1",
			OutOrderId:     "order-xyz",
			State:          domain.StateProcessing,
			Provider:       "stripe",
			Price:          100,
		},
	}
	wrong := 99.0
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{
		parseFunc: func(ctx context.Context, req domain.CallbackRequest) (*domain.CallbackEvent, error) {
			return &domain.CallbackEvent{
				OutTradeNo:     "order-xyz",
				ChannelOrderNo: "ch-456",
				Amount:         &wrong,
				State:          domain.AttemptStateSucceeded,
				RawStatus:      "paid",
			}, nil
		},
	})

	p := newPipeline(receipts, payments, reg)
	_, advanced, err := p.Process(context.Background(), "stripe", []byte("{}"), nil, "")
	if err == nil {
		t.Fatal("expected consistency mismatch")
	}
	if advanced {
		t.Fatal("mismatched amount must not advance the payment state")
	}
	if code := apperrors.FromError(err).Code; code != apperrors.CodePaymentConsistencyMismatch {
		t.Fatalf("code = %s, want %s", code, apperrors.CodePaymentConsistencyMismatch)
	}
	last := receipts.updatedRecs[len(receipts.updatedRecs)-1]
	if last.ProcessState != domain.ReceiptStateRejected {
		t.Fatalf("receipt final state = %s, want rejected", last.ProcessState)
	}
}

// ─── 可信租户解析与事务作用域 ──────────────────────────────────────────

type recordingRunner struct {
	systemCalls    int
	tenantCalls    int
	tenants        []string
	payments       domain.Repository
	tenantPayments domain.Repository
	receipts       domain.CallbackReceiptsRepo
	attempts       domain.AttemptsRepo
	outbox         CallbackOutbox
	records        CallbackRecords
	noEffects      bool
}

func (r *recordingRunner) effects() (domain.AttemptsRepo, CallbackOutbox, CallbackRecords) {
	if r.noEffects {
		return nil, nil, nil
	}
	attempts := r.attempts
	if attempts == nil {
		attempts = &stubAttemptsRepo{}
	}
	outbox := r.outbox
	if outbox == nil {
		outbox = &stubOutbox{}
	}
	records := r.records
	if records == nil {
		records = &stubRecords{}
	}
	return attempts, outbox, records
}

func (r *recordingRunner) WithSystemTx(ctx context.Context, fn func(context.Context, CallbackTx) error) error {
	r.systemCalls++
	return fn(ctx, staticCallbackTx{payments: r.payments, receipts: r.receipts})
}

func (r *recordingRunner) WithTenantTx(ctx context.Context, organizationID string, fn func(context.Context, CallbackTx) error) error {
	r.tenantCalls++
	r.tenants = append(r.tenants, organizationID)
	payments := r.payments
	if r.tenantPayments != nil {
		payments = r.tenantPayments
	}
	attempts, outbox, records := r.effects()
	return fn(ctx, staticCallbackTx{
		payments: payments, receipts: r.receipts,
		attempts: attempts, outbox: outbox, records: records,
	})
}

func TestCallbackPipeline_ResolvesTenantFromServerPayment(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	payments := &stubPaymentsRepo{payment: &domain.Payment{
		ID:             "pay-1",
		OrganizationID: "org-owned",
		OutOrderId:     "order-xyz",
		State:          domain.StateProcessing,
		Provider:       "stripe",
	}}
	runner := &recordingRunner{payments: payments, receipts: receipts}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	p := &CallbackPipeline{Clock: clock.SystemClock{}, UUID: uuid.V7Generator{}, Registry: reg, Runner: runner}
	if _, _, err := p.Process(context.Background(), "stripe", []byte(`{"out_trade_no":"order-xyz"}`), nil, ""); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if runner.systemCalls == 0 {
		t.Fatal("tenant resolution must run under system scope")
	}
	if receipts.createdRec == nil || receipts.createdRec.OrganizationID != "org-owned" {
		t.Fatalf("receipt organization = %+v, want server-resolved org-owned", receipts.createdRec)
	}
	for _, tenant := range runner.tenants {
		if tenant != "org-owned" {
			t.Fatalf("tenant tx used %q, want org-owned", tenant)
		}
	}
}

func TestCallbackPipeline_UnknownPaymentIsRejectedWithoutReceipt(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	payments := &stubPaymentsRepo{getErr: apperrors.NewNotFound("payment not found")}
	runner := &recordingRunner{payments: payments, receipts: receipts}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	p := &CallbackPipeline{Clock: clock.SystemClock{}, UUID: uuid.V7Generator{}, Registry: reg, Runner: runner}
	_, advanced, err := p.Process(context.Background(), "stripe", []byte(`{"out_trade_no":"missing"}`), nil, "")
	if err == nil {
		t.Fatal("unknown payment must be rejected")
	}
	if advanced {
		t.Fatal("unknown payment must not advance anything")
	}
	if receipts.createdRec != nil {
		t.Fatal("no tenant-scoped receipt may be written for an unknown payment")
	}
	if runner.tenantCalls != 0 {
		t.Fatalf("tenant transactions = %d, want 0", runner.tenantCalls)
	}
}

func TestCallbackPipeline_Stage5WritesAttemptOutboxAndAudit(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	payments := &stubPaymentsRepo{payment: &domain.Payment{
		ID: "pay-1", OrganizationID: "org-owned", OutOrderId: "order-xyz",
		State: domain.StateProcessing, Provider: "stripe", AttemptCount: 2, Currency: "CNY",
	}}
	attempts := &stubAttemptsRepo{}
	outbox := &stubOutbox{}
	records := &stubRecords{}
	runner := &recordingRunner{
		payments: payments, receipts: receipts,
		attempts: attempts, outbox: outbox, records: records,
	}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	p := &CallbackPipeline{Clock: clock.SystemClock{}, UUID: uuid.V7Generator{}, Registry: reg, Runner: runner}
	receiptID, advanced, err := p.Process(context.Background(), "stripe", []byte(`{"out_trade_no":"order-xyz"}`), nil, "")
	require.NoError(t, err)
	require.True(t, advanced)
	require.NotEmpty(t, receiptID)

	require.Len(t, attempts.created, 1, "stage 5 must record exactly one callback attempt")
	attempt := attempts.created[0]
	require.Equal(t, domain.AttemptTypeCallback, attempt.AttemptType)
	require.Equal(t, "pay-1", attempt.PaymentID)
	require.Equal(t, "org-owned", attempt.OrganizationID)
	require.Equal(t, "stripe", attempt.Channel)
	require.Equal(t, 3, attempt.AttemptNo, "callback attempt must follow prior charge attempts")
	require.Equal(t, domain.AttemptStateSucceeded, attempt.State)
	require.False(t, attempt.OccurredAt.IsZero())

	require.Len(t, records.created, 1, "stage 5 must write one audit record")
	record := records.created[0]
	require.Equal(t, "payment.captured", record.Action)
	require.Equal(t, "payment", record.ResourceType)
	require.Equal(t, "pay-1", record.ResourceID)
	require.Equal(t, "org-owned", record.OrganizationID)

	require.Len(t, outbox.enqueued, 1, "stage 5 must enqueue one outbox event")
	event := outbox.enqueued[0]
	require.Equal(t, "payment", event.AggregateType)
	require.Equal(t, "pay-1", event.AggregateID)
	require.Equal(t, "payment.captured", event.EventType)
	require.NotNil(t, event.OrganizationID)
	require.Equal(t, "org-owned", *event.OrganizationID)
}

func TestCallbackPipeline_Stage5FailsClosedWithoutSideEffects(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	payments := &stubPaymentsRepo{payment: &domain.Payment{
		ID: "pay-1", OrganizationID: "org-owned", OutOrderId: "order-xyz",
		State: domain.StateProcessing, Provider: "stripe",
	}}
	// 模拟事务缺少阶段 5 副作用能力。
	runner := &recordingRunner{payments: payments, receipts: receipts, noEffects: true}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	p := &CallbackPipeline{Clock: clock.SystemClock{}, UUID: uuid.V7Generator{}, Registry: reg, Runner: runner}
	_, advanced, err := p.Process(context.Background(), "stripe", []byte(`{"out_trade_no":"order-xyz"}`), nil, "")
	require.Error(t, err)
	require.False(t, advanced)
	require.Equal(t, apperrors.CodeInternal, apperrors.FromError(err).Code)
	require.Empty(t, payments.updated, "missing side effects must roll back the payment advance")
	last := receipts.updatedRecs[len(receipts.updatedRecs)-1]
	require.Equal(t, domain.ReceiptStateRejected, last.ProcessState)
}

func TestCallbackPipeline_TenantMismatchInStage5Forbidden(t *testing.T) {
	receipts := &stubReceiptsRepo{}
	// system 作用域解析得到 org-a 的支付单；租户作用域读到 org-b（模拟串租户）。
	runner := &recordingRunner{
		payments: &stubPaymentsRepo{payment: &domain.Payment{
			ID: "pay-1", OrganizationID: "org-a", OutOrderId: "order-xyz",
			State: domain.StateProcessing, Provider: "stripe",
		}},
		tenantPayments: &stubPaymentsRepo{payment: &domain.Payment{
			ID: "pay-2", OrganizationID: "org-b", OutOrderId: "order-xyz",
			State: domain.StateProcessing, Provider: "stripe",
		}},
		receipts: receipts,
	}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	p := &CallbackPipeline{Clock: clock.SystemClock{}, UUID: uuid.V7Generator{}, Registry: reg, Runner: runner}
	_, advanced, err := p.Process(context.Background(), "stripe", []byte(`{"out_trade_no":"order-xyz"}`), nil, "")
	if err == nil {
		t.Fatal("cross-tenant payment must be rejected")
	}
	if advanced {
		t.Fatal("cross-tenant payment must not advance")
	}
	if code := apperrors.FromError(err).Code; code != apperrors.CodeForbidden {
		t.Fatalf("code = %s, want %s", code, apperrors.CodeForbidden)
	}
}

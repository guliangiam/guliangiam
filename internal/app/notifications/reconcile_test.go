package notifications

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// fakeDeliveryRepo 只实现 ListStaleUnknown：其余方法由内嵌接口占位（对账不调用）。
type fakeDeliveryRepo struct {
	domain.DeliveryRepository
	stale []*domain.Delivery
	err   error

	calls         int
	updatedBefore time.Time
	limit         int
}

func (f *fakeDeliveryRepo) ListStaleUnknown(_ context.Context, updatedBefore time.Time, limit int) ([]*domain.Delivery, error) {
	f.calls++
	f.updatedBefore = updatedBefore
	f.limit = limit
	if f.err != nil {
		return nil, f.err
	}
	return f.stale, nil
}

// fakeLedgerUoW 暴露通知台账能力；其余访问器由内嵌接口占位。
type fakeLedgerUoW struct {
	appuow.UnitOfWork
	deliveries domain.DeliveryRepository
}

func (f fakeLedgerUoW) NotificationEvents() domain.EventRepository             { return nil }
func (f fakeLedgerUoW) NotificationDeliveries() domain.DeliveryRepository      { return f.deliveries }
func (f fakeLedgerUoW) NotificationTemplates() domain.TemplateRepository       { return nil }
func (f fakeLedgerUoW) NotificationPolicies() domain.PolicyRepository          { return nil }
func (f fakeLedgerUoW) NotificationSuppressions() domain.SuppressionRepository { return nil }
func (f fakeLedgerUoW) NotificationEventPreferences() domain.EventPreferenceRepository {
	return nil
}

// plainUoW 不实现台账能力，用于覆盖「UoW 不支持台账」的失败路径。
type plainUoW struct {
	appuow.UnitOfWork
}

func newTestReconciler(uow appuow.UnitOfWork, logs *bytes.Buffer) *Reconciler {
	reconciler := NewReconciler(uow, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	reconciler.Interval = time.Minute
	reconciler.StaleAfter = 15 * time.Minute
	reconciler.Limit = 7
	return reconciler
}

func TestReconcilerRunOnceWithoutStaleRowsIsNoop(t *testing.T) {
	repo := &fakeDeliveryRepo{}
	var logs bytes.Buffer
	reconciler := newTestReconciler(fakeLedgerUoW{deliveries: repo}, &logs)

	result, err := reconciler.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if result != (Reconciled{}) {
		t.Fatalf("result = %+v, want zero counts", result)
	}
	if repo.calls != 1 {
		t.Fatalf("ListStaleUnknown calls = %d, want 1", repo.calls)
	}
	if repo.limit != 7 {
		t.Fatalf("limit = %d, want configured limit", repo.limit)
	}
	// 阈值必须是「now - StaleAfter」，而不是 now（否则刚写入的 unknown 会被立刻对账）。
	if age := time.Since(repo.updatedBefore); age < 15*time.Minute || age > 16*time.Minute {
		t.Fatalf("updatedBefore is %s ago, want ~15m", age)
	}
}

func TestReconcilerRunOnceCountsStaleUnknownWithoutResending(t *testing.T) {
	repo := &fakeDeliveryRepo{stale: []*domain.Delivery{
		{ID: "d-1", Channel: ChannelSMS, Recipient: "+8613800000000", RecipientMasked: "+861****0000", LastErrorCode: "timeout"},
		{ID: "d-2", Channel: ChannelEmail, Recipient: "alice@example.com", RecipientMasked: "a***@example.com", LastErrorCode: "timeout"},
	}}
	var logs bytes.Buffer
	reconciler := newTestReconciler(fakeLedgerUoW{deliveries: repo}, &logs)

	result, err := reconciler.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if result.Stale != 2 || result.Errors != 0 {
		t.Fatalf("result = %+v, want 2 stale / 0 error", result)
	}
	if repo.calls != 1 {
		t.Fatalf("ListStaleUnknown calls = %d, want 1", repo.calls)
	}

	output := logs.String()
	if !strings.Contains(output, "d-1") || !strings.Contains(output, "timeout") {
		t.Fatalf("log must carry delivery_id and error_code: %s", output)
	}
	if !strings.Contains(output, "+861****0000") {
		t.Fatalf("log must carry the masked recipient: %s", output)
	}
	// 台账在库内落 recipient_enc + recipient_masked，明文只允许存在于内存。
	if strings.Contains(output, "+8613800000000") || strings.Contains(output, "alice@example.com") {
		t.Fatalf("log must never carry a plaintext recipient: %s", output)
	}
}

func TestReconcilerRunOnceReportsRowsWithoutIdentity(t *testing.T) {
	repo := &fakeDeliveryRepo{stale: []*domain.Delivery{{Channel: ChannelSMS}}}
	var logs bytes.Buffer
	reconciler := newTestReconciler(fakeLedgerUoW{deliveries: repo}, &logs)

	result, err := reconciler.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if result.Stale != 0 || result.Errors != 1 {
		t.Fatalf("result = %+v, want 0 stale / 1 error", result)
	}
}

func TestReconcilerRunOnceFailsWhenUoWLacksLedger(t *testing.T) {
	var logs bytes.Buffer
	reconciler := newTestReconciler(plainUoW{}, &logs)

	_, err := reconciler.RunOnce(context.Background())
	if err == nil {
		t.Fatal("RunOnce() must fail when the unit of work has no notification ledger")
	}
	if code := apperrors.FromError(err).Code; code != apperrors.CodeInternal {
		t.Fatalf("error code = %s, want %s", code, apperrors.CodeInternal)
	}
}

func TestReconcilerRunOncePropagatesListFailure(t *testing.T) {
	repo := &fakeDeliveryRepo{err: errors.New("ledger unavailable")}
	var logs bytes.Buffer
	reconciler := newTestReconciler(fakeLedgerUoW{deliveries: repo}, &logs)

	if _, err := reconciler.RunOnce(context.Background()); err == nil {
		t.Fatal("RunOnce() must surface the ledger error")
	}
}

func TestReconcilerStartStopIsIdempotent(t *testing.T) {
	var logs bytes.Buffer
	reconciler := newTestReconciler(fakeLedgerUoW{deliveries: &fakeDeliveryRepo{}}, &logs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reconciler.Start(ctx)
	reconciler.Start(ctx) // 重复 Start 不得再起 goroutine
	reconciler.Stop()
	reconciler.Stop() // 重复 Stop 不得 panic（close of closed channel）
}

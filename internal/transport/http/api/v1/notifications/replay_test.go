package notifications

import (
	"context"
	"testing"
	"time"

	guuid "github.com/google/uuid"

	appnotifications "github.com/guliangiam/guliangiam/internal/app/notifications"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appusernotifications "github.com/guliangiam/guliangiam/internal/app/usernotifications"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// replayUoW 是重放接口测试的最小事务 fake：台账 Requeue 恒冲突（模拟「已 sent
// 的投递不可重放」），审计只收集 records/outbox。
type replayUoW struct {
	appuow.UnitOfWork
	records []*domainrecords.Record
	outbox  []*domainoutbox.OutboxEvent
}

func (u *replayUoW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func (u *replayUoW) NotificationEvents() domain.EventRepository { return nil }
func (u *replayUoW) NotificationDeliveries() domain.DeliveryRepository {
	return replayDeliveryRepo{}
}
func (u *replayUoW) NotificationTemplates() domain.TemplateRepository { return nil }
func (u *replayUoW) NotificationPolicies() domain.PolicyRepository    { return nil }
func (u *replayUoW) NotificationSuppressions() domain.SuppressionRepository {
	return nil
}
func (u *replayUoW) NotificationEventPreferences() domain.EventPreferenceRepository {
	return nil
}
func (u *replayUoW) Records() domainrecords.Repository { return replayRecordRepo{uow: u} }
func (u *replayUoW) Outbox() domainoutbox.Repository   { return replayOutboxRepo{uow: u} }

type replayDeliveryRepo struct {
	domain.DeliveryRepository
}

func (replayDeliveryRepo) Requeue(context.Context, string, string, time.Time, string, string) (*domain.Delivery, error) {
	return nil, apperrors.NewConflict("only dead or failed deliveries can be replayed")
}

type replayRecordRepo struct {
	domainrecords.Repository
	uow *replayUoW
}

func (r replayRecordRepo) Create(_ context.Context, record *domainrecords.Record) error {
	r.uow.records = append(r.uow.records, record)
	return nil
}

type replayOutboxRepo struct {
	domainoutbox.Repository
	uow *replayUoW
}

func (r replayOutboxRepo) Enqueue(_ context.Context, event *domainoutbox.OutboxEvent) error {
	r.uow.outbox = append(r.uow.outbox, event)
	return nil
}

type replayClock struct{}

func (replayClock) Now() time.Time { return time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC) }

// 重放已 sent 投递必须返回 200 + failed（而不是 500）：审计 resource_id 与
// outbox.aggregate_id 都必须是合法 UUID。
func TestRetrySentDeliverySucceedsWithFailedReport(t *testing.T) {
	uow := &replayUoW{}
	publisher := appnotifications.NewPublisher(replayClock{}, platformuuid.V7Generator{}, uow, nil, nil, "", nil)
	handler := NewHandler(appnotifications.Service{Publisher: publisher}, appusernotifications.Service{})

	result, err := handler.RetryDelivery(context.Background(),
		"11111111-1111-1111-1111-111111111111",
		"22222222-2222-2222-2222-222222222222",
		RetryDeliveryRequest{Reason: "second replay must be rejected"},
		appnotifications.Actor{ID: "33333333-3333-3333-3333-333333333333"},
	)
	if err != nil {
		t.Fatalf("RetryDelivery() error = %v, want 200 with failed report", err)
	}
	if len(result.Enqueued) != 0 || len(result.Failed) != 1 {
		t.Fatalf("result = %+v, want 0 enqueued / 1 failed", result)
	}
	if len(uow.outbox) != 1 || len(uow.records) != 1 {
		t.Fatalf("audit writes = %d records / %d outbox, want 1/1", len(uow.records), len(uow.outbox))
	}
	if _, parseErr := guuid.Parse(uow.outbox[0].AggregateID); parseErr != nil {
		t.Fatalf("outbox.aggregate_id %q 必须是合法 UUID：%v", uow.outbox[0].AggregateID, parseErr)
	}
	if uow.records[0].ResourceID != uow.outbox[0].AggregateID {
		t.Fatalf("审计 resource_id %q 与 aggregate_id %q 不一致",
			uow.records[0].ResourceID, uow.outbox[0].AggregateID)
	}
}

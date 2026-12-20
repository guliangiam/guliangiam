package notifications

import (
	"context"
	"testing"
	"time"

	guuid "github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// 审计写入要求 tx.Records()/tx.Outbox() 可用，且台账能力通过类型断言获取；
// 这里用最小 fake 覆盖该路径，其余 UnitOfWork 方法由内嵌 nil 接口占位。
type governanceUoW struct {
	appuow.UnitOfWork
	policies *stubPolicyRepo
	records  *stubRecordRepo
	outbox   *stubOutboxRepo
}

func (u *governanceUoW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func (u *governanceUoW) NotificationPolicies() domain.PolicyRepository { return u.policies }
func (u *governanceUoW) NotificationEvents() domain.EventRepository    { return nil }
func (u *governanceUoW) NotificationDeliveries() domain.DeliveryRepository {
	return nil
}
func (u *governanceUoW) NotificationTemplates() domain.TemplateRepository { return nil }
func (u *governanceUoW) NotificationSuppressions() domain.SuppressionRepository {
	return nil
}
func (u *governanceUoW) NotificationEventPreferences() domain.EventPreferenceRepository {
	return nil
}
func (u *governanceUoW) Records() domainrecords.Repository { return u.records }
func (u *governanceUoW) Outbox() domainoutbox.Repository   { return u.outbox }

type stubPolicyRepo struct {
	domain.PolicyRepository
	upserted []*domain.ChannelPolicy
	deleted  []string
}

func (r *stubPolicyRepo) Upsert(_ context.Context, policy *domain.ChannelPolicy) error {
	r.upserted = append(r.upserted, policy)
	return nil
}

func (r *stubPolicyRepo) Delete(_ context.Context, _, eventType string) error {
	r.deleted = append(r.deleted, eventType)
	return nil
}

type stubRecordRepo struct {
	domainrecords.Repository
	created []*domainrecords.Record
}

func (r *stubRecordRepo) Create(_ context.Context, record *domainrecords.Record) error {
	r.created = append(r.created, record)
	return nil
}

type stubOutboxRepo struct {
	domainoutbox.Repository
	events []*domainoutbox.OutboxEvent
}

func (r *stubOutboxRepo) Enqueue(_ context.Context, event *domainoutbox.OutboxEvent) error {
	r.events = append(r.events, event)
	return nil
}

func newGovernanceService() (Service, *governanceUoW) {
	uoW := &governanceUoW{
		policies: &stubPolicyRepo{},
		records:  &stubRecordRepo{},
		outbox:   &stubOutboxRepo{},
	}
	service := Service{
		Clock: stubGovernanceClock{now: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)},
		UUID:  platformuuid.V7Generator{},
		UOW:   uoW,
	}
	return service, uoW
}

type stubGovernanceClock struct{ now time.Time }

func (c stubGovernanceClock) Now() time.Time { return c.now }

// NTF-04 回归：渠道策略审计把事件键当 resource_id，而 outbox.aggregate_id 是
// UUID 列，导致 upsert/delete 写 outbox 时 500。审计必须使用合法 UUID 资源标识。
func TestUpsertChannelPolicyAuditsUUIDResource(t *testing.T) {
	service, uoW := newGovernanceService()

	dto, err := service.UpsertChannelPolicy(context.Background(), UpsertChannelPolicyCommand{
		OrganizationID: "11111111-1111-1111-1111-111111111111",
		EventType:      "*",
		Enabled:        true,
		Items:          nil, // 空 items 必须可提交
	})
	require.NoError(t, err)
	require.NotNil(t, dto)
	require.Len(t, uoW.policies.upserted, 1)

	require.Len(t, uoW.records.created, 1)
	record := uoW.records.created[0]
	assert.Equal(t, "notification_channel_policies", record.ResourceType)
	assert.Equal(t, uoW.policies.upserted[0].ID, record.ResourceID, "upsert 使用策略主键作为审计资源标识")
	if _, parseErr := guuid.Parse(record.ResourceID); parseErr != nil {
		t.Fatalf("resource_id %q 必须是合法 UUID：%v", record.ResourceID, parseErr)
	}

	require.Len(t, uoW.outbox.events, 1)
	event := uoW.outbox.events[0]
	if _, parseErr := guuid.Parse(event.AggregateID); parseErr != nil {
		t.Fatalf("outbox.aggregate_id %q 必须是合法 UUID：%v", event.AggregateID, parseErr)
	}
	assert.Equal(t, record.ResourceID, event.AggregateID)
}

func TestDeleteChannelPolicyAuditsUUIDResource(t *testing.T) {
	service, uoW := newGovernanceService()
	organizationID := "11111111-1111-1111-1111-111111111111"

	require.NoError(t, service.DeleteChannelPolicy(context.Background(), organizationID, "*", Actor{}))
	require.Len(t, uoW.records.created, 1)
	record := uoW.records.created[0]
	assert.Equal(t, "notification_channel_policies", record.ResourceType)
	assert.Equal(t, channelPolicyAuditResourceID(organizationID, "*"), record.ResourceID)
	if _, parseErr := guuid.Parse(record.ResourceID); parseErr != nil {
		t.Fatalf("resource_id %q 必须是合法 UUID：%v", record.ResourceID, parseErr)
	}

	// 同一 (租户, 事件键) 的删除审计资源标识稳定，便于按资源检索。
	require.NoError(t, service.DeleteChannelPolicy(context.Background(), organizationID, "*", Actor{}))
	require.Len(t, uoW.records.created, 2)
	assert.Equal(t, record.ResourceID, uoW.records.created[1].ResourceID)
}

package notifications

import (
	"context"
	"errors"
	"testing"
	"time"

	guuid "github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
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

// F4 回归：策略项 id 是 UUID 列。此前新增项没赋值，空串触发
// `invalid input syntax for type uuid: ""`，PUT 策略恒 500。
func TestUpsertChannelPolicyAssignsStableItemIDs(t *testing.T) {
	service, uoW := newGovernanceService()
	command := UpsertChannelPolicyCommand{
		OrganizationID: "11111111-1111-1111-1111-111111111111",
		EventType:      "*",
		Enabled:        true,
		Items: []ChannelPolicyItemDTO{
			{Channel: "inapp", Position: 0},
			{Channel: "email", Position: 1, Priority: 1},
		},
	}

	_, err := service.UpsertChannelPolicy(context.Background(), command)
	require.NoError(t, err)
	require.Len(t, uoW.policies.upserted, 1)
	first := uoW.policies.upserted[0]
	require.Len(t, first.Items, 2)

	seen := map[string]bool{}
	for _, item := range first.Items {
		if _, parseErr := guuid.Parse(item.ID); parseErr != nil {
			t.Fatalf("策略项 id %q 必须是合法 UUID：%v", item.ID, parseErr)
		}
		if seen[item.ID] {
			t.Fatalf("策略项 id 重复：%s", item.ID)
		}
		seen[item.ID] = true
		if item.ID == first.ID {
			t.Fatal("策略项 id 不能与策略主键相同")
		}
	}

	// 重复提交同一策略：项 id 稳定，便于审计与幂等排查。
	_, err = service.UpsertChannelPolicy(context.Background(), command)
	require.NoError(t, err)
	require.Len(t, uoW.policies.upserted, 2)
	second := uoW.policies.upserted[1]
	require.Len(t, second.Items, 2)
	for i := range first.Items {
		assert.Equal(t, first.Items[i].ID, second.Items[i].ID)
	}
}

// 空 items 的 upsert 仍必须成功（清空渠道项是合法操作）。
func TestUpsertChannelPolicyWithEmptyItemsSucceeds(t *testing.T) {
	service, uoW := newGovernanceService()
	_, err := service.UpsertChannelPolicy(context.Background(), UpsertChannelPolicyCommand{
		OrganizationID: "11111111-1111-1111-1111-111111111111",
		EventType:      "*",
		Enabled:        false,
	})
	require.NoError(t, err)
	require.Len(t, uoW.policies.upserted, 1)
	assert.Empty(t, uoW.policies.upserted[0].Items)
}

// 同一策略 items 内渠道重复是「请求可解析但违反规则」的语义校验：必须 422，
// 且 details 用 field=items[i].channel 定位到具体下标，而不是笼统回 400。
func TestUpsertChannelPolicyDuplicateChannelReturns422FieldDetail(t *testing.T) {
	service, uoW := newGovernanceService()

	_, err := service.UpsertChannelPolicy(context.Background(), UpsertChannelPolicyCommand{
		OrganizationID: "11111111-1111-1111-1111-111111111111",
		EventType:      "*",
		Enabled:        true,
		Items: []ChannelPolicyItemDTO{
			{Channel: string(domain.ChannelEmail), Position: 0},
			{Channel: string(domain.ChannelEmail), Position: 1},
		},
	})
	require.Error(t, err)

	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr), "want *errors.Error, got %T: %v", err, err)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
	assert.Equal(t, "items[1].channel", appErr.Meta["field"])
	assert.Equal(t, 1, appErr.Meta["index"])
	assert.Equal(t, string(domain.ChannelEmail), appErr.Meta["value"])
	assert.Equal(t, "duplicate_channel_in_policy", appErr.Meta["reason"])
	// 语义校验必须在事务/写入之前拒绝，不得留下半条策略。
	assert.Empty(t, uoW.policies.upserted)
}

// 测试发送只接受外部 provider 渠道：in-app 与未知渠道都必须 422，
// details 给出 field=channel、违规 value 与可改的 allowed 外部渠道闭集。
func TestSendTestNonExternalChannelReturns422FieldDetail(t *testing.T) {
	service, _ := newGovernanceService()
	// Publisher 非 nil 以越过「publisher 未配置」的 500 前置检查；
	// 非法渠道在调用 Publisher 之前即被拒绝，零值 Publisher 不会被使用。
	service.Publisher = &Publisher{}

	for _, channel := range []string{string(domain.ChannelInApp), "not-a-channel", ""} {
		t.Run("channel="+channel, func(t *testing.T) {
			_, err := service.SendTest(context.Background(), TestSendCommand{
				OrganizationID: "11111111-1111-1111-1111-111111111111",
				Channel:        channel,
			})
			require.Error(t, err)

			var appErr *apperrors.Error
			require.True(t, errors.As(err, &appErr), "want *errors.Error, got %T: %v", err, err)
			assert.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
			assert.Equal(t, "channel", appErr.Meta["field"])
			assert.Equal(t, channel, appErr.Meta["value"])
			assert.Equal(t, "external_channel_required_for_test_send", appErr.Meta["reason"])

			allowed, ok := appErr.Meta["allowed"].([]string)
			require.True(t, ok, "details.allowed must be []string, got %T", appErr.Meta["allowed"])
			assert.NotEmpty(t, allowed)
			assert.NotContains(t, allowed, string(domain.ChannelInApp))
			assert.Contains(t, allowed, string(domain.ChannelEmail))
		})
	}
}

// assertSemantic422 断言错误是 422 语义错误且 details 三元组（field/value/reason）
// 落在 Meta（HTTP 层原样序列化到 error.details）。
func assertSemantic422(t *testing.T, err error, field, value, reason string) *apperrors.Error {
	t.Helper()
	require.Error(t, err)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr), "want *errors.Error, got %T: %v", err, err)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
	assert.Equal(t, field, appErr.Meta["field"])
	assert.Equal(t, value, appErr.Meta["value"])
	assert.Equal(t, reason, appErr.Meta["reason"])
	return appErr
}

// 其余残留 400 站点按 4.14.1 改 422 后的字段级 details 契约：
// 模板渠道、策略项渠道、订阅项渠道、直发跨字段规则、模板动作闭集。
func TestRemainingSemanticSitesReturn422WithFieldDetails(t *testing.T) {
	const orgID = "11111111-1111-1111-1111-111111111111"

	t.Run("create template unsupported channel", func(t *testing.T) {
		service, _ := newGovernanceService()
		_, err := service.CreateTemplate(context.Background(), CreateTemplateCommand{
			OrganizationID: orgID,
			EventType:      "tickets.created",
			Channel:        "fax",
		})
		appErr := assertSemantic422(t, err, "channel", "fax", "unsupported_notification_channel")
		assert.NotContains(t, appErr.Meta, "index", "标量字段不得带 index")
		allowed, ok := appErr.Meta["allowed"].([]string)
		require.True(t, ok)
		assert.Contains(t, allowed, string(domain.ChannelEmail))
		assert.Contains(t, allowed, string(domain.ChannelInApp))
	})

	t.Run("upsert policy unsupported item channel", func(t *testing.T) {
		service, uoW := newGovernanceService()
		_, err := service.UpsertChannelPolicy(context.Background(), UpsertChannelPolicyCommand{
			OrganizationID: orgID,
			EventType:      "*",
			Enabled:        true,
			Items:          []ChannelPolicyItemDTO{{Channel: "fax"}},
		})
		appErr := assertSemantic422(t, err, "items[0].channel", "fax", "unsupported_notification_channel")
		assert.Equal(t, 0, appErr.Meta["index"])
		assert.Empty(t, uoW.policies.upserted, "渠道非法时不得写入策略")
	})

	t.Run("update preferences unsupported item channel", func(t *testing.T) {
		service, _ := newGovernanceService()
		err := service.UpdateEventPreferences(context.Background(), orgID, "user-1",
			[]EventPreferenceDTO{{EventType: "tickets.created", Channel: "fax"}}, Actor{})
		appErr := assertSemantic422(t, err, "items[0].channel", "fax", "unsupported_notification_channel")
		assert.Equal(t, 0, appErr.Meta["index"])
	})

	t.Run("direct send in-app channel violates external-only rule", func(t *testing.T) {
		service, _ := newGovernanceService()
		service.Publisher = &Publisher{}
		_, err := service.Publisher.PublishDirect(context.Background(), DirectSendRequest{
			OrganizationID: orgID,
			Channel:        domain.ChannelInApp,
		})
		appErr := assertSemantic422(t, err, "channel", "inapp", "external_channel_required_for_direct_send")
		allowed, ok := appErr.Meta["allowed"].([]string)
		require.True(t, ok)
		assert.NotContains(t, allowed, string(domain.ChannelInApp))
		assert.Contains(t, allowed, string(domain.ChannelEmail))
	})

	t.Run("transition template unsupported action", func(t *testing.T) {
		base, _ := newGovernanceService()
		templateRepo := &stubTemplateVersionRepo{version: &domain.TemplateVersion{
			ID:         "ver-1",
			TemplateID: "tpl-1",
		}}
		base.UOW = &transitionActionUoW{governanceUoW: base.UOW.(*governanceUoW), templates: templateRepo}

		err := base.TransitionTemplateVersion(context.Background(), "explode", orgID, "tpl-1", "ver-1", "", Actor{})
		appErr := assertSemantic422(t, err, "action", "explode", "unsupported_template_action")
		assert.Equal(t, []string{"submit", "publish", "retire"}, appErr.Meta["allowed"])
	})
}

// transitionActionUoW 让 TransitionTemplateVersion 走到 action switch：
// WithinTransaction 把自身（覆盖 NotificationTemplates）作为 tx 传入。
type transitionActionUoW struct {
	*governanceUoW
	templates domain.TemplateRepository
}

func (u *transitionActionUoW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func (u *transitionActionUoW) NotificationTemplates() domain.TemplateRepository {
	return u.templates
}

type stubTemplateVersionRepo struct {
	domain.TemplateRepository
	version *domain.TemplateVersion
}

func (r *stubTemplateVersionRepo) GetVersion(_ context.Context, _, versionID string) (*domain.TemplateVersion, error) {
	if r.version != nil && versionID == r.version.ID {
		return r.version, nil
	}
	return nil, apperrors.NewNotFound("notification template version not found")
}

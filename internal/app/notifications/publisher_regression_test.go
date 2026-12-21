package notifications

import (
	"context"
	"testing"
	"time"

	guuid "github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	inboxdomain "github.com/guliangiam/guliangiam/internal/domain/usernotifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// 本文件用内存 fake 驱动真实 Publisher（不是只测 Render/Preview）：
// 覆盖「管理员广播显式文案」「改密幂等键含事件实例」「重放已 sent 投递」
// 「queue_depth 暴露」四条回归路径。

const publisherTestOrgID = "11111111-1111-1111-1111-111111111111"

type publisherTestEventRepo struct {
	domain.EventRepository
	created []*domain.Event
}

func (r *publisherTestEventRepo) CreateIfAbsent(_ context.Context, event *domain.Event) (*domain.Event, bool, error) {
	r.created = append(r.created, event)
	return event, true, nil
}

type publisherTestDeliveryRepo struct {
	domain.DeliveryRepository
	created    []*domain.Delivery
	requeueErr error
}

func (r *publisherTestDeliveryRepo) CreateIfAbsent(_ context.Context, delivery *domain.Delivery) (*domain.Delivery, bool, error) {
	r.created = append(r.created, delivery)
	return delivery, true, nil
}

func (r *publisherTestDeliveryRepo) Requeue(_ context.Context, _, _ string, _ time.Time, _, _ string) (*domain.Delivery, error) {
	if r.requeueErr != nil {
		return nil, r.requeueErr
	}
	return &domain.Delivery{ID: "requeued", Channel: ChannelEmail, Status: domain.DeliveryPending}, nil
}

type publisherTestInboxRepo struct {
	inboxdomain.Repository
	created []*inboxdomain.Notification
}

func (r *publisherTestInboxRepo) Create(_ context.Context, notification *inboxdomain.Notification) error {
	r.created = append(r.created, notification)
	return nil
}

func (r *publisherTestInboxRepo) ListPreferences(_ context.Context, _, _ string) ([]*inboxdomain.Preference, error) {
	return nil, nil
}

type publisherTestTemplateRepo struct {
	domain.TemplateRepository
}

func (r *publisherTestTemplateRepo) FindPublished(_ context.Context, _ domain.TemplateLookup) (*domain.TemplateVersion, error) {
	return nil, nil
}

type publisherTestPolicyRepo struct {
	domain.PolicyRepository
}

func (r *publisherTestPolicyRepo) Resolve(_ context.Context, _, _ string) (*domain.ChannelPolicy, error) {
	return nil, nil
}

type publisherTestSuppressionRepo struct {
	domain.SuppressionRepository
	reason domain.SuppressionReason
}

func (r *publisherTestSuppressionRepo) IsSuppressed(_ context.Context, _ string, _ Channel, _ string, _ time.Time) (domain.SuppressionReason, bool, error) {
	if r.reason == "" {
		return "", false, nil
	}
	return r.reason, true, nil
}

type publisherTestEventPrefRepo struct {
	domain.EventPreferenceRepository
}

func (r *publisherTestEventPrefRepo) ListForUser(_ context.Context, _, _ string) ([]*domain.EventPreference, error) {
	return nil, nil
}

type publisherTestUoW struct {
	appuow.UnitOfWork
	events       *publisherTestEventRepo
	deliveries   *publisherTestDeliveryRepo
	inbox        *publisherTestInboxRepo
	templates    *publisherTestTemplateRepo
	policies     *publisherTestPolicyRepo
	suppressions *publisherTestSuppressionRepo
	preferences  *publisherTestEventPrefRepo
	records      *stubRecordRepo
	outbox       *stubOutboxRepo
}

func (u *publisherTestUoW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func (u *publisherTestUoW) NotificationEvents() domain.EventRepository { return u.events }
func (u *publisherTestUoW) NotificationDeliveries() domain.DeliveryRepository {
	return u.deliveries
}
func (u *publisherTestUoW) NotificationTemplates() domain.TemplateRepository {
	return u.templates
}
func (u *publisherTestUoW) NotificationPolicies() domain.PolicyRepository { return u.policies }
func (u *publisherTestUoW) NotificationSuppressions() domain.SuppressionRepository {
	return u.suppressions
}
func (u *publisherTestUoW) NotificationEventPreferences() domain.EventPreferenceRepository {
	return u.preferences
}
func (u *publisherTestUoW) UserNotifications() inboxdomain.Repository { return u.inbox }
func (u *publisherTestUoW) Records() domainrecords.Repository         { return u.records }
func (u *publisherTestUoW) Outbox() domainoutbox.Repository           { return u.outbox }

func newPublisherTestUoW() *publisherTestUoW {
	return &publisherTestUoW{
		events:       &publisherTestEventRepo{},
		deliveries:   &publisherTestDeliveryRepo{},
		inbox:        &publisherTestInboxRepo{},
		templates:    &publisherTestTemplateRepo{},
		policies:     &publisherTestPolicyRepo{},
		suppressions: &publisherTestSuppressionRepo{},
		preferences:  &publisherTestEventPrefRepo{},
		records:      &stubRecordRepo{},
		outbox:       &stubOutboxRepo{},
	}
}

func newPublisherTestInstance(uow *publisherTestUoW) *Publisher {
	return NewPublisher(
		stubGovernanceClock{now: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)},
		platformuuid.V7Generator{},
		uow,
		nil,
		nil,
		"",
		nil,
	)
}

// 同步广播/outbox 广播把管理员文案放进 LegacyTitle/LegacyContent，未置
// PreferLegacy 时注册表模板按缺失变量渲染为空。真实发布路径必须保留显式文案。
func TestPublisherKeepsExplicitBroadcastContent(t *testing.T) {
	uow := newPublisherTestUoW()
	publisher := newPublisherTestInstance(uow)

	result, err := publisher.Publish(context.Background(), PublishRequest{
		EventKey:       "notifications.broadcast.sent",
		OrganizationID: publisherTestOrgID,
		Recipients:     []Recipient{{UserID: "22222222-2222-2222-2222-222222222222"}},
		Source:         "application",
		SourceType:     "broadcast",
		Title:          "E2E broadcast 标题",
		Content:        "通知模块重构 E2E 站内信",
		Link:           "/notifications",
		PreferLegacy:   true,
	})
	require.NoError(t, err)
	require.Len(t, uow.inbox.created, 1)
	assert.Equal(t, "E2E broadcast 标题", uow.inbox.created[0].Title)
	assert.Contains(t, uow.inbox.created[0].Content, "通知模块重构 E2E 站内信")

	require.Len(t, uow.deliveries.created, 1)
	delivery := uow.deliveries.created[0]
	assert.Equal(t, "E2E broadcast 标题", delivery.Subject)
	assert.Contains(t, delivery.Content, "通知模块重构 E2E 站内信")
	assert.Equal(t, domain.RenderSourceLegacy, delivery.RenderSource)
	require.Len(t, result.Enqueued, 1)
	assert.Equal(t, ChannelInApp, result.Enqueued[0].Channel)
}

// 同一业务来源的两次真实动作必须各自一条通知事实；重投同一实例才幂等。
func TestPublisherSeparatesEventInstances(t *testing.T) {
	uow := newPublisherTestUoW()
	publisher := newPublisherTestInstance(uow)
	recipient := []Recipient{{UserID: "33333333-3333-3333-3333-333333333333"}}

	publish := func(instanceID string) string {
		_, err := publisher.Publish(context.Background(), PublishRequest{
			EventKey:       "auth.password.changed",
			OrganizationID: publisherTestOrgID,
			Recipients:     recipient,
			SourceType:     "user",
			SourceID:       "33333333-3333-3333-3333-333333333333",
			InstanceID:     instanceID,
		})
		require.NoError(t, err)
		return uow.events.created[len(uow.events.created)-1].IdempotencyKey
	}

	first := publish("outbox-1")
	second := publish("outbox-2")
	assert.NotEqual(t, first, second, "两次真实改密必须是两条通知事实")
	assert.Equal(t, first, publish("outbox-1"), "同一事件实例重投必须幂等")
}

// 重放已 sent 的投递会被 Requeue 拒绝：此前审计资源标识取空串/逗号拼接，
// outbox.aggregate_id 是 UUID 列，直接把整笔重放打成 500。
func TestReplayRejectedDeliveryAuditsValidUUIDResource(t *testing.T) {
	uow := newPublisherTestUoW()
	uow.deliveries.requeueErr = apperrors.NewConflict("only dead or failed deliveries can be replayed")
	publisher := newPublisherTestInstance(uow)

	result, err := publisher.Replay(context.Background(), ReplayRequest{
		OrganizationID: publisherTestOrgID,
		DeliveryIDs:    []string{"44444444-4444-4444-4444-444444444444"},
		Reason:         "E2E second replay must be rejected",
	})
	require.NoError(t, err)
	assert.Empty(t, result.Enqueued)
	require.Len(t, result.Failed, 1)

	require.Len(t, uow.records.created, 1)
	require.Len(t, uow.outbox.events, 1)
	resourceID := uow.records.created[0].ResourceID
	_, parseErr := guuid.Parse(resourceID)
	assert.NoError(t, parseErr, "审计 resource_id 必须是合法 UUID")
	assert.Equal(t, resourceID, uow.outbox.events[0].AggregateID)
}

// 多条成功重放时资源标识也不能是逗号拼接的 id 列表。
func TestReplayMultipleDeliveriesAuditsSingleUUID(t *testing.T) {
	uow := newPublisherTestUoW()
	publisher := newPublisherTestInstance(uow)

	result, err := publisher.Replay(context.Background(), ReplayRequest{
		OrganizationID: publisherTestOrgID,
		DeliveryIDs: []string{
			"55555555-5555-5555-5555-555555555555",
			"66666666-6666-6666-6666-666666666666",
		},
		Reason: "bulk replay",
	})
	require.NoError(t, err)
	require.Len(t, result.Enqueued, 2)
	require.Len(t, uow.outbox.events, 1)
	_, parseErr := guuid.Parse(uow.outbox.events[0].AggregateID)
	assert.NoError(t, parseErr, "outbox.aggregate_id 必须是单个合法 UUID")
}

// 抑制原因必须从仓储原样传给策略层：user_optout 只约束非必达，渠道反馈
// （bounce/complaint）对必达同样强制生效。此前发布器把一切抑制都写成
// channel_feedback，导致必达类别被用户退订错误拦下。
func TestPublisherHonoursSuppressionReason(t *testing.T) {
	cases := []struct {
		name           string
		eventKey       string
		reason         domain.SuppressionReason
		wantEmail      bool
		wantSuppressed SuppressReason
	}{
		{
			name:      "必达 + user_optout 仍投递",
			eventKey:  "auth.password.changed",
			reason:    domain.SuppressionUserOptOut,
			wantEmail: true,
		},
		{
			name:           "必达 + bounce 被抑制",
			eventKey:       "auth.password.changed",
			reason:         domain.SuppressionBounce,
			wantEmail:      false,
			wantSuppressed: SuppressChannelFeedback,
		},
		{
			name:           "非必达 + user_optout 被抑制",
			eventKey:       "tickets.replied",
			reason:         domain.SuppressionUserOptOut,
			wantEmail:      false,
			wantSuppressed: SuppressUserOptOut,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			uow := newPublisherTestUoW()
			uow.suppressions.reason = testCase.reason
			publisher := newPublisherTestInstance(uow)

			result, err := publisher.Publish(context.Background(), PublishRequest{
				EventKey:       testCase.eventKey,
				OrganizationID: publisherTestOrgID,
				Recipients: []Recipient{{
					UserID: "77777777-7777-7777-7777-777777777777",
					Email:  "user@example.test",
				}},
			})
			require.NoError(t, err)

			emailDelivered := false
			for _, delivery := range uow.deliveries.created {
				if delivery.Channel == ChannelEmail {
					emailDelivered = true
				}
			}
			assert.Equal(t, testCase.wantEmail, emailDelivered)

			var suppressed *SuppressedChannel
			for index := range result.Suppressed {
				if result.Suppressed[index].Channel == ChannelEmail {
					suppressed = &result.Suppressed[index]
				}
			}
			if testCase.wantEmail {
				assert.Nil(t, suppressed, "必达类别不应因用户退订被剔除")
				return
			}
			require.NotNil(t, suppressed, "邮件渠道应被抑制")
			assert.Equal(t, testCase.wantSuppressed, suppressed.Reason)
		})
	}
}

// notification_queue_depth 必须在入队/状态转移后被写入并能被 /metrics 暴露。
func TestQueueDepthGaugeIsExposed(t *testing.T) {
	observeQueueDepth(ChannelInApp, domain.DeliverySent, 1)
	observeQueueDepth(ChannelEmail, domain.DeliveryDead, 2)

	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	var (
		hasSeries            bool
		inappSent, emailDead float64
	)
	for _, family := range families {
		if family.GetName() != "guliangiam_notification_queue_depth" {
			continue
		}
		for _, metric := range family.GetMetric() {
			labels := map[string]string{}
			for _, label := range metric.GetLabel() {
				labels[label.GetName()] = label.GetValue()
			}
			switch labels["channel"] + "/" + labels["status"] {
			case "inapp/sent":
				inappSent = metric.GetGauge().GetValue()
				hasSeries = true
			case "email/dead":
				emailDead = metric.GetGauge().GetValue()
				hasSeries = true
			}
		}
	}
	require.True(t, hasSeries, "queue_depth 未注册到默认注册表（/metrics 不会暴露）")
	assert.GreaterOrEqual(t, inappSent, 1.0)
	assert.GreaterOrEqual(t, emailDead, 2.0)
}

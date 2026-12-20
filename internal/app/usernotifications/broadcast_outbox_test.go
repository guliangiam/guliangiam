package usernotifications

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	appnotifications "github.com/guliangiam/guliangiam/internal/app/notifications"
	"github.com/guliangiam/guliangiam/internal/platform/outbox"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingPublisher 记录每次发布请求，并按站内信渠道返回入队结果。
type recordingPublisher struct {
	requests []appnotifications.PublishRequest
}

func (p *recordingPublisher) Publish(_ context.Context, request appnotifications.PublishRequest) (*appnotifications.PublishResult, error) {
	p.requests = append(p.requests, request)
	userID := ""
	if len(request.Recipients) > 0 {
		userID = request.Recipients[0].UserID
	}
	return &appnotifications.PublishResult{
		RequestID: request.IdempotencyKey,
		Created:   true,
		Enqueued: []appnotifications.EnqueuedDelivery{{
			DeliveryID:          "delivery-" + userID,
			Channel:             appnotifications.ChannelInApp,
			InboxNotificationID: "inbox-" + userID,
			Status:              appnotifications.DeliverySent,
		}},
	}, nil
}

func newBroadcastHandler(publisher Publisher) *NotificationBroadcastOutboxHandler {
	service := Service{
		Clock:     fixedClock{now: time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)},
		UUID:      platformuuid.V7Generator{},
		Publisher: publisher,
	}
	return NewNotificationBroadcastOutboxHandler(service, nil)
}

func broadcastItem(eventType, payload string) *outbox.OutboxItem {
	organizationID := "11111111-1111-1111-1111-111111111111"
	return &outbox.OutboxItem{
		ID:             "evt-1",
		OrganizationID: &organizationID,
		AggregateType:  NotificationBroadcastAggregateType,
		EventType:      eventType,
		Payload:        []byte(payload),
	}
}

// NTF-02 回归：aggregate_type=notification 的广播请求必须真正扇出为逐用户通知，
// 而不是因为「没有 handler」被 Worker 转死信、接口表现为 delivered=0。
func TestBroadcastOutboxHandlerPublishesPerRecipient(t *testing.T) {
	publisher := &recordingPublisher{}
	handler := newBroadcastHandler(publisher)

	item := broadcastItem("notification.broadcast.requested",
		`{"userIds":["u1","u2"],"category":"announcement","title":"维护通知","content":"系统将于今晚维护"}`)
	require.NoError(t, handler.Handle(context.Background(), item))

	require.Len(t, publisher.requests, 2, "每个收件人必须产生一次发布")
	assert.Equal(t, "u1", publisher.requests[0].Recipients[0].UserID)
	assert.Equal(t, "u2", publisher.requests[1].Recipients[0].UserID)
	assert.Equal(t, "notifications.broadcast.sent", publisher.requests[0].EventKey)
	assert.Equal(t, "维护通知", publisher.requests[0].Title)
	assert.Equal(t, "系统将于今晚维护", publisher.requests[0].Content)
	assert.NotEmpty(t, publisher.requests[0].IdempotencyKey, "必须按事件派生幂等键")

	// 重投同一条 outbox 事件：幂等键不变，发布侧据此去重。
	firstKey := publisher.requests[0].IdempotencyKey
	require.NoError(t, handler.Handle(context.Background(), item))
	require.Len(t, publisher.requests, 4)
	assert.Equal(t, firstKey, publisher.requests[2].IdempotencyKey, "重投必须复用同一幂等键")
}

func TestBroadcastOutboxHandlerFailsWhenPublisherMissing(t *testing.T) {
	handler := newBroadcastHandler(nil)
	err := handler.Handle(context.Background(), broadcastItem("notification.broadcast.requested",
		`{"userIds":["u1"],"category":"system","title":"t","content":"c"}`))
	require.Error(t, err, "发布端口未装配时必须报错让事件重投，而不是静默丢消息")
}

// F3 回归：direct_sent / published 等审计事件同样以 aggregate_type='notification'
// 落库，payload 是审计指标（recipients 是计数而不是名单）。它们不应被当成广播
// 请求，更不应打出 `has no recipients` 或转死信。
func TestBroadcastOutboxHandlerSkipsAuditEvents(t *testing.T) {
	publisher := &recordingPublisher{}
	handler := newBroadcastHandler(publisher)

	for _, eventType := range []string{
		"notifications.broadcast.sent",
		"notifications.direct_sent",
		"notifications.published",
		"notifications.replayed",
	} {
		item := broadcastItem(eventType, `{"channel":"inapp","provider_id":"","recipients":3}`)
		require.NoError(t, handler.Handle(context.Background(), item), "审计事件必须放行：%s", eventType)
	}
	assert.Empty(t, publisher.requests, "审计事件不得触发扇出")
}

// 未登记的审计动作（后续新增）同样按审计事件放行，而不是让 Worker 转死信。
func TestBroadcastOutboxHandlerTreatsUnknownEventAsAuditNoop(t *testing.T) {
	publisher := &recordingPublisher{}
	handler := newBroadcastHandler(publisher)
	require.NoError(t, handler.Handle(context.Background(),
		broadcastItem("notifications.future_action", `{"event_key":"x"}`)))
	assert.Empty(t, publisher.requests)
}

// 广播请求缺少收件人是生产者契约错误：重投无意义，必须显式失败进死信。
func TestBroadcastOutboxHandlerRejectsRequestWithoutRecipients(t *testing.T) {
	publisher := &recordingPublisher{}
	handler := newBroadcastHandler(publisher)
	err := handler.Handle(context.Background(),
		broadcastItem("notification.broadcast.requested", `{"category":"system","title":"t","content":"c"}`))
	require.Error(t, err)
	assert.Empty(t, publisher.requests)
}

// 生产端字段可能是 snake_case、嵌套 request 对象，或 recipients 里放对象。
func TestBroadcastOutboxHandlerAcceptsProducerPayloadShapes(t *testing.T) {
	cases := []struct {
		name    string
		payload string
		want    []string
		title   string
	}{
		{
			name:    "snake_case",
			payload: `{"user_ids":["u1","u2"],"category":"system","title":"t","content":"c"}`,
			want:    []string{"u1", "u2"},
			title:   "t",
		},
		{
			name:    "nested_request",
			payload: `{"request":{"userIds":["u3"],"category":"system","title":"嵌套","content":"c"}}`,
			want:    []string{"u3"},
			title:   "嵌套",
		},
		{
			name:    "recipient_objects",
			payload: `{"recipients":[{"userId":"u4"},{"id":"u5"}],"category":"system","title":"t","content":"c"}`,
			want:    []string{"u4", "u5"},
			title:   "t",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			publisher := &recordingPublisher{}
			handler := newBroadcastHandler(publisher)
			require.NoError(t, handler.Handle(context.Background(),
				broadcastItem("notification.broadcast.requested", tc.payload)))
			require.Len(t, publisher.requests, len(tc.want))
			for i, want := range tc.want {
				assert.Equal(t, want, publisher.requests[i].Recipients[0].UserID)
			}
			assert.Equal(t, tc.title, publisher.requests[0].Title)
		})
	}
}

// F3 集成：从一条真实落库形态的 outbox 事件（JSON payload 字节）到逐用户站内信
// 发布请求，确认整条链路而不是测试夹具自说自话。
func TestBroadcastOutboxHandlerFansOutRealOutboxEvent(t *testing.T) {
	publisher := &recordingPublisher{}
	handler := newBroadcastHandler(publisher)

	// 生产者按 HTTP 广播请求体落库：organizationId 在组织列，payload 是请求体。
	payload, err := json.Marshal(map[string]any{
		"userIds":    []string{"u1", "u2", "u3"},
		"category":   "announcement",
		"title":      "E2E broadcast",
		"content":    "通知模块重构 E2E 站内信",
		"link":       "/console/inbox",
		"allowReply": true,
	})
	require.NoError(t, err)

	organizationID := "11111111-1111-1111-1111-111111111111"
	item := &outbox.OutboxItem{
		ID:             "0193f7c2-0000-7000-8000-00000000e2e1",
		OrganizationID: &organizationID,
		AggregateType:  NotificationBroadcastAggregateType,
		AggregateID:    "0193f7c2-0000-7000-8000-00000000e2e1",
		EventType:      "notification.broadcast.requested",
		EventVersion:   1,
		Payload:        payload,
	}
	require.NoError(t, handler.Handle(context.Background(), item))

	require.Len(t, publisher.requests, 3, "每个收件人一次站内信发布")
	for i, request := range publisher.requests {
		assert.Equal(t, []string{"u1", "u2", "u3"}[i], request.Recipients[0].UserID)
		assert.Equal(t, "notifications.broadcast.sent", request.EventKey)
		assert.Equal(t, "E2E broadcast", request.Title)
		assert.Equal(t, "通知模块重构 E2E 站内信", request.Content)
		assert.Equal(t, "/console/inbox", request.Link)
		require.NotNil(t, request.AllowReply)
		assert.True(t, *request.AllowReply)
		assert.Equal(t, organizationID, request.OrganizationID)
	}
	// 幂等键由 outbox 事件 ID 派生：重投不产生第二条站内信事实。
	first := publisher.requests[0].IdempotencyKey
	require.NoError(t, handler.Handle(context.Background(), item))
	require.Len(t, publisher.requests, 6)
	assert.Equal(t, first, publisher.requests[3].IdempotencyKey)
}

func TestBroadcastOutboxHandlerIgnoresOtherAggregates(t *testing.T) {
	publisher := &recordingPublisher{}
	handler := newBroadcastHandler(publisher)
	item := broadcastItem("notification.broadcast.requested", `{"userIds":["u1"]}`)
	item.AggregateType = "webhook"
	require.NoError(t, handler.Handle(context.Background(), item))
	assert.Empty(t, publisher.requests)
}

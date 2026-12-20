package usernotifications

import (
	"context"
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

func TestBroadcastOutboxHandlerNoRecipientsIsNoop(t *testing.T) {
	publisher := &recordingPublisher{}
	handler := newBroadcastHandler(publisher)
	require.NoError(t, handler.Handle(context.Background(),
		broadcastItem("notification.broadcast.requested", `{"category":"system","title":"t","content":"c"}`)))
	assert.Empty(t, publisher.requests)
}

func TestBroadcastOutboxHandlerRejectsUnknownEventType(t *testing.T) {
	handler := newBroadcastHandler(&recordingPublisher{})
	err := handler.Handle(context.Background(), broadcastItem("notification.unknown", `{}`))
	require.Error(t, err)
}

func TestBroadcastOutboxHandlerIgnoresOtherAggregates(t *testing.T) {
	publisher := &recordingPublisher{}
	handler := newBroadcastHandler(publisher)
	item := broadcastItem("notification.broadcast.requested", `{"userIds":["u1"]}`)
	item.AggregateType = "webhook"
	require.NoError(t, handler.Handle(context.Background(), item))
	assert.Empty(t, publisher.requests)
}

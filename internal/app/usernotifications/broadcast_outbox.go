package usernotifications

import (
	"context"
	"log/slog"
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/outbox"
	tentxtx "github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

// NotificationBroadcastAggregateType 是 outbox 中承载「管理员广播请求」的聚合类型。
//
// 广播若走 outbox（异步扇出/削峰），事件落库时只记录请求；真正写站内信与投递
// 台账由本处理器完成。此前该聚合没有任何 handler，Worker 会把每条广播直接
// 转死信，接口返回 delivered=0。
const NotificationBroadcastAggregateType = "notification"

// notificationBroadcastEventTypes 是处理器接受的广播事件类型。
// 生产端只需指定其一；未知事件类型返回错误交由 Worker 死信，避免静默吞掉。
var notificationBroadcastEventTypes = map[string]struct{}{
	"notification.broadcast.requested":  {},
	"notifications.broadcast.requested": {},
	"notification.broadcast":            {},
	"notifications.broadcast.sent":      {},
}

// NotificationBroadcastOutboxHandler 把 outbox 中的广播请求扇出为逐用户通知。
//
// 幂等：以 outbox 事件 ID 作为 BroadcastCommand.IdempotencySeed，重投时同一
// (事件, 收件人) 只会命中一次发布幂等，不会重复写收件箱或二次外发。
type NotificationBroadcastOutboxHandler struct {
	Service Service
	Logger  *slog.Logger
	// Publisher 延迟解析统一发布端口，原因同 InboxEventHandler。
	Publisher func() Publisher
}

// NewNotificationBroadcastOutboxHandler 构造广播处理器。logger 为 nil 时用默认。
func NewNotificationBroadcastOutboxHandler(service Service, logger *slog.Logger) *NotificationBroadcastOutboxHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &NotificationBroadcastOutboxHandler{
		Service: service,
		Logger:  logger.With("component", "notification-broadcast-handler"),
	}
}

// WithPublisher 注入延迟解析的发布端口（组合根装配顺序：Worker 先启动）。
func (h *NotificationBroadcastOutboxHandler) WithPublisher(load func() Publisher) *NotificationBroadcastOutboxHandler {
	h.Publisher = load
	return h
}

// Handle 实现 outbox.DeliveryHandler。
func (h *NotificationBroadcastOutboxHandler) Handle(ctx context.Context, item *outbox.OutboxItem) error {
	if item == nil || item.AggregateType != NotificationBroadcastAggregateType {
		return nil
	}
	if _, ok := notificationBroadcastEventTypes[item.EventType]; !ok {
		return apperrors.NewInvalidArgumentf(
			"unsupported notification outbox event type %q", item.EventType)
	}
	if item.OrganizationID == nil || strings.TrimSpace(*item.OrganizationID) == "" {
		// 广播必须归属租户；无组织的事件无法确定 RLS 作用域，交人工处置。
		return apperrors.NewInvalidArgument("notification broadcast outbox event has no organization")
	}

	payload := decodePayload(item.Payload)
	command := BroadcastCommand{
		OrganizationID:  strings.TrimSpace(*item.OrganizationID),
		UserIDs:         broadcastPayloadUserIDs(payload),
		Category:        broadcastPayloadText(payload, "category"),
		Title:           broadcastPayloadText(payload, "title"),
		Content:         broadcastPayloadText(payload, "content"),
		Link:            broadcastPayloadText(payload, "link"),
		AllowReply:      broadcastPayloadBool(payload, "allowReply"),
		IdempotencySeed: item.ID,
	}
	if len(command.UserIDs) == 0 {
		h.Logger.WarnContext(ctx, "notification broadcast outbox event has no recipients",
			"event_type", item.EventType, "outbox_id", item.ID)
		return nil
	}

	if h.Publisher != nil {
		h.Service.Publisher = h.Publisher()
	}
	if h.Service.Publisher == nil {
		return apperrors.NewInternal("notification publisher is not configured for broadcast events")
	}

	// outbox worker 没有请求租户上下文；收件箱与投递台账是 FORCE RLS，
	// 必须在系统作用域事务内写（租户由 payload/事件组织列显式给出）。
	result, err := h.Service.Broadcast(tentxtx.System(ctx), command)
	if err != nil {
		return err
	}
	if result.Failed > 0 {
		// 部分失败必须重投：已成功的收件人依靠幂等种子不会重复，失败者获得重试。
		h.Logger.ErrorContext(ctx, "notification broadcast partially failed",
			"event_type", item.EventType, "delivered", result.Delivered, "failed", result.Failed)
		return apperrors.NewInternalf(
			"notification broadcast delivered %d, failed %d", result.Delivered, result.Failed)
	}
	h.Logger.InfoContext(ctx, "notification broadcast delivered",
		"event_type", item.EventType, "delivered", result.Delivered)
	return nil
}

// broadcastPayloadUserIDs 兼容 userIds / recipients 两种生产端字段名。
func broadcastPayloadUserIDs(payload map[string]any) []string {
	if payload == nil {
		return nil
	}
	for _, key := range []string{"userIds", "recipients"} {
		raw, ok := payload[key]
		if !ok {
			continue
		}
		switch typed := raw.(type) {
		case []any:
			ids := make([]string, 0, len(typed))
			for _, item := range typed {
				if value, ok := item.(string); ok && strings.TrimSpace(value) != "" {
					ids = append(ids, strings.TrimSpace(value))
				}
			}
			return ids
		case []string:
			return typed
		}
	}
	return nil
}

func broadcastPayloadText(payload map[string]any, key string) string {
	if payload == nil {
		return ""
	}
	value, ok := payload[key]
	if !ok {
		return ""
	}
	if text, ok := value.(string); ok {
		return strings.TrimSpace(text)
	}
	return ""
}

func broadcastPayloadBool(payload map[string]any, key string) bool {
	if payload == nil {
		return false
	}
	value, ok := payload[key]
	if !ok {
		return false
	}
	flag, _ := value.(bool)
	return flag
}

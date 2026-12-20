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
// 该聚合不是广播独占：通知发布器的审计嵌入（direct_sent / published / replayed）
// 同样以 aggregate_type='notification' 落库，payload 是审计指标（channel、
// provider_id、recipients 为**计数**）而不是收件人名单。处理器按事件类型区分：
// 只有显式广播请求才扇出，审计类事件一律视为已完成的通知事实，直接放行。
const NotificationBroadcastAggregateType = "notification"

// notificationBroadcastRequestEventTypes 是真正需要扇出的广播请求事件。
//
// 注意不要再把 `notifications.broadcast.sent` 当请求：它是发布完成后的结果事件，
// 也是直发/广播审计实际写入 outbox 的事件名；此前误判会让审计事件被当成广播
// 请求，日志不断报 `has no recipients`。
var notificationBroadcastRequestEventTypes = map[string]struct{}{
	"notification.broadcast.requested":  {},
	"notifications.broadcast.requested": {},
}

// notificationAuditEventTypes 是通知审计/结果类事件，处理器不做扇出。
// 列出的类型只用于日志可读性；未列出的其他事件同样按审计事件放行，
// 因为该聚合由审计嵌入共享，新增审计动作不应让 Worker 转死信。
var notificationAuditEventTypes = map[string]struct{}{
	"notification.broadcast":             {},
	"notifications.broadcast":            {},
	"notifications.broadcast.sent":       {},
	"notifications.direct_sent":          {},
	"notifications.published":            {},
	"notifications.replayed":             {},
	"notifications.template.published":   {},
	"notifications.test_sent":            {},
	"notifications.preference.updated":   {},
	"notifications.policy.updated":       {},
	"notifications.suppression.updated":  {},
	"notifications.suppression.created":  {},
	"notifications.suppression.deleted":  {},
	"notifications.event_preference_set": {},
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
	if _, ok := notificationBroadcastRequestEventTypes[item.EventType]; !ok {
		// 审计/结果事件：通知事实已在原事务内完成，这里只确认消费。
		level := slog.LevelDebug
		if _, known := notificationAuditEventTypes[item.EventType]; !known {
			level = slog.LevelWarn
		}
		h.Logger.Log(ctx, level, "notification outbox event has no fan-out",
			"event_type", item.EventType, "outbox_id", item.ID)
		return nil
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
		Title:           broadcastPayloadText(payload, "title", "subject"),
		Content:         broadcastPayloadText(payload, "content", "body"),
		Link:            broadcastPayloadText(payload, "link", "url"),
		AllowReply:      broadcastPayloadBool(payload, "allowReply", "allow_reply"),
		IdempotencySeed: item.ID,
	}
	if len(command.UserIDs) == 0 {
		// 请求事件必须自带收件人；缺失是生产者契约错误，重投无意义，直接死信。
		return apperrors.NewInvalidArgument(
			"notification broadcast request outbox event has no recipients")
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

// broadcastPayloadObject 取实际承载请求字段的对象。
//
// 真实生产者可能把请求体放在 payload/request/data 子对象里；审计嵌入则直接把
// 指标平铺在顶层。两者都支持，避免只改测试夹具而线上仍然取不到收件人。
func broadcastPayloadObject(payload map[string]any) map[string]any {
	if payload == nil {
		return nil
	}
	for _, key := range []string{"payload", "request", "data"} {
		if nested, ok := payload[key].(map[string]any); ok {
			return nested
		}
	}
	return payload
}

// broadcastPayloadUserIDs 读取收件人列表，兼容生产端常见字段名。
//
// 注意 `recipients` 在审计 payload 里是**整数计数**，不是名单；只有数组
// （字符串 id 或含 userId 的对象）才视为收件人。
func broadcastPayloadUserIDs(payload map[string]any) []string {
	object := broadcastPayloadObject(payload)
	if object == nil {
		return nil
	}
	for _, key := range []string{"userIds", "user_ids", "recipientIds", "recipient_ids", "recipients"} {
		raw, ok := object[key]
		if !ok {
			continue
		}
		if ids := coerceRecipientIDs(raw); len(ids) > 0 {
			return ids
		}
	}
	return nil
}

func coerceRecipientIDs(raw any) []string {
	switch typed := raw.(type) {
	case []string:
		return compactIDs(typed)
	case []any:
		ids := make([]string, 0, len(typed))
		for _, item := range typed {
			switch value := item.(type) {
			case string:
				ids = append(ids, value)
			case map[string]any:
				for _, key := range []string{"userId", "user_id", "id"} {
					if text, ok := value[key].(string); ok {
						ids = append(ids, text)
						break
					}
				}
			}
		}
		return compactIDs(ids)
	default:
		return nil
	}
}

func compactIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func broadcastPayloadText(payload map[string]any, keys ...string) string {
	object := broadcastPayloadObject(payload)
	if object == nil {
		return ""
	}
	for _, key := range keys {
		if text, ok := object[key].(string); ok {
			if trimmed := strings.TrimSpace(text); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func broadcastPayloadBool(payload map[string]any, keys ...string) bool {
	object := broadcastPayloadObject(payload)
	if object == nil {
		return false
	}
	for _, key := range keys {
		if flag, ok := object[key].(bool); ok {
			return flag
		}
	}
	return false
}

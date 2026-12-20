package usernotifications

import (
	"context"
	"strings"

	appnotifications "github.com/guliangiam/guliangiam/internal/app/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// Contacts carries the addresses a user has on file for external channels.
type Contacts struct {
	Email    string
	Phone    string
	Bindings map[string]string
}

// ContactResolver lets the unified publisher fan out to channels without every
// caller knowing how to load a user's profile or channel bindings.
type ContactResolver interface {
	ResolveContacts(ctx context.Context, organizationID, userID string) (Contacts, error)
}

// ChannelTarget is one explicit external delivery target. Explicit targets are
// still subject to channel policy, preferences and rate limits.
type ChannelTarget struct {
	Channel   string
	Recipient string
}

// PublishCommand creates one inbox notification and enqueues the enabled
// external channels.
type PublishCommand struct {
	// 幂等键：事件驱动路径（outbox 重投）用它保证同一业务动作只产生一条通知事实。
	NotificationID string
	OrganizationID string
	UserID         string
	Category       string
	EventType      string
	Title          string
	Content        string
	Link           string
	SourceType     string
	SourceID       string
	AllowReply     bool
	ChannelTargets []ChannelTarget
}

// PublishResult reports what was written, so callers can log the fan-out
// without re-reading the inbox.
type PublishResult struct {
	Notification     NotificationDTO
	EnqueuedChannels []string
}

// Publish 委托统一发布器（DES-010 §3.2）：收件箱行、投递台账、审计在同一
// 事务内提交；渠道由 L1–L4 策略决定，本函数不做渠道判断。
func (s Service) Publish(ctx context.Context, command PublishCommand) (*PublishResult, error) {
	if command.OrganizationID == "" || command.UserID == "" {
		return nil, apperrors.NewInvalidArgument("organizationId and userId are required")
	}
	if !validCategories[command.Category] {
		return nil, apperrors.NewInvalidArgument("invalid notification category")
	}
	eventKey := strings.TrimSpace(command.EventType)
	if eventKey == "" {
		return nil, apperrors.NewInvalidArgument("eventType is required")
	}
	if s.Publisher == nil {
		return nil, apperrors.NewInternal("notification publisher is not configured")
	}

	recipient := appnotifications.Recipient{UserID: command.UserID}
	for _, target := range command.ChannelTargets {
		switch appnotifications.Channel(strings.TrimSpace(target.Channel)) {
		case appnotifications.ChannelEmail:
			recipient.Email = strings.TrimSpace(target.Recipient)
		case appnotifications.ChannelSMS:
			recipient.Phone = strings.TrimSpace(target.Recipient)
		default:
			if recipient.Bindings == nil {
				recipient.Bindings = map[string]string{}
			}
			recipient.Bindings[strings.TrimSpace(target.Channel)] = strings.TrimSpace(target.Recipient)
		}
	}

	result, err := s.Publisher.Publish(ctx, appnotifications.PublishRequest{
		EventKey:       eventKey,
		OrganizationID: command.OrganizationID,
		Recipients:     []appnotifications.Recipient{recipient},
		Source:         "application",
		SourceType:     command.SourceType,
		SourceID:       command.SourceID,
		IdempotencyKey: strings.TrimSpace(command.NotificationID),
		Title:          command.Title,
		Content:        command.Content,
		Link:           command.Link,
		AllowReply:     &command.AllowReply,
	})
	if err != nil {
		return nil, err
	}

	enqueued := make([]string, 0, len(result.Enqueued))
	inboxID := ""
	for _, item := range result.Enqueued {
		enqueued = append(enqueued, string(item.Channel))
		if item.Channel == appnotifications.ChannelInApp && item.InboxNotificationID != "" {
			inboxID = item.InboxNotificationID
		}
	}

	now := s.Clock.Now()
	var sourceID *string
	if command.SourceID != "" {
		value := command.SourceID
		sourceID = &value
	}
	dto := NotificationDTO{
		ID:         inboxID,
		Category:   command.Category,
		EventType:  eventKey,
		Title:      command.Title,
		Content:    command.Content,
		Link:       command.Link,
		SourceType: command.SourceType,
		SourceID:   sourceID,
		AllowReply: command.AllowReply,
		CreatedAt:  now,
	}
	if dto.ID == "" {
		// 站内信被策略剔除（只会发生在收件箱写入失败或事件无 inapp 渠道），
		// 此时用事件 ID 保证调用方有稳定的关联标识。
		dto.ID = result.RequestID
	}
	return &PublishResult{Notification: dto, EnqueuedChannels: enqueued}, nil
}

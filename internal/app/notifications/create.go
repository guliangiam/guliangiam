package notifications

import (
	"context"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// CreateNotificationCommand 是管理面直发命令。
//
// 兼容窗口保留显式 providerId + recipient（运维逃生口），内部统一走
// Publisher.PublishDirect：写事件事实 + 投递台账 + 审计，不再同步调用适配器。
type CreateNotificationCommand struct {
	OrganizationID string
	ProviderID     string
	Recipient      string
	// Recipients 支持一次直发多个地址；为空时使用 Recipient。
	Recipients []string
	Subject    string
	Content    string
	TemplateID string
	Variables  map[string]any
	// EventKey 是台账事件键；缺省按渠道推导（email/sms 各有规范事件）。
	EventKey string
	Actor    Actor
}

// CreateNotification 把管理面直发收敛到统一台账。
func (s Service) CreateNotification(ctx context.Context, command CreateNotificationCommand) (*NotificationDTO, error) {
	if s.Publisher == nil {
		return nil, apperrors.NewInternal("notification publisher is not configured")
	}
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(command.ProviderID) == "" {
		return nil, apperrors.NewInvalidArgument("providerId is required")
	}

	provider, err := s.UOW.NotificationProviders().GetByIDForOrganization(ctx, command.ProviderID, command.OrganizationID)
	if err != nil {
		return nil, err
	}
	// BE-B-3：调用方传入的 providerId 不得用于其他租户的凭据。
	if provider.OrganizationID != command.OrganizationID {
		return nil, apperrors.NewNotFound("notification provider not found")
	}

	channel, ok := domain.ParseChannel(provider.ProviderType)
	if !ok || !channel.IsExternal() {
		return nil, apperrors.NewInvalidArgumentf(
			"notification provider type %q is not an external channel", provider.ProviderType)
	}

	recipients := command.Recipients
	if len(recipients) == 0 && strings.TrimSpace(command.Recipient) != "" {
		recipients = []string{command.Recipient}
	}

	eventKey := strings.TrimSpace(command.EventKey)
	if eventKey == "" {
		eventKey = "notifications.broadcast.sent"
	}

	result, err := s.Publisher.PublishDirect(ctx, DirectSendRequest{
		OrganizationID: command.OrganizationID,
		EventKey:       eventKey,
		Channel:        channel,
		ProviderID:     command.ProviderID,
		Recipients:     recipients,
		Subject:        command.Subject,
		Content:        command.Content,
		Variables:      command.Variables,
		Source:         "management",
		Actor:          command.Actor,
	})
	if err != nil {
		return nil, err
	}

	dto := &NotificationDTO{
		ID:             result.EventID,
		OrganizationID: command.OrganizationID,
		EventID:        result.EventID,
		EventType:      eventKey,
		Channel:        string(channel),
		ProviderID:     command.ProviderID,
		Subject:        command.Subject,
		Content:        command.Content,
		RenderSource:   string(domain.RenderSourceLegacy),
		Status:         string(domain.DeliveryPending),
	}
	if len(result.Deliveries) > 0 {
		dto.ID = result.Deliveries[0]
	}
	return dto, nil
}

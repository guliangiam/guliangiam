package messages

import (
	"context"
	"net/mail"
	"regexp"
	"strings"

	appnotifications "github.com/guliangiam/guliangiam/internal/app/notifications"
	domainnotificationproviders "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	domainnotifications "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// Service 是 messages 传输层的端口接口。
//
// 一期收敛：邮件与短信走统一通知台账（Publisher.PublishDirect），不再同步
// 调用工厂；其余渠道（webhook/IM）仍走工厂，保证既有适配器不回归。
type Service interface {
	SendEmail(ctx context.Context, orgID, to, subject, body string, actor appnotifications.Actor) error
	SendSms(ctx context.Context, orgID, phone, code string, actor appnotifications.Actor) error
	SendNotification(ctx context.Context, orgID, providerID, title, content string, targets []string, actor appnotifications.Actor) error
}

// ProviderLookup resolves a stored notification provider through a
// tenant-scoped read. It is the first stage of the providerID → providerType
// resolution: the factory registry is keyed by type, never by row ID.
type ProviderLookup interface {
	GetByIDForOrganization(ctx context.Context, id, organizationID string) (*domainnotificationproviders.NotificationProvider, error)
}

// notificationService 是 Service 的默认实现。
type notificationService struct {
	factory   domainnotifications.NotificationFactory
	providers ProviderLookup
	// publisher 非空时邮件/短信走统一台账；为空则保留工厂直发（单测/降级）。
	publisher *appnotifications.Publisher
}

// NewService 从 domain NotificationFactory 构造 messages Service。
func NewService(factory domainnotifications.NotificationFactory) Service {
	return &notificationService{factory: factory}
}

// NewServiceWithProviderLookup 构造支持 providerID 两级解析的 Service。
func NewServiceWithProviderLookup(factory domainnotifications.NotificationFactory, providers ProviderLookup) Service {
	return &notificationService{factory: factory, providers: providers}
}

// NewServiceWithPublisher 构造走统一通知台账的 Service（生产装配使用）。
func NewServiceWithPublisher(
	factory domainnotifications.NotificationFactory,
	providers ProviderLookup,
	publisher *appnotifications.Publisher,
) Service {
	return &notificationService{factory: factory, providers: providers, publisher: publisher}
}

// phonePattern 是手机号的基本校验（E.164 风格：可选 +，6-15 位数字）。
var phonePattern = regexp.MustCompile(`^\+?[0-9]{6,15}$`)

func (s *notificationService) SendEmail(ctx context.Context, orgID, to, subject, body string, actor appnotifications.Actor) error {
	if err := validateEmailRecipient(to); err != nil {
		return err
	}
	if s.publisher != nil {
		return s.publishDirect(ctx, orgID, appnotifications.ChannelEmail, "", []string{to}, subject, body, actor)
	}
	return s.factory.SendNotification(ctx, "email", &domainnotifications.SendNotification{
		Type:      "email",
		Recipient: to,
		Subject:   subject,
		Content:   body,
	})
}

func (s *notificationService) SendSms(ctx context.Context, orgID, phone, code string, actor appnotifications.Actor) error {
	if err := validatePhoneRecipient(phone); err != nil {
		return err
	}
	if s.publisher != nil {
		// 短信正文即验证码/短通知；标题为空由渲染层补齐渠道语义。
		return s.publishDirect(ctx, orgID, appnotifications.ChannelSMS, "", []string{phone}, "", code, actor)
	}
	return s.factory.SendNotification(ctx, "sms", &domainnotifications.SendNotification{
		Type:      "sms",
		Recipient: phone,
		Content:   code,
	})
}

func (s *notificationService) SendNotification(ctx context.Context, orgID, providerID, title, content string, targets []string, actor appnotifications.Actor) error {
	providerType := "notification"
	if providerID != "" {
		resolved, err := s.resolveProviderType(ctx, orgID, providerID)
		if err != nil {
			return err
		}
		providerType = resolved
	}

	if s.publisher != nil {
		if channel, ok := domainnotifications.ParseChannel(providerType); ok && channel.IsExternal() {
			return s.publishDirect(ctx, orgID, channel, providerID, targets, title, content, actor)
		}
	}

	for _, target := range targets {
		if err := s.factory.SendNotification(ctx, providerType, &domainnotifications.SendNotification{
			Type:           "notification",
			OrganizationID: orgID,
			Recipient:      target,
			Subject:        title,
			Content:        content,
		}); err != nil {
			return err
		}
	}
	return nil
}

// publishDirect 把旁路发送收敛到统一台账：写事件事实 + 投递行 + 审计。
func (s *notificationService) publishDirect(
	ctx context.Context,
	orgID string,
	channel appnotifications.Channel,
	providerID string,
	recipients []string,
	subject, content string,
	actor appnotifications.Actor,
) error {
	if strings.TrimSpace(orgID) == "" {
		return apperrors.NewInvalidArgument("organizationId is required")
	}
	_, err := s.publisher.PublishDirect(ctx, appnotifications.DirectSendRequest{
		OrganizationID: orgID,
		Channel:        channel,
		ProviderID:     providerID,
		Recipients:     recipients,
		Subject:        subject,
		Content:        content,
		Source:         "messages",
		SourceType:     "messages",
		Actor:          actor,
	})
	return err
}

// resolveProviderType maps a provider row ID to the factory's type key.
func (s *notificationService) resolveProviderType(ctx context.Context, orgID, providerID string) (string, error) {
	if s.providers == nil {
		return "", apperrors.NewUnavailable("notification provider lookup is not configured")
	}
	provider, err := s.providers.GetByIDForOrganization(ctx, providerID, orgID)
	if err != nil {
		return "", err
	}
	if provider == nil || strings.TrimSpace(provider.ProviderType) == "" {
		return "", apperrors.NewInvalidArgument("notification provider has no providerType")
	}
	return provider.ProviderType, nil
}

func validateEmailRecipient(to string) error {
	if strings.TrimSpace(to) == "" {
		return apperrors.NewInvalidArgument("to is required")
	}
	if _, err := mail.ParseAddress(to); err != nil {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "to must be a valid email address", map[string]any{
			"field": "to", "value": to, "format": "email",
		})
	}
	return nil
}

func validatePhoneRecipient(phone string) error {
	if strings.TrimSpace(phone) == "" {
		return apperrors.NewInvalidArgument("phone is required")
	}
	if !phonePattern.MatchString(phone) {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "phone must be a valid phone number (optional +, 6-15 digits)", map[string]any{
			"field": "phone", "value": phone, "format": "optional +, 6-15 digits",
		})
	}
	return nil
}

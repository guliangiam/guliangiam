package notificationproviders

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
)

func (s Service) CreateNotificationProvider(ctx context.Context, command CreateNotificationProviderCommand) error {
	if err := validateCreateNotificationProviderCommand(command); err != nil {
		return err
	}

	provider, err := s.NewNotificationProvider(command)
	if err != nil {
		return err
	}

	return s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		if err := tx.NotificationProviders().Create(ctx, provider); err != nil {
			return err
		}

		ip, userAgent, surface, requestID, traceID := command.Actor.auditFields()
		if err := s.embedAuditEvent(
			tx, ctx,
			ip, userAgent, surface, requestID, traceID,
			provider.OrganizationID, command.Actor.ID,
			"notificationproviders.created", "notificationproviders", provider.ID,
			"notificationproviders", "notificationproviders.created",
			map[string]any{
				"name":         provider.Name,
				"providerType": provider.ProviderType,
				"isEnabled":    provider.IsEnabled,
				// 只记录凭据键名，绝不记录 secret 值。
				"secretKeys": auditSecretNames(provider.Secrets),
			},
		); err != nil {
			return err
		}
		return nil
	})
}

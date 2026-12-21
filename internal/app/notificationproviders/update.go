package notificationproviders

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type PatchNotificationProviderCommand struct {
	ID             string
	OrganizationID string
	Name           *string
	ProviderType   *string
	WebhookURL     *string
	AccessToken    *string
	Config         map[string]any
	IsEnabled      *bool
	Revision       int64
	// Actor 是审计来源证据；传输层从 requestmeta + 会话回填。
	Actor Actor
}

func (s Service) PatchNotificationProvider(ctx context.Context, command PatchNotificationProviderCommand) error {
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return err
	}
	if err := validatePatchNotificationProviderCommand(command); err != nil {
		return err
	}

	return s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		provider, err := tx.NotificationProviders().GetByIDForOrganization(ctx, command.ID, command.OrganizationID)
		if err != nil {
			return err
		}

		if command.Revision > 0 && provider.Revision != command.Revision {
			return apperrors.NewRevisionMismatch("notification provider", provider.Revision)
		}

		if command.Name != nil {
			provider.Name = *command.Name
		}
		if command.ProviderType != nil {
			provider.ProviderType = *command.ProviderType
		}
		if command.WebhookURL != nil {
			provider.WebhookURL = *command.WebhookURL
		}
		if command.AccessToken != nil {
			next := *command.AccessToken
			// The console omits a blank token; an echoed mask also means "keep".
			// An explicit empty string still clears, preserving PATCH semantics.
			if next == maskSecret(provider.AccessToken) && provider.AccessToken != "" {
				// keep the stored token
			} else {
				provider.AccessToken = next
			}
		}
		if command.Config != nil {
			// The stored config already carries the secrets read from the
			// subtable (the repository merges them), so the patch is applied to
			// that view and then re-partitioned: parameters go back to config,
			// credentials stay in Secrets.
			_, storedSecrets := domain.SplitConfig(provider.Config)
			params, submittedSecrets := domain.SplitConfig(command.Config)
			provider.Config = mergeNotificationConfig(provider.Config, params)
			provider.Secrets = patchProviderSecrets(storedSecrets, submittedSecrets)
		}
		settleProviderSecrets(provider)
		if command.IsEnabled != nil {
			provider.IsEnabled = *command.IsEnabled
		}

		provider.UpdatedAt = s.Clock.Now()
		provider.Revision++

		if err := tx.NotificationProviders().Update(ctx, provider); err != nil {
			return err
		}

		ip, userAgent, surface, requestID, traceID := command.Actor.auditFields()
		if err := s.embedAuditEvent(
			tx, ctx,
			ip, userAgent, surface, requestID, traceID,
			provider.OrganizationID, command.Actor.ID,
			"notificationproviders.updated", "notificationproviders", provider.ID,
			"notificationproviders", "notificationproviders.updated",
			map[string]any{
				"fields":     patchedProviderFields(command),
				"isEnabled":  provider.IsEnabled,
				"secretKeys": auditSecretNames(provider.Secrets),
				"revision":   provider.Revision,
			},
		); err != nil {
			return err
		}
		return nil
	})
}

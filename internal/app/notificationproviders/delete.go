package notificationproviders

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
)

// DeleteNotificationProvider 删除 Provider 并写审计。
//
// actor 是审计来源证据（actor/ip/ua/requestID/traceID）；空值只会出现在历史
// 单元测试里，真实请求必须由传输层回填。
func (s Service) DeleteNotificationProvider(ctx context.Context, organizationID, id string, actor Actor) error {
	if err := requireOrganizationID(organizationID); err != nil {
		return err
	}
	return s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// Read first so a foreign id is rejected before the delete and the
		// audit row carries the entity's real organization.
		provider, err := tx.NotificationProviders().GetByIDForOrganization(ctx, id, organizationID)
		if err != nil {
			return err
		}

		if err := tx.NotificationProviders().Delete(ctx, id, organizationID); err != nil {
			return err
		}

		ip, userAgent, surface, requestID, traceID := actor.auditFields()
		if err := s.embedAuditEvent(
			tx, ctx,
			ip, userAgent, surface, requestID, traceID,
			provider.OrganizationID, actor.ID,
			"notificationproviders.deleted", "notificationproviders", id,
			"notificationproviders", "notificationproviders.deleted",
			map[string]any{
				"name":         provider.Name,
				"providerType": provider.ProviderType,
				"secretKeys":   auditSecretNames(provider.Secrets),
			},
		); err != nil {
			return err
		}
		return nil
	})
}

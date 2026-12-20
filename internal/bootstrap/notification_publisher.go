package bootstrap

import (
	"context"
	"strings"

	appnotifications "github.com/guliangiam/guliangiam/internal/app/notifications"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
)

// notificationPublisherContacts 把既有的 ContactResolver 适配为发布端口所需的
// 类型（app 包之间不互相依赖，只有组合根知道两者是同一份数据）。
type notificationPublisherContacts struct {
	resolver appuow.UserNotificationsUoW
	users    appuow.InfraUoW
}

// ResolveContacts 优先复用 notificationContactResolver 的资料/绑定读取逻辑。
func (c notificationPublisherContacts) ResolveContacts(ctx context.Context, organizationID, userID string) (appnotifications.Contacts, error) {
	resolver := notificationContactResolver{uow: c.resolver}
	contacts, err := resolver.ResolveContacts(ctx, organizationID, userID)
	if err != nil {
		return appnotifications.Contacts{}, err
	}
	return appnotifications.Contacts{
		Email:    contacts.Email,
		Phone:    contacts.Phone,
		Bindings: contacts.Bindings,
	}, nil
}

// notificationLocaleResolver 实现 locale 链：用户资料语言 → 组织语言首项 → zh-CN。
type notificationLocaleResolver struct {
	uow appuow.InfraUoW
}

func (r notificationLocaleResolver) UserLocale(ctx context.Context, organizationID, userID string) (string, []string, error) {
	var userLocale string
	var orgLocales []string
	err := r.uow.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		if user, userErr := tx.Users().GetByIDForOrganization(ctx, userID, organizationID); userErr == nil && user != nil {
			if language, ok := user.Profile.Properties["language"].(string); ok {
				userLocale = strings.TrimSpace(language)
			}
		}
		if organization, orgErr := tx.Organizations().GetByID(ctx, organizationID); orgErr == nil && organization != nil {
			orgLocales = organization.Settings.Languages
		}
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	return userLocale, orgLocales, nil
}

// trustedNotificationLinkBase 返回受信链接基址：优先显式配置，其次站点基址。
func trustedNotificationLinkBase() string {
	for _, key := range []string{"NOTIFICATION_LINK_BASE_URL", "PUBLIC_BASE_URL", "APP_BASE_URL", "SITE_BASE_URL"} {
		if value := strings.TrimSpace(envOrEmpty(key)); value != "" {
			return strings.TrimRight(value, "/")
		}
	}
	return ""
}

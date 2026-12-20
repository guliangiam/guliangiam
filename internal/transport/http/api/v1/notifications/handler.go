package notifications

import (
	"context"

	appnotifications "github.com/guliangiam/guliangiam/internal/app/notifications"
	"github.com/guliangiam/guliangiam/internal/transport/http/presenter"
)

func (h Handler) List(ctx context.Context, request ListNotificationsRequest, actor appnotifications.Actor) (ListNotificationsResponse, error) {
	items, total, err := h.Service.ListNotifications(ctx, appnotifications.ListNotificationsQuery{
		OrganizationID: request.OrganizationID,
		Status:         request.Status,
		Channel:        request.Channel,
		EventType:      request.EventType,
		UserID:         request.UserID,
		CreatedFrom:    request.CreatedFrom,
		CreatedTo:      request.CreatedTo,
		Page:           request.Page,
		PageSize:       request.PageSize,
	})
	if err != nil {
		return ListNotificationsResponse{}, err
	}

	return presenter.NewListResponse(items, request.Page, request.PageSize, total), nil
}

// ListLegacy 只读地列出遗留 notifications 表；与 List（投递台账）并列，
// 便于旧 id/旧页面继续查阅历史记录。
func (h Handler) ListLegacy(ctx context.Context, request ListNotificationsRequest) (ListNotificationsResponse, error) {
	items, total, err := h.Service.ListLegacyNotifications(ctx, appnotifications.ListNotificationsQuery{
		OrganizationID: request.OrganizationID,
		Status:         request.Status,
		Page:           request.Page,
		PageSize:       request.PageSize,
	})
	if err != nil {
		return ListNotificationsResponse{}, err
	}

	return presenter.NewListResponse(items, request.Page, request.PageSize, total), nil
}

// ListEventCatalog 返回事件目录（渠道计划、必达与降级语义）。
//
// 管理端与 /me 共用同一份投影：目录不含租户或用户数据，
// 权限裁剪发生在路由层（管理面要求 notifications:read，/me 只要求会话）。
func (h Handler) ListEventCatalog(context.Context) (NotificationEventCatalogResponse, error) {
	return NotificationEventCatalogResponse{Items: h.Service.ListEventCatalog()}, nil
}

func (h Handler) Create(ctx context.Context, request CreateNotificationRequest, actor appnotifications.Actor) (*appnotifications.NotificationDTO, error) {
	return h.Service.CreateNotification(ctx, appnotifications.CreateNotificationCommand{
		OrganizationID: request.OrganizationID,
		ProviderID:     request.ProviderID,
		Recipient:      request.Recipient,
		Recipients:     request.Recipients,
		Subject:        request.Subject,
		Content:        request.Content,
		TemplateID:     request.TemplateID,
		EventKey:       request.EventKey,
		Variables:      request.Variables,
		Actor:          actor,
	})
}

func (h Handler) MarkRead(ctx context.Context, organizationID, id string) error {
	return h.Service.MarkNotificationRead(ctx, organizationID, id)
}

func (h Handler) MarkAllRead(ctx context.Context, organizationID string) error {
	return h.Service.MarkAllNotificationsRead(ctx, organizationID)
}

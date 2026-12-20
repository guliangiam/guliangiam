package notifications

import (
	appnotifications "github.com/guliangiam/guliangiam/internal/app/notifications"
	"github.com/guliangiam/guliangiam/internal/transport/http/presenter"
)

type NotificationResponse = appnotifications.NotificationDTO

type ListNotificationsResponse = presenter.ListResponse[*appnotifications.NotificationDTO]

// ListTemplatesResponse 是模板列表。
type ListTemplatesResponse struct {
	Items    []*appnotifications.TemplateDTO `json:"items"`
	Total    int64                           `json:"total"`
	Page     int                             `json:"page"`
	PageSize int                             `json:"pageSize"`
}

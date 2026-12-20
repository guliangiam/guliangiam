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

// NotificationEventCatalogResponse 是事件目录列表。
//
// 目录项数量固定且很小，因此不分页：多一个 page/total 只会让调用方误以为
// 需要翻页。前端一次性拿全量做下拉与渠道计划裁剪。
type NotificationEventCatalogResponse struct {
	Items []*appnotifications.EventCatalogEntryDTO `json:"items"`
}

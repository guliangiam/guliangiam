package notifications

import (
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
)

// NotificationDTO 是投递台账的管理面投影。
//
// 安全约束（DES-017 §12.3 / G-13）：收件人只返回掩码，永不返回原值；
// 变量快照可能含链接与个人信息，因此列表与详情都不返回。
type NotificationDTO struct {
	ID                string     `json:"id"`
	OrganizationID    string     `json:"organizationId"`
	EventID           string     `json:"eventId"`
	EventType         string     `json:"eventType"`
	UserID            string     `json:"userId"`
	Channel           string     `json:"channel"`
	ProviderID        string     `json:"providerId"`
	ProviderKind      string     `json:"providerKind"`
	TemplateVersionID string     `json:"templateVersionId"`
	TemplateLocale    string     `json:"templateLocale"`
	RenderSource      string     `json:"renderSource"`
	Subject           string     `json:"subject"`
	Content           string     `json:"content"`
	RecipientMasked   string     `json:"recipientMasked"`
	RecipientSet      bool       `json:"recipientSet"`
	Status            string     `json:"status"`
	Attempts          int        `json:"attempts"`
	MaxAttempts       int        `json:"maxAttempts"`
	AvailableAt       time.Time  `json:"availableAt"`
	ProviderMessageID string     `json:"providerMessageId"`
	LastErrorCode     string     `json:"lastErrorCode"`
	LastError         string     `json:"lastError"`
	DeadAt            *time.Time `json:"deadAt"`
	SentAt            *time.Time `json:"sentAt"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
	Revision          int64      `json:"revision"`
}

func toDeliveryDTO(d *domain.Delivery) *NotificationDTO {
	if d == nil {
		return nil
	}
	return &NotificationDTO{
		ID:                d.ID,
		OrganizationID:    d.OrganizationID,
		EventID:           d.EventID,
		EventType:         d.EventType,
		UserID:            d.UserID,
		Channel:           string(d.Channel),
		ProviderID:        d.ProviderID,
		ProviderKind:      d.ProviderKind,
		TemplateVersionID: d.TemplateVersionID,
		TemplateLocale:    d.TemplateLocale,
		RenderSource:      string(d.RenderSource),
		Subject:           d.Subject,
		Content:           d.Content,
		RecipientMasked:   d.RecipientMasked,
		RecipientSet:      d.RecipientMasked != "",
		Status:            string(d.Status),
		Attempts:          d.Attempts,
		MaxAttempts:       d.MaxAttempts,
		AvailableAt:       d.AvailableAt,
		ProviderMessageID: d.ProviderMessageID,
		LastErrorCode:     d.LastErrorCode,
		LastError:         d.LastError,
		DeadAt:            d.DeadAt,
		SentAt:            d.SentAt,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
		Revision:          d.Revision,
	}
}

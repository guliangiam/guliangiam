package notifications

import (
	"context"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
)

// ListNotificationsQuery 是投递台账的筛选条件。
//
// 刻意不含 keyword：旧实现对 recipient 做模糊检索，等于把收件人当搜索键，
// 既泄露 PII 又无法走索引（DES-010 §12.3）。
type ListNotificationsQuery struct {
	OrganizationID string
	Status         string
	Channel        string
	EventType      string
	UserID         string
	Page           int
	PageSize       int
}

// ListNotifications 返回投递台账（收件人已脱敏）。
func (s Service) ListNotifications(ctx context.Context, query ListNotificationsQuery) ([]*NotificationDTO, int64, error) {
	if err := requireOrganizationID(query.OrganizationID); err != nil {
		return nil, 0, err
	}
	repo, err := s.deliveries()
	if err != nil {
		return nil, 0, err
	}
	items, total, err := repo.List(ctx, domain.DeliveryQuery{
		OrganizationID: query.OrganizationID,
		Status:         query.Status,
		Channel:        query.Channel,
		EventType:      query.EventType,
		UserID:         query.UserID,
		Page:           query.Page,
		PageSize:       query.PageSize,
	})
	if err != nil {
		return nil, 0, err
	}
	dtos := make([]*NotificationDTO, 0, len(items))
	for _, item := range items {
		dtos = append(dtos, toDeliveryDTO(item))
	}
	return dtos, total, nil
}

// ListDeliveryAttempts 返回一条投递的尝试明细。
func (s Service) ListDeliveryAttempts(ctx context.Context, organizationID, deliveryID string) ([]*AttemptDTO, error) {
	if err := requireOrganizationID(organizationID); err != nil {
		return nil, err
	}
	repo, err := s.deliveries()
	if err != nil {
		return nil, err
	}
	// 先用租户显式读取确认归属，缺失与跨租户都返回 404。
	if _, err := repo.GetByID(ctx, organizationID, deliveryID); err != nil {
		return nil, err
	}
	attempts, err := repo.ListAttempts(ctx, organizationID, deliveryID)
	if err != nil {
		return nil, err
	}
	dtos := make([]*AttemptDTO, 0, len(attempts))
	for _, attempt := range attempts {
		dtos = append(dtos, toAttemptDTO(attempt))
	}
	return dtos, nil
}

// AttemptDTO 是一条投递尝试。
type AttemptDTO struct {
	ID                string `json:"id"`
	DeliveryID        string `json:"deliveryId"`
	AttemptNo         int    `json:"attemptNo"`
	ProviderID        string `json:"providerId"`
	ProviderKind      string `json:"providerKind"`
	Status            string `json:"status"`
	ErrorClass        string `json:"errorClass"`
	ProviderMessageID string `json:"providerMessageId"`
	LatencyMS         int    `json:"latencyMs"`
	CreatedAt         string `json:"createdAt"`
}

func toAttemptDTO(attempt *domain.Attempt) *AttemptDTO {
	if attempt == nil {
		return nil
	}
	return &AttemptDTO{
		ID:                attempt.ID,
		DeliveryID:        attempt.DeliveryID,
		AttemptNo:         attempt.AttemptNo,
		ProviderID:        attempt.ProviderID,
		ProviderKind:      attempt.ProviderKind,
		Status:            string(attempt.Status),
		ErrorClass:        string(attempt.ErrorClass),
		ProviderMessageID: attempt.ProviderMessageID,
		LatencyMS:         attempt.LatencyMS,
		CreatedAt:         attempt.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

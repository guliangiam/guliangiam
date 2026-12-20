package notifications

import (
	"context"
	"strings"
	"time"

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
	// CreatedFrom/CreatedTo 是 RFC3339 解析后的闭区间；nil 表示该侧不限。
	CreatedFrom *time.Time
	CreatedTo   *time.Time
	Page        int
	PageSize    int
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
		CreatedFrom:    query.CreatedFrom,
		CreatedTo:      query.CreatedTo,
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

// ListLegacyNotifications 只读地返回遗留 notifications 表中的历史记录。
//
// 存在的理由：GET /api/v1/notifications 已切到投递台账，历史页面缓存与外部集成
// 仍可能按旧 id 查阅记录；这条兼容读取让旧数据可见，而不必把台账语义倒退回
// recipient 模糊检索。
//
// 约束：
//   - keyword 恒为空：旧实现对 recipient 做模糊检索，等于把收件人当搜索键，
//     既是 PII 泄露面又无法走索引（DES-010 §12.3）。
//   - 只返回脱敏收件人（RecipientMasked）与 RecipientSet，绝不返回明文 recipient
//     或 metadata（Variable 快照可能含链接与个人信息）。
//   - RenderSource 固定 "legacy"，调用方可据此区分台账行与历史行。
func (s Service) ListLegacyNotifications(ctx context.Context, query ListNotificationsQuery) ([]*NotificationDTO, int64, error) {
	if err := requireOrganizationID(query.OrganizationID); err != nil {
		return nil, 0, err
	}
	items, total, err := s.UOW.Notifications().List(ctx, query.OrganizationID, query.Status, "", query.Page, query.PageSize)
	if err != nil {
		return nil, 0, err
	}
	dtos := make([]*NotificationDTO, 0, len(items))
	for _, item := range items {
		dtos = append(dtos, toLegacyDTO(item))
	}
	return dtos, total, nil
}

// toLegacyDTO 把遗留 notifications 行投影成管理面 DTO。
//
// 遗留表没有台账的渠道状态机与尝试计数，因此只填两表同源的字段；
// 空收件人保持空掩码（不落 redact 占位符），免得 RecipientSet 误报 true。
func toLegacyDTO(n *domain.Notification) *NotificationDTO {
	if n == nil {
		return nil
	}
	masked := ""
	if strings.TrimSpace(n.Recipient) != "" {
		masked = maskRecipient("", n.Recipient)
	}
	return &NotificationDTO{
		ID:              n.ID,
		OrganizationID:  n.OrganizationID,
		Channel:         n.Channel,
		ProviderKind:    n.ProviderKind,
		RenderSource:    string(domain.RenderSourceLegacy),
		Subject:         n.Subject,
		Content:         n.Content,
		RecipientMasked: masked,
		RecipientSet:    masked != "",
		Status:          n.Status,
		CreatedAt:       n.CreatedAt,
		UpdatedAt:       n.UpdatedAt,
	}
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

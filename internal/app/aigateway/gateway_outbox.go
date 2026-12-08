package aigateway

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// enqueueOutboxEvent 写健康/配额等旁路事件，保留 best-effort 语义。
// 用量事件必须调用 enqueueOutboxEventStrict 并传入事务绑定仓储。
func (s *GatewayService) enqueueOutboxEvent(
	ctx context.Context,
	aggregateType, aggregateID, eventType, orgID string,
	availableAt time.Time,
	payload map[string]any,
) {
	if err := s.enqueueOutboxEventStrict(ctx, s.Outbox, aggregateType, aggregateID, eventType, orgID, availableAt, payload); err != nil {
		slog.ErrorContext(ctx, "aigateway outbox event enqueue failed",
			"aggregate_type", aggregateType, "event_type", eventType,
			"error_class", string(apperrors.FromError(err).Code), "error", err)
	}
}

// enqueueOutboxEventStrict 返回 UUID/JSON/Enqueue 的全部错误，供用量事务回滚。
func (s *GatewayService) enqueueOutboxEventStrict(
	ctx context.Context,
	outbox domainoutbox.Repository,
	aggregateType, aggregateID, eventType, orgID string,
	availableAt time.Time,
	payload map[string]any,
) error {
	if outbox == nil {
		return apperrors.NewUnavailable("outbox repository not configured")
	}
	if s.UUID == nil {
		return apperrors.NewUnavailable("outbox id generator not configured")
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return apperrors.WrapInternal(err, "marshal outbox payload")
	}
	var orgPtr *string
	if orgID != "" {
		orgPtr = &orgID
	}
	id, err := s.UUID.NewString()
	if err != nil {
		return apperrors.WrapInternal(err, "generate outbox event id")
	}
	if err := outbox.Enqueue(ctx, &domainoutbox.OutboxEvent{
		ID:             id,
		OrganizationID: orgPtr,
		AggregateType:  aggregateType,
		AggregateID:    aggregateID,
		EventType:      eventType,
		EventVersion:   1,
		Payload:        payloadBytes,
		MaxAttempts:    3,
		AvailableAt:    availableAt,
	}); err != nil {
		return apperrors.WrapInternal(err, "enqueue outbox event")
	}
	return nil
}

// enqueueQuotaExceeded 是 enqueueOutboxEvent 的便捷封装——RPM / TPM 两个
// 超限路径复用同一个 payload schema。
func (s *GatewayService) enqueueQuotaExceeded(
	ctx context.Context, orgID, apiKeyID, limitType string, current int64, limit int,
) {
	s.enqueueOutboxEvent(ctx, "llm_quota", apiKeyID, "ai.quota.exceeded", orgID, s.Clock.Now(), map[string]any{
		metaOrganizationID: orgID,
		"api_key_id":       apiKeyID,
		metaQuotaScope:     "api_key",
		"quota_limit_type": limitType,
		"current_value":    current,
		"limit_value":      limit,
	})
}

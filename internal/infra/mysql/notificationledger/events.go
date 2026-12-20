package notificationledger

import (
	"context"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type eventRepo struct{ store *Store }

var _ domain.EventRepository = eventRepo{}

// CreateIfAbsent 用 ON DUPLICATE KEY UPDATE id = id 探测冲突：RowsAffected 为 0
// 表示 (organization_id, idempotency_key) 已存在，此时按同一业务键回读既有行。
func (r eventRepo) CreateIfAbsent(ctx context.Context, event *domain.Event) (*domain.Event, bool, error) {
	tag, err := r.store.db.ExecContext(ctx, queryInsertEvent,
		event.ID, event.OrganizationID, event.IdempotencyKey, event.EventType,
		event.Source, event.OccurredAt, nullableArg(event.VariablesDigest), event.CreatedAt)
	if err != nil {
		return nil, false, mapWriteError(err, "create notification event")
	}
	affected, err := tag.RowsAffected()
	if err != nil {
		return nil, false, apperrors.WrapInternal(err, "create notification event")
	}
	if affected > 0 {
		return event, true, nil
	}
	var row eventRow
	if err := r.store.db.QueryRowContext(ctx, queryGetEventByIdem,
		event.OrganizationID, event.IdempotencyKey).Scan(
		&row.ID, &row.OrganizationID, &row.IdempotencyKey, &row.EventType,
		&row.Source, &row.OccurredAt, &row.VariablesDigest, &row.CreatedAt,
	); err != nil {
		return nil, false, apperrors.WrapInternal(err, "load existing notification event")
	}
	return toEvent(row), false, nil
}

func (r eventRepo) GetByID(ctx context.Context, organizationID, id string) (*domain.Event, error) {
	var row eventRow
	err := r.store.db.QueryRowContext(ctx, queryGetEventByID, id, organizationID).Scan(
		&row.ID, &row.OrganizationID, &row.IdempotencyKey, &row.EventType,
		&row.Source, &row.OccurredAt, &row.VariablesDigest, &row.CreatedAt,
	)
	if err != nil {
		if isNoRows(err) {
			return nil, apperrors.NewNotFound("notification event not found")
		}
		return nil, apperrors.WrapInternal(err, "get notification event")
	}
	return toEvent(row), nil
}

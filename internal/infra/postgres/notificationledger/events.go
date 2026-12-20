package notificationledger

import (
	"context"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
)

type eventRepo struct{ store *Store }

var _ domain.EventRepository = eventRepo{}

func (r eventRepo) CreateIfAbsent(ctx context.Context, event *domain.Event) (*domain.Event, bool, error) {
	row, err := scanEvent(r.store.db.QueryRow(ctx, queryInsertEvent,
		event.ID, event.OrganizationID, event.IdempotencyKey, event.EventType,
		event.Source, event.OccurredAt, event.VariablesDigest, event.CreatedAt))
	if err != nil {
		if err != pgx.ErrNoRows {
			return nil, false, apperrors.WrapInternal(err, "create notification event")
		}
		existing, getErr := scanEvent(r.store.db.QueryRow(ctx, queryGetEventByIdem, event.OrganizationID, event.IdempotencyKey))
		if getErr != nil {
			return nil, false, apperrors.WrapInternal(getErr, "load existing notification event")
		}
		return toEvent(existing), false, nil
	}
	return toEvent(row), true, nil
}

func (r eventRepo) GetByID(ctx context.Context, organizationID, id string) (*domain.Event, error) {
	row, err := scanEvent(r.store.db.QueryRow(ctx, queryGetEventByID, id, organizationID))
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperrors.NewNotFound("notification event not found")
		}
		return nil, apperrors.WrapInternal(err, "get notification event")
	}
	return toEvent(row), nil
}

func scanEvent(scanner interface{ Scan(dest ...any) error }) (eventRow, error) {
	var row eventRow
	err := scanner.Scan(&row.ID, &row.OrganizationID, &row.IdempotencyKey, &row.EventType,
		&row.Source, &row.OccurredAt, &row.VariablesDigest, &row.CreatedAt)
	return row, err
}

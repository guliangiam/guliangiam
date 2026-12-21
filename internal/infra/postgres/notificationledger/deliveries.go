package notificationledger

import (
	"context"
	"encoding/json"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
)

type deliveryRepo struct{ store *Store }

var _ domain.DeliveryRepository = deliveryRepo{}

func (r deliveryRepo) Create(ctx context.Context, delivery *domain.Delivery) error {
	args, err := deliveryInsertArgs(delivery)
	if err != nil {
		return err
	}
	if _, err := r.store.db.Exec(ctx, queryInsertDelivery, args...); err != nil {
		return apperrors.WrapInternal(err, "create notification delivery")
	}
	return nil
}

func (r deliveryRepo) CreateIfAbsent(ctx context.Context, delivery *domain.Delivery) (*domain.Delivery, bool, error) {
	args, err := deliveryInsertArgs(delivery)
	if err != nil {
		return nil, false, err
	}
	row, err := scanDelivery(r.store.db.QueryRow(ctx, queryInsertDeliveryIfAbsent, args...))
	if err != nil {
		if err == pgx.ErrNoRows {
			// 幂等命中：读取既有行，调用方据此判断是否需要重复扇出。
			existing, getErr := r.getByIdempotencyKey(ctx, delivery.OrganizationID, delivery.IdempotencyKey)
			if getErr != nil {
				return nil, false, getErr
			}
			return existing, false, nil
		}
		return nil, false, apperrors.WrapInternal(err, "create notification delivery")
	}
	created, err := toDelivery(row)
	if err != nil {
		return nil, false, err
	}
	return created, true, nil
}

func (r deliveryRepo) GetByID(ctx context.Context, organizationID, id string) (*domain.Delivery, error) {
	row, err := scanDelivery(r.store.db.QueryRow(ctx, queryGetDeliveryByID, id, organizationID))
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperrors.NewNotFound("notification delivery not found")
		}
		return nil, apperrors.WrapInternal(err, "get notification delivery")
	}
	return toDeliveryWithRecipient(row)
}

func (r deliveryRepo) getByIdempotencyKey(ctx context.Context, organizationID, key string) (*domain.Delivery, error) {
	row, err := scanDelivery(r.store.db.QueryRow(ctx, queryGetDeliveryByIdem, organizationID, key))
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperrors.NewNotFound("notification delivery not found")
		}
		return nil, apperrors.WrapInternal(err, "get notification delivery by idempotency key")
	}
	return toDeliveryWithRecipient(row)
}

func (r deliveryRepo) List(ctx context.Context, query domain.DeliveryQuery) ([]*domain.Delivery, int64, error) {
	pageSize := shared.ClampPageSize(query.PageSize)
	offset := shared.PageOffset(query.Page, pageSize)

	rows, err := r.store.db.Query(ctx, queryListDeliveries,
		query.OrganizationID, query.Status, query.Channel, query.EventType, query.UserID,
		query.CreatedFrom, query.CreatedTo, pageSize, offset)
	if err != nil {
		return nil, 0, apperrors.WrapInternal(err, "list notification deliveries")
	}
	defer rows.Close()

	items := make([]*domain.Delivery, 0)
	for rows.Next() {
		row, scanErr := scanDelivery(rows)
		if scanErr != nil {
			return nil, 0, apperrors.WrapInternal(scanErr, "scan notification delivery")
		}
		// masked 列表不返回密文，因此这里刻意不调用 toDeliveryWithRecipient。
		delivery, mapErr := toDelivery(row)
		if mapErr != nil {
			return nil, 0, mapErr
		}
		items = append(items, delivery)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, 0, apperrors.WrapInternal(rowsErr, "iterate notification deliveries")
	}

	var total int64
	if err := r.store.db.QueryRow(ctx, queryCountDeliveries,
		query.OrganizationID, query.Status, query.Channel, query.EventType, query.UserID,
		query.CreatedFrom, query.CreatedTo).Scan(&total); err != nil {
		return nil, 0, apperrors.WrapInternal(err, "count notification deliveries")
	}
	return items, total, nil
}

func (r deliveryRepo) Claim(ctx context.Context, request domain.ClaimRequest) ([]*domain.Delivery, error) {
	limit := request.Limit
	if limit <= 0 {
		limit = 100
	}
	leaseSeconds := int(request.Lease.Seconds())
	if leaseSeconds <= 0 {
		leaseSeconds = 120
	}
	now := request.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	rows, err := r.store.db.Query(ctx, queryClaimDue, limit, request.Owner, leaseSeconds, now)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "claim notification deliveries")
	}
	defer rows.Close()

	items := make([]*domain.Delivery, 0, limit)
	for rows.Next() {
		row, scanErr := scanDelivery(rows)
		if scanErr != nil {
			return nil, apperrors.WrapInternal(scanErr, "scan claimed notification delivery")
		}
		delivery, mapErr := toDeliveryWithRecipient(row)
		if mapErr != nil {
			return nil, mapErr
		}
		items = append(items, delivery)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, apperrors.WrapInternal(rowsErr, "iterate claimed notification deliveries")
	}
	return items, nil
}

func (r deliveryRepo) ReclaimExpired(ctx context.Context, request domain.ClaimRequest) (int64, error) {
	limit := request.Limit
	if limit <= 0 {
		limit = 100
	}
	now := request.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	tag, err := r.store.db.Exec(ctx, queryReclaimExpired, limit, now)
	if err != nil {
		return 0, apperrors.WrapInternal(err, "reclaim expired notification leases")
	}
	return tag.RowsAffected(), nil
}

func (r deliveryRepo) MarkSent(ctx context.Context, fence domain.ClaimFence, providerMessageID string, at time.Time) (bool, error) {
	return r.fencedExec(ctx, queryMarkSent, fence, providerMessageID, at)
}

func (r deliveryRepo) MarkRetry(ctx context.Context, fence domain.ClaimFence, availableAt time.Time, class domain.ErrorClass, code, message string) (bool, error) {
	return r.fencedExec(ctx, queryMarkRetry, fence, availableAt, code, message, time.Now().UTC())
}

func (r deliveryRepo) MarkUnknown(ctx context.Context, fence domain.ClaimFence, class domain.ErrorClass, code, message string) (bool, error) {
	return r.fencedExec(ctx, queryMarkUnknown, fence, code, message, time.Now().UTC())
}

func (r deliveryRepo) MarkDead(ctx context.Context, fence domain.ClaimFence, class domain.ErrorClass, code, message string, at time.Time) (bool, error) {
	return r.fencedExec(ctx, queryMarkDead, fence, code, message, at)
}

func (r deliveryRepo) MarkSuppressed(ctx context.Context, fence domain.ClaimFence, code, message string) (bool, error) {
	return r.fencedExec(ctx, queryMarkSuppressed, fence, code, message, time.Now().UTC())
}

// fencedExec 把 "影响行数 != 1" 当作失败：租约丢失时 UPDATE 影响 0 行且不报错，
// 只看 error 会把旧持有者的确认误当成功（DES-017 §7.1）。
func (r deliveryRepo) fencedExec(ctx context.Context, query string, fence domain.ClaimFence, tail ...any) (bool, error) {
	args := make([]any, 0, 3+len(tail))
	args = append(args, fence.ID, fence.Owner, fence.Revision)
	args = append(args, tail...)
	tag, err := r.store.db.Exec(ctx, query, args...)
	if err != nil {
		return false, apperrors.WrapInternal(err, "confirm notification delivery")
	}
	return tag.RowsAffected() == 1, nil
}

func (r deliveryRepo) Requeue(ctx context.Context, organizationID, id string, availableAt time.Time, code, message string) (*domain.Delivery, error) {
	row, err := scanDelivery(r.store.db.QueryRow(ctx, queryRequeue, id, organizationID, availableAt, code, message))
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperrors.NewConflict("only dead or failed deliveries can be replayed")
		}
		return nil, apperrors.WrapInternal(err, "requeue notification delivery")
	}
	return toDeliveryWithRecipient(row)
}

func (r deliveryRepo) AddAttempt(ctx context.Context, attempt *domain.Attempt) error {
	_, err := r.store.db.Exec(ctx, queryInsertAttempt,
		attempt.ID, attempt.OrganizationID, attempt.DeliveryID, attempt.AttemptNo,
		attempt.ProviderID, attempt.ProviderKind, attempt.Status, string(attempt.ErrorClass),
		attempt.ProviderMessageID, attempt.LatencyMS, attempt.CreatedAt)
	if err != nil {
		return apperrors.WrapInternal(err, "create notification delivery attempt")
	}
	return nil
}

func (r deliveryRepo) ListAttempts(ctx context.Context, organizationID, deliveryID string) ([]*domain.Attempt, error) {
	rows, err := r.store.db.Query(ctx, queryListAttempts, organizationID, deliveryID)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "list notification delivery attempts")
	}
	defer rows.Close()

	items := make([]*domain.Attempt, 0)
	for rows.Next() {
		var row attemptRow
		if err := rows.Scan(
			&row.ID, &row.OrganizationID, &row.DeliveryID, &row.AttemptNo,
			&row.ProviderID, &row.ProviderKind, &row.Status, &row.ErrorClass,
			&row.ProviderMessageID, &row.LatencyMS, &row.CreatedAt,
		); err != nil {
			return nil, apperrors.WrapInternal(err, "scan notification delivery attempt")
		}
		items = append(items, toAttempt(row))
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, apperrors.WrapInternal(rowsErr, "iterate notification delivery attempts")
	}
	return items, nil
}

func (r deliveryRepo) CountByStatus(ctx context.Context, organizationID string) (map[domain.DeliveryStatus]int64, error) {
	rows, err := r.store.db.Query(ctx, queryCountByStatus, organizationID)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "count notification deliveries by status")
	}
	defer rows.Close()

	counts := make(map[domain.DeliveryStatus]int64)
	for rows.Next() {
		var status string
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			return nil, apperrors.WrapInternal(err, "scan notification delivery count")
		}
		counts[domain.DeliveryStatus(status)] = count
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, apperrors.WrapInternal(rowsErr, "iterate notification delivery counts")
	}
	return counts, nil
}

func (r deliveryRepo) ListStaleUnknown(ctx context.Context, updatedBefore time.Time, limit int) ([]*domain.Delivery, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.store.db.Query(ctx, queryListStaleUnknown, updatedBefore, limit)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "list stale unknown notification deliveries")
	}
	defer rows.Close()

	items := make([]*domain.Delivery, 0, limit)
	for rows.Next() {
		row, scanErr := scanDelivery(rows)
		if scanErr != nil {
			return nil, apperrors.WrapInternal(scanErr, "scan unknown notification delivery")
		}
		delivery, mapErr := toDeliveryWithRecipient(row)
		if mapErr != nil {
			return nil, mapErr
		}
		items = append(items, delivery)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, apperrors.WrapInternal(rowsErr, "iterate unknown notification deliveries")
	}
	return items, nil
}

func deliveryInsertArgs(delivery *domain.Delivery) ([]any, error) {
	sealed, err := sealRecipient(delivery.ID, delivery.Recipient)
	if err != nil {
		return nil, err
	}
	variables, err := json.Marshal(delivery.Variables)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "encode notification delivery variables")
	}
	if len(delivery.Variables) == 0 {
		variables = []byte("{}")
	}
	return []any{
		delivery.ID, delivery.OrganizationID, delivery.EventID, delivery.EventType,
		delivery.UserID, delivery.UserNotificationID, delivery.Channel,
		delivery.ProviderID, delivery.ProviderKind, delivery.BindingID,
		delivery.TemplateVersionID, delivery.TemplateLocale, delivery.RenderSource,
		delivery.Subject, delivery.Content, variables,
		sealed, delivery.RecipientMasked, delivery.IdempotencyKey, delivery.FallbackOf,
		delivery.Status, delivery.Attempts, delivery.MaxAttempts, delivery.AvailableAt,
		delivery.CreatedAt, delivery.UpdatedAt, delivery.SentAt,
	}, nil
}

func scanDelivery(scanner interface{ Scan(dest ...any) error }) (deliveryRow, error) {
	var row deliveryRow
	err := scanner.Scan(
		&row.ID, &row.OrganizationID, &row.EventID, &row.EventType,
		&row.UserID, &row.UserNotificationID, &row.Channel, &row.ProviderID,
		&row.ProviderKind, &row.BindingID, &row.TemplateVersionID, &row.TemplateLocale,
		&row.RenderSource, &row.Subject, &row.Content, &row.Variables,
		&row.RecipientEnc, &row.RecipientMasked, &row.IdempotencyKey, &row.FallbackOf,
		&row.Status, &row.Attempts, &row.MaxAttempts, &row.AvailableAt,
		&row.LockedBy, &row.LockedAt, &row.LeaseExpiresAt, &row.ProviderMessageID,
		&row.LastErrorCode, &row.LastError, &row.DeadAt, &row.SentAt,
		&row.CreatedAt, &row.UpdatedAt, &row.Revision,
	)
	return row, err
}

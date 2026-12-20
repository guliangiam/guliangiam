package notificationledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type deliveryRepo struct{ store *Store }

var _ domain.DeliveryRepository = deliveryRepo{}

func (r deliveryRepo) Create(ctx context.Context, delivery *domain.Delivery) error {
	args, err := deliveryInsertArgs(delivery)
	if err != nil {
		return err
	}
	if _, err := r.store.db.ExecContext(ctx, queryInsertDelivery, args...); err != nil {
		return mapWriteError(err, "create notification delivery")
	}
	return nil
}

// CreateIfAbsent 用 ON DUPLICATE KEY UPDATE id = id 探测冲突（MySQL 无
// ON CONFLICT DO NOTHING RETURNING）：影响 0 行即幂等命中，按业务键回读既有行，
// 调用方据此判断是否需要重复扇出。
func (r deliveryRepo) CreateIfAbsent(ctx context.Context, delivery *domain.Delivery) (*domain.Delivery, bool, error) {
	args, err := deliveryInsertArgs(delivery)
	if err != nil {
		return nil, false, err
	}
	tag, err := r.store.db.ExecContext(ctx, queryInsertDeliveryIfAbsent, args...)
	if err != nil {
		return nil, false, mapWriteError(err, "create notification delivery")
	}
	affected, err := tag.RowsAffected()
	if err != nil {
		return nil, false, apperrors.WrapInternal(err, "create notification delivery")
	}
	if affected > 0 {
		return delivery, true, nil
	}
	existing, err := r.getByIdempotencyKey(ctx, delivery.OrganizationID, delivery.IdempotencyKey)
	if err != nil {
		return nil, false, err
	}
	return existing, false, nil
}

func (r deliveryRepo) GetByID(ctx context.Context, organizationID, id string) (*domain.Delivery, error) {
	row, err := scanDelivery(r.store.db.QueryRowContext(ctx, queryGetDeliveryByID, id, organizationID))
	if err != nil {
		if isNoRows(err) {
			return nil, apperrors.NewNotFound("notification delivery not found")
		}
		return nil, apperrors.WrapInternal(err, "get notification delivery")
	}
	return toDeliveryWithRecipient(row)
}

func (r deliveryRepo) getByIdempotencyKey(ctx context.Context, organizationID, key string) (*domain.Delivery, error) {
	row, err := scanDelivery(r.store.db.QueryRowContext(ctx, queryGetDeliveryByIdem, organizationID, key))
	if err != nil {
		if isNoRows(err) {
			return nil, apperrors.NewNotFound("notification delivery not found")
		}
		return nil, apperrors.WrapInternal(err, "get notification delivery by idempotency key")
	}
	return toDeliveryWithRecipient(row)
}

// List 使用 masked 列：管理面列表永远不解密收件人。
func (r deliveryRepo) List(ctx context.Context, query domain.DeliveryQuery) ([]*domain.Delivery, int64, error) {
	pageSize := mysqlshared.ClampPageSize(query.PageSize)
	offset := mysqlshared.PageOffset(query.Page, pageSize)

	rows, err := r.store.db.QueryContext(ctx, queryListDeliveries,
		query.OrganizationID,
		query.Status, query.Status,
		query.Channel, query.Channel,
		query.EventType, query.EventType,
		query.UserID, query.UserID,
		query.CreatedFrom, query.CreatedFrom,
		query.CreatedTo, query.CreatedTo,
		pageSize, offset)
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
	if err := r.store.db.QueryRowContext(ctx, queryCountDeliveries,
		query.OrganizationID,
		query.Status, query.Status,
		query.Channel, query.Channel,
		query.EventType, query.EventType,
		query.UserID, query.UserID,
		query.CreatedFrom, query.CreatedFrom,
		query.CreatedTo, query.CreatedTo).Scan(&total); err != nil {
		return nil, 0, apperrors.WrapInternal(err, "count notification deliveries")
	}
	return items, total, nil
}

// Claim 领取到期的 pending/retry_wait 行。
//
// MySQL 不支持 PostgreSQL 的 `UPDATE ... FROM picked`，也没有可在同一条 UPDATE
// 里安全使用的 SKIP LOCKED 子查询，因此拆成事务内三步：
//
//	① SELECT id ... FOR UPDATE SKIP LOCKED（按 available_at, created_at 锁定本轮候选）
//	② UPDATE ... SET status='processing', 租约列（租约到期时间由 Go 侧算好传入）
//	③ 按 id 回读完整行（含密文列）并解密收件人
//
// 要求调用方在事务内执行本方法：锁只在事务结束前有效，生产路径由
// internal/bootstrap/system_tx_runner.go 的 systemTxRunner 保证。
func (r deliveryRepo) Claim(ctx context.Context, request domain.ClaimRequest) ([]*domain.Delivery, error) {
	limit := request.Limit
	if limit <= 0 {
		limit = 100
	}
	lease := request.Lease
	if lease <= 0 {
		lease = 120 * time.Second
	}
	now := request.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	leaseExpiresAt := now.Add(lease)

	idRows, err := r.store.db.QueryContext(ctx, queryClaimDueIDs, now, limit)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "claim notification deliveries")
	}
	ids := make([]string, 0, limit)
	for idRows.Next() {
		var id string
		if scanErr := idRows.Scan(&id); scanErr != nil {
			idRows.Close()
			return nil, apperrors.WrapInternal(scanErr, "scan claimable notification delivery")
		}
		ids = append(ids, id)
	}
	if rowsErr := idRows.Err(); rowsErr != nil {
		idRows.Close()
		return nil, apperrors.WrapInternal(rowsErr, "iterate claimable notification deliveries")
	}
	if closeErr := idRows.Close(); closeErr != nil {
		return nil, apperrors.WrapInternal(closeErr, "close claimable notification deliveries")
	}
	if len(ids) == 0 {
		return []*domain.Delivery{}, nil
	}

	updateArgs := make([]any, 0, 4+len(ids))
	updateArgs = append(updateArgs, request.Owner, now, leaseExpiresAt, now)
	for _, id := range ids {
		updateArgs = append(updateArgs, id)
	}
	if _, err := r.store.db.ExecContext(ctx,
		queryMarkClaimed+placeholders(len(ids))+")", updateArgs...); err != nil {
		return nil, apperrors.WrapInternal(err, "claim notification deliveries")
	}

	readArgs := make([]any, 0, len(ids))
	for _, id := range ids {
		readArgs = append(readArgs, id)
	}
	rows, err := r.store.db.QueryContext(ctx,
		queryGetDeliveriesByIDsPrefix+placeholders(len(ids))+")", readArgs...)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "read claimed notification deliveries")
	}
	defer rows.Close()

	byID := make(map[string]*domain.Delivery, len(ids))
	for rows.Next() {
		row, scanErr := scanDelivery(rows)
		if scanErr != nil {
			return nil, apperrors.WrapInternal(scanErr, "scan claimed notification delivery")
		}
		delivery, mapErr := toDeliveryWithRecipient(row)
		if mapErr != nil {
			return nil, mapErr
		}
		byID[row.ID] = delivery
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, apperrors.WrapInternal(rowsErr, "iterate claimed notification deliveries")
	}

	items := make([]*domain.Delivery, 0, len(ids))
	for _, id := range ids {
		if delivery, ok := byID[id]; ok {
			items = append(items, delivery)
		}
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
	tag, err := r.store.db.ExecContext(ctx, queryReclaimExpired, now, now, now, limit)
	if err != nil {
		return 0, apperrors.WrapInternal(err, "reclaim expired notification leases")
	}
	affected, err := tag.RowsAffected()
	if err != nil {
		return 0, apperrors.WrapInternal(err, "reclaim expired notification leases")
	}
	return affected, nil
}

func (r deliveryRepo) MarkSent(ctx context.Context, fence domain.ClaimFence, providerMessageID string, at time.Time) (bool, error) {
	return r.fencedExec(ctx, queryMarkSent,
		at, nullableArg(providerMessageID), at,
		fence.ID, fence.Owner, fence.Revision)
}

func (r deliveryRepo) MarkRetry(ctx context.Context, fence domain.ClaimFence, availableAt time.Time, class domain.ErrorClass, code, message string) (bool, error) {
	return r.fencedExec(ctx, queryMarkRetry,
		availableAt, nullableArg(code), nullableArg(message), time.Now().UTC(),
		fence.ID, fence.Owner, fence.Revision)
}

func (r deliveryRepo) MarkUnknown(ctx context.Context, fence domain.ClaimFence, class domain.ErrorClass, code, message string) (bool, error) {
	return r.fencedExec(ctx, queryMarkUnknown,
		nullableArg(code), nullableArg(message), time.Now().UTC(),
		fence.ID, fence.Owner, fence.Revision)
}

func (r deliveryRepo) MarkDead(ctx context.Context, fence domain.ClaimFence, class domain.ErrorClass, code, message string, at time.Time) (bool, error) {
	return r.fencedExec(ctx, queryMarkDead,
		at, nullableArg(code), nullableArg(message), at,
		fence.ID, fence.Owner, fence.Revision)
}

func (r deliveryRepo) MarkSuppressed(ctx context.Context, fence domain.ClaimFence, code, message string) (bool, error) {
	return r.fencedExec(ctx, queryMarkSuppressed,
		nullableArg(code), nullableArg(message), time.Now().UTC(),
		fence.ID, fence.Owner, fence.Revision)
}

// fencedExec 把 "影响行数 != 1" 当作失败：租约丢失时 UPDATE 影响 0 行且不报错，
// 只看 error 会把旧持有者的确认误当成功（DES-010 §7.1）。args 按 SQL 占位符
// 顺序传入，末尾三个固定是 fence 的 id/owner/revision。
func (r deliveryRepo) fencedExec(ctx context.Context, query string, args ...any) (bool, error) {
	tag, err := r.store.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, apperrors.WrapInternal(err, "confirm notification delivery")
	}
	affected, err := tag.RowsAffected()
	if err != nil {
		return false, apperrors.WrapInternal(err, "confirm notification delivery")
	}
	return affected == 1, nil
}

// Requeue 把 dead/failed 行重置为 pending 并归还重试预算，保留幂等键。
// MySQL 无 RETURNING：影响 0 行即状态不允许重放，直接返回 conflict。
func (r deliveryRepo) Requeue(ctx context.Context, organizationID, id string, availableAt time.Time, code, message string) (*domain.Delivery, error) {
	tag, err := r.store.db.ExecContext(ctx, queryRequeue,
		availableAt, nullableArg(code), nullableArg(message), availableAt,
		id, organizationID)
	if err != nil {
		return nil, mapWriteError(err, "requeue notification delivery")
	}
	affected, err := tag.RowsAffected()
	if err != nil {
		return nil, apperrors.WrapInternal(err, "requeue notification delivery")
	}
	if affected == 0 {
		return nil, apperrors.NewConflict("only dead or failed deliveries can be replayed")
	}
	row, err := scanDelivery(r.store.db.QueryRowContext(ctx, queryGetDeliveryByID, id, organizationID))
	if err != nil {
		if isNoRows(err) {
			return nil, apperrors.NewNotFound("notification delivery not found")
		}
		return nil, apperrors.WrapInternal(err, "requeue notification delivery")
	}
	return toDeliveryWithRecipient(row)
}

func (r deliveryRepo) AddAttempt(ctx context.Context, attempt *domain.Attempt) error {
	_, err := r.store.db.ExecContext(ctx, queryInsertAttempt,
		attempt.ID, attempt.OrganizationID, attempt.DeliveryID, attempt.AttemptNo,
		nullableArg(attempt.ProviderID), nullableArg(attempt.ProviderKind),
		string(attempt.Status), nullableArg(string(attempt.ErrorClass)),
		nullableArg(attempt.ProviderMessageID), attempt.LatencyMS, attempt.CreatedAt)
	if err != nil {
		return mapWriteError(err, "create notification delivery attempt")
	}
	return nil
}

func (r deliveryRepo) ListAttempts(ctx context.Context, organizationID, deliveryID string) ([]*domain.Attempt, error) {
	rows, err := r.store.db.QueryContext(ctx, queryListAttempts, organizationID, deliveryID)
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
	rows, err := r.store.db.QueryContext(ctx, queryCountByStatus, organizationID, organizationID)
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

// ListStaleUnknown 供对账作业读取结果未知的投递，必须带收件人（重试需要明文）。
func (r deliveryRepo) ListStaleUnknown(ctx context.Context, updatedBefore time.Time, limit int) ([]*domain.Delivery, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.store.db.QueryContext(ctx, queryListStaleUnknown, updatedBefore, limit)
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
		nullableArg(delivery.UserID), nullableArg(delivery.UserNotificationID), string(delivery.Channel),
		nullableArg(delivery.ProviderID), nullableArg(delivery.ProviderKind), nullableArg(delivery.BindingID),
		nullableArg(delivery.TemplateVersionID), nullableArg(delivery.TemplateLocale), string(delivery.RenderSource),
		nullableArg(delivery.Subject), delivery.Content, variables,
		sealed, delivery.RecipientMasked, delivery.IdempotencyKey, nullableArg(delivery.FallbackOf),
		string(delivery.Status), delivery.Attempts, delivery.MaxAttempts, delivery.AvailableAt,
		delivery.CreatedAt, delivery.UpdatedAt,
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

// placeholders 生成 n 个逗号分隔的 `?`，用于 IN (...) 列表。
func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat("?,", n-1) + "?"
}

func isNoRows(err error) bool { return err == sql.ErrNoRows }

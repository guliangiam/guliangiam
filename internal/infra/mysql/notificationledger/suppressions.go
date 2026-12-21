package notificationledger

import (
	"context"
	"database/sql"
	"errors"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	suppressionColumns = `
id, COALESCE(organization_id, ''), scope_organization_id, channel,
recipient_hash, reason, source, expires_at, created_at, updated_at, revision`

	// queryIsSuppressed: organization_id(1)、channel(2)、recipient_hash(3)、now(4)。
	// 返回最严格的一条生效原因（user_optout 可被必达跳过，渠道反馈不可）。
	queryIsSuppressed = `
SELECT reason FROM notification_suppressions
WHERE (organization_id IS NULL OR organization_id = ?)
  AND channel = ? AND recipient_hash = ?
  AND (expires_at IS NULL OR expires_at > ?)
ORDER BY CASE reason
    WHEN 'admin_block' THEN 0
    WHEN 'complaint' THEN 1
    WHEN 'bounce' THEN 2
    WHEN 'provider_unsubscribe' THEN 3
    WHEN 'user_optout' THEN 4
    ELSE 5 END,
  updated_at DESC
LIMIT 1`

	// queryUpsertSuppression 占位符：10（revision 常量 1）；冲突键是
	// (scope_organization_id, channel, recipient_hash, reason)。
	queryUpsertSuppression = `
INSERT INTO notification_suppressions
    (id, organization_id, scope_organization_id, channel, recipient_hash, reason, source,
     expires_at, created_at, updated_at, revision)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
ON DUPLICATE KEY UPDATE
    source = VALUES(source),
    expires_at = VALUES(expires_at),
    revision = revision + 1,
    updated_at = VALUES(updated_at)`

	// queryListSuppressions: organization_id(1)、channel(2,3)
	queryListSuppressions = `SELECT ` + suppressionColumns + `
FROM notification_suppressions
WHERE organization_id = ?
  AND (? = '' OR channel = ?)
ORDER BY created_at DESC`

	// queryDeleteSuppression: id(1)、organization_id(2)
	queryDeleteSuppression = `
DELETE FROM notification_suppressions
WHERE id = ? AND organization_id = ?`

	// queryListEventPreferences: organization_id(1)、user_id(2)
	queryListEventPreferences = `
SELECT id, organization_id, user_id, event_type, channel, enabled, created_at, updated_at, revision
FROM notification_event_preferences
WHERE organization_id = ? AND user_id = ?
ORDER BY event_type, channel`

	// queryUpsertEventPreference 占位符：8（revision 常量 1）；冲突键是
	// (user_id, event_type, channel)。
	queryUpsertEventPreference = `
INSERT INTO notification_event_preferences
    (id, organization_id, user_id, event_type, channel, enabled, created_at, updated_at, revision)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1)
ON DUPLICATE KEY UPDATE
    enabled = VALUES(enabled),
    revision = revision + 1,
    updated_at = VALUES(updated_at)`
)

type suppressionRepo struct{ store *Store }

var _ domain.SuppressionRepository = suppressionRepo{}

func (r suppressionRepo) IsSuppressed(ctx context.Context, organizationID string, channel domain.Channel, recipientHash string, now time.Time) (domain.SuppressionReason, bool, error) {
	var reason string
	err := r.store.db.QueryRowContext(ctx, queryIsSuppressed,
		organizationID, string(channel), recipientHash, now).Scan(&reason)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return "", false, apperrors.WrapInternal(err, "check notification suppression")
	}
	return domain.SuppressionReason(reason), true, nil
}

func (r suppressionRepo) Upsert(ctx context.Context, suppression *domain.Suppression) error {
	now := suppression.UpdatedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, err := r.store.db.ExecContext(ctx, queryUpsertSuppression,
		suppression.ID, nullableArg(suppression.OrganizationID),
		scopeOrganizationID(suppression.OrganizationID),
		string(suppression.Channel), suppression.RecipientHash,
		string(suppression.Reason), suppression.Source, suppression.ExpiresAt, now, now)
	if err != nil {
		return mapWriteError(err, "upsert notification suppression")
	}
	return nil
}

func (r suppressionRepo) List(ctx context.Context, organizationID string, channel string) ([]*domain.Suppression, error) {
	rows, err := r.store.db.QueryContext(ctx, queryListSuppressions, organizationID, channel, channel)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "list notification suppressions")
	}
	defer rows.Close()

	items := make([]*domain.Suppression, 0)
	for rows.Next() {
		var row suppressionRow
		if err := rows.Scan(&row.ID, &row.OrganizationID, &row.ScopeOrganizationID, &row.Channel,
			&row.RecipientHash, &row.Reason, &row.Source, &row.ExpiresAt,
			&row.CreatedAt, &row.UpdatedAt, &row.Revision); err != nil {
			return nil, apperrors.WrapInternal(err, "scan notification suppression")
		}
		items = append(items, toSuppression(row))
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, apperrors.WrapInternal(rowsErr, "iterate notification suppressions")
	}
	return items, nil
}

func (r suppressionRepo) Delete(ctx context.Context, organizationID, id string) error {
	tag, err := r.store.db.ExecContext(ctx, queryDeleteSuppression, id, organizationID)
	if err != nil {
		return mapWriteError(err, "delete notification suppression")
	}
	affected, err := tag.RowsAffected()
	if err != nil {
		return apperrors.WrapInternal(err, "delete notification suppression")
	}
	if affected == 0 {
		return apperrors.NewNotFound("notification suppression not found")
	}
	return nil
}

type eventPreferenceRepo struct{ store *Store }

var _ domain.EventPreferenceRepository = eventPreferenceRepo{}

func (r eventPreferenceRepo) ListForUser(ctx context.Context, organizationID, userID string) ([]*domain.EventPreference, error) {
	rows, err := r.store.db.QueryContext(ctx, queryListEventPreferences, organizationID, userID)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "list notification event preferences")
	}
	defer rows.Close()

	items := make([]*domain.EventPreference, 0)
	for rows.Next() {
		var row eventPreferenceRow
		if err := rows.Scan(&row.ID, &row.OrganizationID, &row.UserID, &row.EventType, &row.Channel,
			&row.Enabled, &row.CreatedAt, &row.UpdatedAt, &row.Revision); err != nil {
			return nil, apperrors.WrapInternal(err, "scan notification event preference")
		}
		items = append(items, toEventPreference(row))
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, apperrors.WrapInternal(rowsErr, "iterate notification event preferences")
	}
	return items, nil
}

func (r eventPreferenceRepo) UpsertMany(ctx context.Context, organizationID, userID string, preferences []*domain.EventPreference) error {
	now := time.Now().UTC()
	for _, preference := range preferences {
		if _, err := r.store.db.ExecContext(ctx, queryUpsertEventPreference,
			preference.ID, organizationID, userID, preference.EventType,
			string(preference.Channel), preference.Enabled, now, now); err != nil {
			return mapWriteError(err, "upsert notification event preference")
		}
	}
	return nil
}

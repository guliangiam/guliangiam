package notificationledger

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	suppressionColumns = `
id, COALESCE(organization_id::text, ''), scope_organization_id::text, channel,
recipient_hash, reason, source, expires_at, created_at, updated_at, revision`

	// queryIsSuppressed 返回最严格的一条生效抑制原因：同一收件地址可能同时
	// 有 user_optout 与渠道反馈，必须优先返回不可被必达跳过的原因。
	queryIsSuppressed = `
SELECT reason FROM guliangiam.notification_suppressions
WHERE (organization_id IS NULL OR organization_id = guliangiam.resolve_org_id($1))
  AND channel = $2 AND recipient_hash = $3
  AND (expires_at IS NULL OR expires_at > $4)
ORDER BY CASE reason
    WHEN 'admin_block' THEN 0
    WHEN 'complaint' THEN 1
    WHEN 'bounce' THEN 2
    WHEN 'provider_unsubscribe' THEN 3
    WHEN 'user_optout' THEN 4
    ELSE 5 END,
  updated_at DESC
LIMIT 1`

	queryUpsertSuppression = `
INSERT INTO guliangiam.notification_suppressions
    (id, organization_id, scope_organization_id, channel, recipient_hash, reason, source,
     expires_at, created_at, updated_at, revision)
VALUES ($1, NULLIF($2, '')::uuid,
        COALESCE(NULLIF($2, '')::uuid, '00000000-0000-0000-0000-000000000000'::uuid),
        $3, $4, $5, $6, $7, $8, $8, 1)
ON CONFLICT (scope_organization_id, channel, recipient_hash, reason) DO UPDATE
SET source = EXCLUDED.source,
    expires_at = EXCLUDED.expires_at,
    revision = guliangiam.notification_suppressions.revision + 1,
    updated_at = EXCLUDED.updated_at`

	queryListSuppressions = `SELECT ` + suppressionColumns + `
FROM guliangiam.notification_suppressions
WHERE organization_id = guliangiam.resolve_org_id($1)
  AND ($2 = '' OR channel = $2)
ORDER BY created_at DESC`

	queryDeleteSuppression = `
DELETE FROM guliangiam.notification_suppressions
WHERE id = $1 AND organization_id = guliangiam.resolve_org_id($2)`

	queryListEventPreferences = `
SELECT id, organization_id, user_id, event_type, channel, enabled, created_at, updated_at, revision
FROM guliangiam.notification_event_preferences
WHERE organization_id = guliangiam.resolve_org_id($1) AND user_id = $2::uuid
ORDER BY event_type, channel`

	queryUpsertEventPreference = `
INSERT INTO guliangiam.notification_event_preferences
    (id, organization_id, user_id, event_type, channel, enabled, created_at, updated_at, revision)
VALUES ($1, $2::uuid, $3::uuid, $4, $5, $6, $7, $7, 1)
ON CONFLICT (user_id, event_type, channel) DO UPDATE
SET enabled = EXCLUDED.enabled,
    revision = guliangiam.notification_event_preferences.revision + 1,
    updated_at = EXCLUDED.updated_at`
)

type suppressionRepo struct{ store *Store }

var _ domain.SuppressionRepository = suppressionRepo{}

func (r suppressionRepo) IsSuppressed(ctx context.Context, organizationID string, channel domain.Channel, recipientHash string, now time.Time) (domain.SuppressionReason, bool, error) {
	var reason string
	err := r.store.db.QueryRow(ctx, queryIsSuppressed, organizationID, channel, recipientHash, now).Scan(&reason)
	if err != nil {
		if err == pgx.ErrNoRows {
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
	_, err := r.store.db.Exec(ctx, queryUpsertSuppression,
		suppression.ID, suppression.OrganizationID, suppression.Channel, suppression.RecipientHash,
		suppression.Reason, suppression.Source, suppression.ExpiresAt, now)
	if err != nil {
		return mapWriteError(err, "upsert notification suppression")
	}
	return nil
}

func (r suppressionRepo) List(ctx context.Context, organizationID string, channel string) ([]*domain.Suppression, error) {
	rows, err := r.store.db.Query(ctx, queryListSuppressions, organizationID, channel)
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
	tag, err := r.store.db.Exec(ctx, queryDeleteSuppression, id, organizationID)
	if err != nil {
		return mapWriteError(err, "delete notification suppression")
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewNotFound("notification suppression not found")
	}
	return nil
}

type eventPreferenceRepo struct{ store *Store }

var _ domain.EventPreferenceRepository = eventPreferenceRepo{}

func (r eventPreferenceRepo) ListForUser(ctx context.Context, organizationID, userID string) ([]*domain.EventPreference, error) {
	rows, err := r.store.db.Query(ctx, queryListEventPreferences, organizationID, userID)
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
		if _, err := r.store.db.Exec(ctx, queryUpsertEventPreference,
			preference.ID, organizationID, userID, preference.EventType, preference.Channel,
			preference.Enabled, now); err != nil {
			return mapWriteError(err, "upsert notification event preference")
		}
	}
	return nil
}

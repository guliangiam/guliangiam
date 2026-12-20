package notificationledger

import (
	"context"
	"strings"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
)

const (
	policyColumns = `
id, organization_id, event_type, is_enabled, mandatory_escalate, fallback_eligible,
created_at, updated_at, revision`

	queryListPolicies = `SELECT ` + policyColumns + `
FROM guliangiam.notification_channel_policies
WHERE organization_id = guliangiam.resolve_org_id($1)
ORDER BY event_type ASC`

	queryListPolicyItems = `
SELECT id, policy_id, organization_id, channel, position, priority, weight,
       COALESCE(provider_group, ''), created_at, updated_at, revision
FROM guliangiam.notification_channel_policy_items
WHERE organization_id = guliangiam.resolve_org_id($1)
  AND policy_id = ANY($2::uuid[])
ORDER BY policy_id, position ASC`

	queryGetPolicy = `SELECT ` + policyColumns + `
FROM guliangiam.notification_channel_policies
WHERE organization_id = guliangiam.resolve_org_id($1) AND event_type = $2`

	queryUpsertPolicy = `
INSERT INTO guliangiam.notification_channel_policies
    (id, organization_id, event_type, is_enabled, mandatory_escalate, fallback_eligible,
     created_at, updated_at, revision)
VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $7, 1)
ON CONFLICT (organization_id, event_type) DO UPDATE
SET is_enabled = EXCLUDED.is_enabled,
    mandatory_escalate = EXCLUDED.mandatory_escalate,
    fallback_eligible = EXCLUDED.fallback_eligible,
    revision = guliangiam.notification_channel_policies.revision + 1,
    updated_at = EXCLUDED.updated_at
RETURNING id, revision`

	queryDeletePolicyItems = `
DELETE FROM guliangiam.notification_channel_policy_items
WHERE policy_id = $1::uuid AND organization_id = guliangiam.resolve_org_id($2)`

	queryInsertPolicyItem = `
INSERT INTO guliangiam.notification_channel_policy_items
    (id, policy_id, organization_id, channel, position, priority, weight, provider_group,
     created_at, updated_at, revision)
VALUES ($1, $2::uuid, $3::uuid, $4, $5, $6, $7, NULLIF($8, ''), $9, $9, 1)`

	queryDeletePolicy = `
DELETE FROM guliangiam.notification_channel_policies
WHERE organization_id = guliangiam.resolve_org_id($1) AND event_type = $2`
)

type policyRepo struct{ store *Store }

var _ domain.PolicyRepository = policyRepo{}

func (r policyRepo) List(ctx context.Context, organizationID string) ([]*domain.ChannelPolicy, error) {
	rows, err := r.store.db.Query(ctx, queryListPolicies, organizationID)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "list notification channel policies")
	}
	defer rows.Close()

	policies := make([]policyRow, 0)
	ids := make([]string, 0)
	for rows.Next() {
		row, scanErr := scanPolicy(rows)
		if scanErr != nil {
			return nil, apperrors.WrapInternal(scanErr, "scan notification channel policy")
		}
		policies = append(policies, row)
		ids = append(ids, row.ID)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, apperrors.WrapInternal(rowsErr, "iterate notification channel policies")
	}

	items, err := r.itemsByPolicy(ctx, organizationID, ids)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.ChannelPolicy, 0, len(policies))
	for _, row := range policies {
		out = append(out, toPolicy(row, items[row.ID]))
	}
	return out, nil
}

func (r policyRepo) itemsByPolicy(ctx context.Context, organizationID string, policyIDs []string) (map[string][]policyItemRow, error) {
	result := make(map[string][]policyItemRow, len(policyIDs))
	if len(policyIDs) == 0 {
		return result, nil
	}
	rows, err := r.store.db.Query(ctx, queryListPolicyItems, organizationID, policyIDs)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "list notification channel policy items")
	}
	defer rows.Close()
	for rows.Next() {
		var row policyItemRow
		if err := rows.Scan(&row.ID, &row.PolicyID, &row.OrganizationID, &row.Channel,
			&row.Position, &row.Priority, &row.Weight, &row.ProviderGroup,
			&row.CreatedAt, &row.UpdatedAt, &row.Revision); err != nil {
			return nil, apperrors.WrapInternal(err, "scan notification channel policy item")
		}
		result[row.PolicyID] = append(result[row.PolicyID], row)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, apperrors.WrapInternal(rowsErr, "iterate notification channel policy items")
	}
	return result, nil
}

func (r policyRepo) GetByEvent(ctx context.Context, organizationID, eventType string) (*domain.ChannelPolicy, error) {
	row, err := scanPolicy(r.store.db.QueryRow(ctx, queryGetPolicy, organizationID, eventType))
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, apperrors.WrapInternal(err, "get notification channel policy")
	}
	items, err := r.itemsByPolicy(ctx, organizationID, []string{row.ID})
	if err != nil {
		return nil, err
	}
	return toPolicy(row, items[row.ID]), nil
}

// Resolve 实现「精确 → 分类星号 → 全局星号」的收窄顺序；未配置返回 nil。
func (r policyRepo) Resolve(ctx context.Context, organizationID, eventType string) (*domain.ChannelPolicy, error) {
	candidates := []string{eventType}
	if category, _, ok := strings.Cut(eventType, "."); ok {
		candidates = append(candidates, category+".*")
	}
	if eventType != "*" {
		candidates = append(candidates, "*")
	}
	for _, key := range candidates {
		policy, err := r.GetByEvent(ctx, organizationID, key)
		if err != nil {
			return nil, err
		}
		if policy != nil && policy.Enabled {
			return policy, nil
		}
	}
	return nil, nil
}

func (r policyRepo) Upsert(ctx context.Context, policy *domain.ChannelPolicy) error {
	now := policy.UpdatedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var policyID string
	var revision int64
	if err := r.store.db.QueryRow(ctx, queryUpsertPolicy,
		policy.ID, policy.OrganizationID, policy.EventType, policy.Enabled,
		policy.MandatoryEscalate, policy.FallbackEligible, now).Scan(&policyID, &revision); err != nil {
		return mapWriteError(err, "upsert notification channel policy")
	}
	policy.ID = policyID
	policy.Revision = revision

	if _, err := r.store.db.Exec(ctx, queryDeletePolicyItems, policyID, policy.OrganizationID); err != nil {
		return mapWriteError(err, "replace notification channel policy items")
	}
	for i := range policy.Items {
		item := policy.Items[i]
		if _, err := r.store.db.Exec(ctx, queryInsertPolicyItem,
			item.ID, policyID, policy.OrganizationID, item.Channel, item.Position,
			item.Priority, item.Weight, item.ProviderGroup, now); err != nil {
			return mapWriteError(err, "insert notification channel policy item")
		}
		policy.Items[i].PolicyID = policyID
		policy.Items[i].OrganizationID = policy.OrganizationID
	}
	return nil
}

func (r policyRepo) Delete(ctx context.Context, organizationID, eventType string) error {
	tag, err := r.store.db.Exec(ctx, queryDeletePolicy, organizationID, eventType)
	if err != nil {
		return mapWriteError(err, "delete notification channel policy")
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewNotFound("notification channel policy not found")
	}
	return nil
}

func scanPolicy(scanner interface{ Scan(dest ...any) error }) (policyRow, error) {
	var row policyRow
	err := scanner.Scan(&row.ID, &row.OrganizationID, &row.EventType, &row.IsEnabled,
		&row.MandatoryEscalate, &row.FallbackEligible, &row.CreatedAt, &row.UpdatedAt, &row.Revision)
	return row, err
}

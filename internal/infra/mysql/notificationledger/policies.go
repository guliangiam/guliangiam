package notificationledger

import (
	"context"
	"strings"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	policyColumns = `
id, organization_id, event_type, is_enabled, mandatory_escalate, fallback_eligible,
created_at, updated_at, revision`

	// queryListPolicies: organization_id(1)
	queryListPolicies = `SELECT ` + policyColumns + `
FROM notification_channel_policies
WHERE organization_id = ?
ORDER BY event_type ASC`

	// queryListPolicyItemsPrefix: organization_id(1) + policy_id IN (...)
	queryListPolicyItemsPrefix = `
SELECT id, policy_id, organization_id, channel, position, priority, weight,
       COALESCE(provider_group, ''), created_at, updated_at, revision
FROM notification_channel_policy_items
WHERE organization_id = ? AND policy_id IN (`

	queryListPolicyItemsSuffix = `)
ORDER BY policy_id, position ASC`

	// queryGetPolicy: organization_id(1), event_type(2)
	queryGetPolicy = `SELECT ` + policyColumns + `
FROM notification_channel_policies
WHERE organization_id = ? AND event_type = ?`

	// queryUpsertPolicy 占位符：8（revision 常量 1）。
	// ON DUPLICATE KEY UPDATE 命中 (organization_id, event_type) 时保留原 id。
	queryUpsertPolicy = `
INSERT INTO notification_channel_policies
    (id, organization_id, event_type, is_enabled, mandatory_escalate, fallback_eligible,
     created_at, updated_at, revision)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1)
ON DUPLICATE KEY UPDATE
    is_enabled = VALUES(is_enabled),
    mandatory_escalate = VALUES(mandatory_escalate),
    fallback_eligible = VALUES(fallback_eligible),
    revision = revision + 1,
    updated_at = VALUES(updated_at)`

	// queryGetPolicyIDRevision: organization_id(1), event_type(2)。
	// MySQL 无 RETURNING，upsert 之后回读真实 id 与 revision。
	queryGetPolicyIDRevision = `
SELECT id, revision FROM notification_channel_policies
WHERE organization_id = ? AND event_type = ?`

	// queryDeletePolicyItems: policy_id(1), organization_id(2)
	queryDeletePolicyItems = `
DELETE FROM notification_channel_policy_items
WHERE policy_id = ? AND organization_id = ?`

	// queryInsertPolicyItem 占位符：10（revision 常量 1）。
	queryInsertPolicyItem = `
INSERT INTO notification_channel_policy_items
    (id, policy_id, organization_id, channel, position, priority, weight, provider_group,
     created_at, updated_at, revision)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)`

	// queryDeletePolicy: organization_id(1), event_type(2)
	queryDeletePolicy = `
DELETE FROM notification_channel_policies
WHERE organization_id = ? AND event_type = ?`
)

type policyRepo struct{ store *Store }

var _ domain.PolicyRepository = policyRepo{}

func (r policyRepo) List(ctx context.Context, organizationID string) ([]*domain.ChannelPolicy, error) {
	rows, err := r.store.db.QueryContext(ctx, queryListPolicies, organizationID)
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
	args := make([]any, 0, 1+len(policyIDs))
	args = append(args, organizationID)
	for _, id := range policyIDs {
		args = append(args, id)
	}
	rows, err := r.store.db.QueryContext(ctx,
		queryListPolicyItemsPrefix+placeholders(len(policyIDs))+queryListPolicyItemsSuffix, args...)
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
	row, err := scanPolicy(r.store.db.QueryRowContext(ctx, queryGetPolicy, organizationID, eventType))
	if err != nil {
		if isNoRows(err) {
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

// Upsert 替换策略行与其 items。MySQL 无 RETURNING：先用 ON DUPLICATE KEY UPDATE
// 落库，再回读 id 与 revision；items 按 PG 语义「先 DELETE 再逐条 INSERT」。
func (r policyRepo) Upsert(ctx context.Context, policy *domain.ChannelPolicy) error {
	now := policy.UpdatedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if _, err := r.store.db.ExecContext(ctx, queryUpsertPolicy,
		policy.ID, policy.OrganizationID, policy.EventType, policy.Enabled,
		policy.MandatoryEscalate, policy.FallbackEligible, now, now); err != nil {
		return mapWriteError(err, "upsert notification channel policy")
	}

	var policyID string
	var revision int64
	if err := r.store.db.QueryRowContext(ctx, queryGetPolicyIDRevision,
		policy.OrganizationID, policy.EventType).Scan(&policyID, &revision); err != nil {
		return apperrors.WrapInternal(err, "upsert notification channel policy")
	}
	policy.ID = policyID
	policy.Revision = revision

	if _, err := r.store.db.ExecContext(ctx, queryDeletePolicyItems, policyID, policy.OrganizationID); err != nil {
		return mapWriteError(err, "replace notification channel policy items")
	}
	for i := range policy.Items {
		item := policy.Items[i]
		if _, err := r.store.db.ExecContext(ctx, queryInsertPolicyItem,
			item.ID, policyID, policy.OrganizationID, string(item.Channel), item.Position,
			item.Priority, item.Weight, nullableArg(item.ProviderGroup), now, now); err != nil {
			return mapWriteError(err, "insert notification channel policy item")
		}
		policy.Items[i].PolicyID = policyID
		policy.Items[i].OrganizationID = policy.OrganizationID
	}
	return nil
}

func (r policyRepo) Delete(ctx context.Context, organizationID, eventType string) error {
	tag, err := r.store.db.ExecContext(ctx, queryDeletePolicy, organizationID, eventType)
	if err != nil {
		return mapWriteError(err, "delete notification channel policy")
	}
	affected, err := tag.RowsAffected()
	if err != nil {
		return apperrors.WrapInternal(err, "delete notification channel policy")
	}
	if affected == 0 {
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

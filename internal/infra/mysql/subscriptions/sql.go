package subscriptions

// SQL 方言转换规则（PG → MySQL）：
//   $N::uuid / $N::text                → ?
//   "guliangiam".table                 → `table`
//   ILIKE '%' || $2 || '%'             → LIKE CONCAT('%', ?, '%')
//   guliangiam.resolve_org_id($1)      → 直接 organization_id = ?
//   $4::text IS NULL OR state = $4     → ? = '' OR state = ?（传两次）
//   now()                              → NOW()

const btSubscriptions = "`subscriptions`"

// queryGetByIDForOrganization: id(1), organization_id(2) — 跨租户与不存在统一 NotFound
const queryGetByIDForOrganization = `
SELECT id, organization_id, name, display_name, user_id, plan_id, pricing_id, state,
       start_at, end_at, expire_at, created_at, updated_at, revision
FROM ` + btSubscriptions + `
WHERE id = ? AND organization_id = ?`

// queryCurrentRevisionForOrganization is a current read used after a failed
// CAS UPDATE. Under MySQL REPEATABLE READ a plain SELECT may use the transaction
// snapshot created by the earlier pre-read and return a stale revision (or an
// already-deleted row). FOR UPDATE reads the latest committed version.
const queryCurrentRevisionForOrganization = `
SELECT revision
FROM ` + btSubscriptions + `
WHERE id = ? AND organization_id = ?
FOR UPDATE`

// queryListSubscriptions
//
//	org_id: CASE WHEN ?='' THEN TRUE ELSE organization_id=? END    → 2
//	keyword: ?='' OR name LIKE CONCAT('%',?, '%') OR display_name LIKE CONCAT('%',?, '%') → 3
//	user: CASE WHEN ?='' THEN TRUE ELSE user_id=? END               → 2
//	state: ?='' OR state=?                                          → 2
//	limit, offset                                                   → 2
//	总计：11
const queryListSubscriptions = `
SELECT id, organization_id, name, display_name, user_id, plan_id, pricing_id, state,
       start_at, end_at, expire_at, created_at, updated_at, revision
FROM ` + btSubscriptions + `
WHERE (CASE WHEN ? = '' THEN TRUE ELSE organization_id = ? END)
  AND (? = '' OR name LIKE CONCAT('%', ?, '%') OR display_name LIKE CONCAT('%', ?, '%'))
  AND (CASE WHEN ? = '' THEN TRUE ELSE user_id = ? END)
  AND (? = '' OR state = ?)
ORDER BY created_at DESC
LIMIT ? OFFSET ?`

// queryCountSubscriptions: org×2 + keyword×3 + user×2 + state×2 = 9
const queryCountSubscriptions = `
SELECT COUNT(*)
FROM ` + btSubscriptions + `
WHERE (CASE WHEN ? = '' THEN TRUE ELSE organization_id = ? END)
  AND (? = '' OR name LIKE CONCAT('%', ?, '%') OR display_name LIKE CONCAT('%', ?, '%'))
  AND (CASE WHEN ? = '' THEN TRUE ELSE user_id = ? END)
  AND (? = '' OR state = ?)`

// queryInsertSubscription: 14 个占位符
const queryInsertSubscription = `
INSERT INTO ` + btSubscriptions + ` (id, organization_id, name, display_name, user_id, plan_id, pricing_id, state, start_at, end_at, expire_at, created_at, updated_at, revision) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

// queryUpdateSubscription: 6 个 SET 值 + 递增 revision + id + organization_id +
// expected revision → 10。最后的 revision 谓词是并发写的 compare-and-swap 守卫。
const queryUpdateSubscription = `
UPDATE ` + btSubscriptions + `
SET display_name = ?, state = ?, start_at = ?, end_at = ?, expire_at = ?, updated_at = ?, revision = ?
WHERE id = ? AND organization_id = ? AND revision = ?`

// queryDeleteSubscription: id(1), organization_id(1)
const queryDeleteSubscription = `
DELETE FROM ` + btSubscriptions + `
WHERE id = ? AND organization_id = ?`

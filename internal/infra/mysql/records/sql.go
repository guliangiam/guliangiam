package records

// SQL 方言转换规则（PG → MySQL）：
//   $N          → ?
//   guliangiam.t → `t`
//   ILIKE       → LIKE
//   a || b      → CONCAT(a, b)
//   ::uuid / ::text cast → 删除
//   resolve_org_id(text) → 删除（MySQL 无此函数，repository 层直接传 organization_id）
//   actor_id::text → actor_id（MySQL 直接 UUID/CHAR 比较）
//   CAST(id AS text) → CAST(id AS CHAR)

const btRecords = "`records`"

const recordDisplayJoins = `
LEFT JOIN users actor ON actor.id = r.actor_id AND actor.organization_id = r.organization_id
LEFT JOIN user_profiles actor_profile ON actor_profile.user_id = actor.id
LEFT JOIN organizations org ON org.id = r.organization_id
LEFT JOIN applications app ON app.id = COALESCE(
  CASE WHEN LOWER(r.resource_type) IN ('application', 'applications') THEN r.resource_id END,
  JSON_UNQUOTE(JSON_EXTRACT(r.metadata, '$.applicationId')), '')
  AND app.organization_id = r.organization_id
LEFT JOIN resources resource ON resource.id = r.resource_id
  AND resource.organization_id = r.organization_id
  AND LOWER(r.resource_type) IN ('resource', 'resources')
LEFT JOIN users target_user ON target_user.id = r.resource_id
  AND target_user.organization_id = r.organization_id
  AND LOWER(r.resource_type) IN ('user', 'users')
LEFT JOIN roles target_role ON target_role.id = r.resource_id
  AND target_role.organization_id = r.organization_id
  AND LOWER(r.resource_type) IN ('role', 'roles')
LEFT JOIN groups target_group ON target_group.id = r.resource_id
  AND target_group.organization_id = r.organization_id
  AND LOWER(r.resource_type) IN ('group', 'groups')`

const recordDisplayColumns = `
r.id, r.organization_id, r.actor_id, r.action, r.resource_type, r.resource_id,
r.ip, r.user_agent, r.surface, r.request_id, r.trace_id, r.metadata, r.created_at,
COALESCE(NULLIF(actor_profile.display_name, ''), actor.username, ''),
COALESCE(org.display_name, ''),
COALESCE(app.id, ''),
COALESCE(NULLIF(app.display_name, ''), app.slug, ''),
COALESCE(NULLIF(resource.display_name, ''), resource.name,
  NULLIF(target_user.username, ''), NULLIF(target_role.display_name, ''), target_role.name,
  NULLIF(target_group.display_name, ''), target_group.name, '')`

// recordsFilter 是四个 list/count 查询共享的 WHERE 谓词。
// MySQL 版：resolve_org_id 替换为直接 organization_id 比较；
// 每个占位符出现两次（CASE WHEN + 实际比较），所以每个过滤参数都需要传两次。
const recordsFilter = `
WHERE (CASE WHEN ? = '' THEN TRUE ELSE organization_id = ? END)
  AND (? = '' OR actor_id = ?)
  AND (? = '' OR action = ?)
  AND (? = '' OR resource_type = ?)`

// recordsKeyword 是 list/search 查询共享的 LIKE 分支。
// keyword 参数出现 6 次：CASE WHEN + 5 个 LIKE CONCAT。
const recordsKeyword = `
  AND (? = '' OR CAST(id AS CHAR) LIKE CONCAT('%', ?, '%')
       OR actor_id LIKE CONCAT('%', ?, '%')
       OR action LIKE CONCAT('%', ?, '%')
       OR resource_type LIKE CONCAT('%', ?, '%')
       OR resource_id LIKE CONCAT('%', ?, '%'))`

// recordsTimeRange 是 search 查询可选的 [start, end] 时间窗口。
// start_time 和 end_time 各出现两次（IS NULL 检查 + 实际比较）。
const recordsTimeRange = `
  AND (? IS NULL OR created_at >= ?)
  AND (? IS NULL OR created_at <= ?)`

const queryCreateRecord = `
INSERT INTO ` + btRecords + ` (id, organization_id, actor_id, action, resource_type, resource_id, ip, user_agent, surface, request_id, trace_id, metadata, created_at, chain_id, chain_seq, prev_hash, entry_hash)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

// List 查询的参数顺序（共 14 个）：
//
//	org_id×2, actor_id×2, action×2, resource_type×2, keyword×6, limit, offset
//
// Count 查询去掉 limit/offset = 12 个
var (
	queryListRecords = `
SELECT ` + recordDisplayColumns + `
FROM (
  SELECT * FROM ` + btRecords + recordsFilter + recordsKeyword + `
  ORDER BY created_at DESC
  LIMIT ? OFFSET ?
) r` + recordDisplayJoins + `
ORDER BY r.created_at DESC`

	queryCountRecords = `
SELECT COUNT(*)
FROM ` + btRecords + recordsFilter + recordsKeyword

	// Search 查询参数顺序（共 22 个）：
	//   org_id×2, actor_id×2, action×2, resource_type×2, resource_id×2,
	//   start_time×2, end_time×2, keyword×6, limit, offset
	// Count 去掉 limit/offset = 20 个
	querySearchRecords = `
SELECT ` + recordDisplayColumns + `
FROM (
  SELECT * FROM ` + btRecords + recordsFilter + `
  AND (? = '' OR resource_id = ?)` + recordsTimeRange + recordsKeyword + `
  ORDER BY created_at DESC
  LIMIT ? OFFSET ?
) r` + recordDisplayJoins + `
ORDER BY r.created_at DESC`

	queryCountSearchRecords = `
SELECT COUNT(*)
FROM ` + btRecords + recordsFilter + `
  AND (? = '' OR resource_id = ?)` + recordsTimeRange + recordsKeyword
)

package notificationproviders

// SQL 方言转换规则（PG → MySQL）：
//   $N::uuid / $N::boolean              → ?
//   guliangiam.table                   → `table`
//   ILIKE '%' || $2 || '%'             → LIKE CONCAT('%', ?, '%')
//   $3::boolean IS NULL OR col=$3      → ? IS NULL OR col = ?（直接传 nil 或 bool）
//   guliangiam.resolve_org_id($1)      → 直接 organization_id = ?
//   RETURNING revision                  → UPDATE + SELECT revision 两步

const btNotif = "`notification_providers`"

// queryGetNotificationProviderByID 占位符：id(1)
const queryGetNotificationProviderByID = `SELECT id, organization_id, name, provider_type, webhook_url, access_token, config, is_enabled, created_at, updated_at, revision FROM ` + btNotif + ` WHERE id = ?`

// queryGetNotificationProviderByIDForOrganization 占位符：id(1)、organization_id(2)
const queryGetNotificationProviderByIDForOrganization = `SELECT id, organization_id, name, provider_type, webhook_url, access_token, config, is_enabled, created_at, updated_at, revision FROM ` + btNotif + ` WHERE id = ? AND organization_id = ?`

// queryListNotificationProviders 占位符计数：
//
//	org_id: CASE WHEN ?='' → organization_id=?            → 2
//	keyword: ?='' OR name LIKE CONCAT('%', ?, '%') OR provider_type LIKE CONCAT('%', ?, '%') → 3
//	is_enabled: ? IS NULL OR is_enabled=?                 → 2
//	limit, offset                                         → 2
//	总计：9
const queryListNotificationProviders = `SELECT id, organization_id, name, provider_type, webhook_url, access_token, config, is_enabled, created_at, updated_at, revision FROM ` + btNotif + ` WHERE (CASE WHEN ? = '' THEN TRUE ELSE organization_id = ? END) AND (? = '' OR name LIKE CONCAT('%', ?, '%') OR provider_type LIKE CONCAT('%', ?, '%')) AND (? IS NULL OR is_enabled = ?) ORDER BY created_at DESC LIMIT ? OFFSET ?`

// queryCountNotificationProviders: org_id×2 + keyword×3 + is_enabled×2 = 7
const queryCountNotificationProviders = `SELECT COUNT(*) FROM ` + btNotif + ` WHERE (CASE WHEN ? = '' THEN TRUE ELSE organization_id = ? END) AND (? = '' OR name LIKE CONCAT('%', ?, '%') OR provider_type LIKE CONCAT('%', ?, '%')) AND (? IS NULL OR is_enabled = ?)`

// queryInsertNotificationProvider 占位符：12
const queryInsertNotificationProvider = `INSERT INTO ` + btNotif + ` (id, organization_id, provider_id, name, provider_type, webhook_url, access_token, config, is_enabled, created_at, updated_at, revision) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

// queryUpdateNotificationProvider: SET ... revision = revision + 1 WHERE id=? AND revision=? AND organization_id=?
// 实体 OrganizationID 同时作为谓词；app 层已 scoped 读取并 Revision++，WHERE 用 Revision-1。
const queryUpdateNotificationProvider = `UPDATE ` + btNotif + ` SET name = ?, provider_type = ?, webhook_url = ?, access_token = ?, config = ?, is_enabled = ?, updated_at = ?, revision = revision + 1 WHERE id = ? AND revision = ? AND organization_id = ?`

// queryDeleteNotificationProvider 占位符：id(1)、organization_id(2)
const queryDeleteNotificationProvider = `DELETE FROM ` + btNotif + ` WHERE id = ? AND organization_id = ?`

// querySelectRevisionNotificationProvider UPDATE 后回读 revision（organization_id 谓词防止
// MySQL（无 RLS）在 id 复用时读到其他租户的行）
const querySelectRevisionNotificationProvider = `SELECT revision FROM ` + btNotif + ` WHERE id = ? AND organization_id = ?`

const btNotifSecret = "`notification_provider_secrets`"

// queryListNotificationProviderSecretsPrefix + placeholdersN(n) + suffix：
// 一次 IN 查询取回整页凭据，避免 List 的 N+1。
const queryListNotificationProviderSecretsPrefix = `SELECT provider_id, id, secret_name, value_enc FROM ` + btNotifSecret + ` WHERE provider_id IN (`

const queryListNotificationProviderSecretsSuffix = `) ORDER BY provider_id, secret_name`

// queryListNotificationProviderSecretIDs 写路径先读既有行 id：信封 AAD 绑定行 id，
// 复用 id 才能保证覆盖写后仍可解密。
const queryListNotificationProviderSecretIDs = `SELECT secret_name, id FROM ` + btNotifSecret + ` WHERE provider_id = ? AND organization_id = ? ORDER BY secret_name`

// queryUpsertNotificationProviderSecret 9 个占位符里 created_at/updated_at 共用同一个值。
const queryUpsertNotificationProviderSecret = `INSERT INTO ` + btNotifSecret + ` (id, organization_id, provider_id, secret_name, value_enc, fingerprint, created_at, updated_at, revision) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1) ON DUPLICATE KEY UPDATE value_enc = VALUES(value_enc), fingerprint = VALUES(fingerprint), updated_at = VALUES(updated_at), revision = revision + 1`

// queryDeleteNotificationProviderSecretsPrefix 本次未提交的键即删除；无保留键时直接清空
// 该 Provider 的全部密钥行（前缀后可选追加 " AND secret_name NOT IN (...)"）。
const queryDeleteNotificationProviderSecretsPrefix = `DELETE FROM ` + btNotifSecret + ` WHERE provider_id = ? AND organization_id = ?`

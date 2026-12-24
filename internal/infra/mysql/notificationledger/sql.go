package notificationledger

// SQL 方言转换规则（PG → MySQL）：
//
//	$N::uuid / $N::text                 → ?（空串用 Go 侧 nullableArg 转 NULL）
//	guliangiam.notification_x           → notification_x（无 schema 前缀）
//	guliangiam.resolve_org_id($1)       → 显式 organization_id = ?
//	NULLIF($n, '')::uuid                → 空串传 NULL
//	COALESCE(variables, '{}'::jsonb)    → COALESCE(CAST(variables AS CHAR), '{}')
//	ON CONFLICT ... DO NOTHING RETURNING→ ON DUPLICATE KEY UPDATE id = id + RowsAffected
//	UPDATE ... FROM picked              → 事务内 SELECT ... FOR UPDATE SKIP LOCKED → UPDATE → 回读
//
// 本包实现 DES-017 / ADR-045 定稿的通知投递台账；旧 notifications 表已冻结。

const deliveryColumns = `
id, organization_id, event_id, event_type,
COALESCE(user_id, ''), COALESCE(user_notification_id, ''),
channel, COALESCE(provider_id, ''), COALESCE(provider_kind, ''),
COALESCE(binding_id, ''), COALESCE(template_version_id, ''),
COALESCE(template_locale, ''), render_source,
COALESCE(subject, ''), content, COALESCE(CAST(variables AS CHAR), '{}'),
recipient_enc, recipient_masked, idempotency_key, COALESCE(fallback_of, ''),
status, attempts, max_attempts, available_at,
COALESCE(locked_by, ''), locked_at, lease_expires_at, COALESCE(provider_message_id, ''),
COALESCE(last_error_code, ''), COALESCE(last_error, ''),
dead_at, sent_at, created_at, updated_at, revision`

// deliveryColumnsMasked 用空串替代密文列：管理面列表永远不解密收件人。
const deliveryColumnsMasked = `
id, organization_id, event_id, event_type,
COALESCE(user_id, ''), COALESCE(user_notification_id, ''),
channel, COALESCE(provider_id, ''), COALESCE(provider_kind, ''),
COALESCE(binding_id, ''), COALESCE(template_version_id, ''),
COALESCE(template_locale, ''), render_source,
COALESCE(subject, ''), content, COALESCE(CAST(variables AS CHAR), '{}'),
'' AS recipient_enc, recipient_masked, idempotency_key, COALESCE(fallback_of, ''),
status, attempts, max_attempts, available_at,
COALESCE(locked_by, ''), locked_at, lease_expires_at, COALESCE(provider_message_id, ''),
COALESCE(last_error_code, ''), COALESCE(last_error, ''),
dead_at, sent_at, created_at, updated_at, revision`

const (
	// queryInsertEvent 占位符：8。冲突时 id = id 是无害自赋值，RowsAffected 为 0
	// 表示 (organization_id, idempotency_key) 已存在。
	queryInsertEvent = `
INSERT INTO notification_events
    (id, organization_id, idempotency_key, event_type, source, occurred_at, variables_digest, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE id = id`

	// queryGetEventByID: id(1), organization_id(2)
	queryGetEventByID = `
SELECT id, organization_id, idempotency_key, event_type, source, occurred_at,
       COALESCE(variables_digest, ''), created_at
FROM notification_events
WHERE id = ? AND organization_id = ?`

	// queryGetEventByIdem: organization_id(1), idempotency_key(2)
	queryGetEventByIdem = `
SELECT id, organization_id, idempotency_key, event_type, source, occurred_at,
       COALESCE(variables_digest, ''), created_at
FROM notification_events
WHERE organization_id = ? AND idempotency_key = ?`

	// queryInsertDelivery 占位符：26，顺序与 deliveryInsertArgs 一致。
	queryInsertDelivery = `
INSERT INTO notification_deliveries
    (id, organization_id, event_id, event_type, user_id, user_notification_id,
     channel, provider_id, provider_kind, binding_id, template_version_id,
     template_locale, render_source, subject, content, variables,
     recipient_enc, recipient_masked, idempotency_key, fallback_of,
     status, attempts, max_attempts, available_at, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?,
        ?, ?, ?, ?, ?,
        ?, ?, ?, ?, ?,
        ?, ?, ?, ?,
        ?, ?, ?, ?, ?, ?)`

	queryInsertDeliveryIfAbsent = queryInsertDelivery + `
ON DUPLICATE KEY UPDATE id = id`

	// queryGetDeliveryByID: id(1), organization_id(2)
	queryGetDeliveryByID = `SELECT ` + deliveryColumns + `
FROM notification_deliveries
WHERE id = ? AND organization_id = ?`

	// queryGetDeliveryByIdem: organization_id(1), idempotency_key(2)
	queryGetDeliveryByIdem = `SELECT ` + deliveryColumns + `
FROM notification_deliveries
WHERE organization_id = ? AND idempotency_key = ?`

	// queryListDeliveries 占位符：13
	//   organization_id(1)
	//   status(?='' OR status=?)          2
	//   channel(?='' OR channel=?)        2
	//   event_type(?='' OR event_type=?)  2
	//   user_id(?='' OR user_id=?)        2
	//   created_from(? IS NULL OR created_at >= ?)  2
	//   created_to(? IS NULL OR created_at <= ?)    2
	//   limit, offset                     2
	queryListDeliveries = `SELECT ` + deliveryColumnsMasked + `
FROM notification_deliveries
WHERE organization_id = ?
  AND (? = '' OR status = ?)
  AND (? = '' OR channel = ?)
  AND (? = '' OR event_type = ?)
  AND (? = '' OR user_id = ?)
  AND (? IS NULL OR created_at >= ?)
  AND (? IS NULL OR created_at <= ?)
ORDER BY created_at DESC
LIMIT ? OFFSET ?`

	// queryCountDeliveries 占位符：11（与查询条件一一对应，去掉 limit/offset）。
	queryCountDeliveries = `
SELECT COUNT(*) FROM notification_deliveries
WHERE organization_id = ?
  AND (? = '' OR status = ?)
  AND (? = '' OR channel = ?)
  AND (? = '' OR event_type = ?)
  AND (? = '' OR user_id = ?)
  AND (? IS NULL OR created_at >= ?)
  AND (? IS NULL OR created_at <= ?)`

	// queryClaimDueIDs 是 Claim 第一步：到期 pending/retry_wait 的行 id。
	// 必须在事务内执行，SKIP LOCKED 的锁才会保持到本事务结束。
	queryClaimDueIDs = `
SELECT id FROM notification_deliveries
WHERE status IN ('pending', 'retry_wait') AND available_at <= ?
ORDER BY available_at, created_at
LIMIT ?
FOR UPDATE SKIP LOCKED`

	// queryMarkClaimed 是 Claim 第二步：租约到期时间由 Go 侧算好后整体传入，
	// 避免方言时间函数差异。id 列表由 placeholders() 动态展开。
	queryMarkClaimed = `
UPDATE notification_deliveries
SET status = 'processing',
    locked_by = ?,
    locked_at = ?,
    lease_expires_at = ?,
    revision = revision + 1,
    updated_at = ?
WHERE id IN (`

	// queryGetDeliveriesByIDsPrefix 是 Claim 第三步的回读前缀（含租约行最新
	// revision 与密文列；顺序由调用方按第一步的 id 顺序重排）。
	queryGetDeliveriesByIDsPrefix = `SELECT ` + deliveryColumns + `
FROM notification_deliveries
WHERE id IN (`

	// queryReclaimExpired 占位符：available_at/updated_at(1,2)、比较阈值(3)、limit(4)。
	// MySQL 支持单表 UPDATE ... ORDER BY ... LIMIT，崩溃不消耗 attempts。
	queryReclaimExpired = `
UPDATE notification_deliveries
SET status = 'pending',
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    available_at = ?,
    revision = revision + 1,
    updated_at = ?
WHERE status = 'processing' AND lease_expires_at < ?
ORDER BY lease_expires_at
LIMIT ?`

	// fencing：id + owner + revision + processing 四条件同时成立才允许确认。
	// 占位符按 SQL 出现顺序传入，末尾三个固定是 fence 的 id/owner/revision。
	queryMarkSent = `
UPDATE notification_deliveries
SET status = 'sent',
    sent_at = ?,
    attempts = LEAST(attempts + 1, max_attempts),
    provider_message_id = ?,
    last_error_code = NULL,
    last_error = NULL,
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = ?
WHERE id = ? AND locked_by = ? AND revision = ? AND status = 'processing'`

	queryMarkRetry = `
UPDATE notification_deliveries
SET status = 'retry_wait',
    attempts = LEAST(attempts + 1, max_attempts),
    available_at = ?,
    last_error_code = ?,
    last_error = ?,
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = ?
WHERE id = ? AND locked_by = ? AND revision = ? AND status = 'processing'`

	queryMarkUnknown = `
UPDATE notification_deliveries
SET status = 'unknown',
    attempts = LEAST(attempts + 1, max_attempts),
    last_error_code = ?,
    last_error = ?,
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = ?
WHERE id = ? AND locked_by = ? AND revision = ? AND status = 'processing'`

	queryMarkDead = `
UPDATE notification_deliveries
SET status = 'dead',
    attempts = LEAST(attempts + 1, max_attempts),
    dead_at = ?,
    last_error_code = ?,
    last_error = ?,
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = ?
WHERE id = ? AND locked_by = ? AND revision = ? AND status = 'processing'`

	queryMarkSuppressed = `
UPDATE notification_deliveries
SET status = 'suppressed',
    last_error_code = ?,
    last_error = ?,
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = ?
WHERE id = ? AND locked_by = ? AND revision = ? AND status = 'processing'`

	// queryRequeue 占位符：available_at(1)、last_error_code(2)、last_error(3)、
	// updated_at(4)、id(5)、organization_id(6)。MySQL 无 RETURNING，影响 0 行即冲突。
	queryRequeue = `
UPDATE notification_deliveries
SET status = 'pending',
    attempts = 0,
    available_at = ?,
    dead_at = NULL,
    sent_at = NULL,
    last_error_code = ?,
    last_error = ?,
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = ?
WHERE id = ? AND organization_id = ? AND status IN ('dead', 'failed')`

	// queryInsertAttempt 以 (delivery_id, attempt_no) 唯一键去重，重复追加为无操作。
	queryInsertAttempt = `
INSERT INTO notification_delivery_attempts
    (id, organization_id, delivery_id, attempt_no, provider_id, provider_kind,
     status, error_class, provider_message_id, latency_ms, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE id = id`

	// queryListAttempts: organization_id(1), delivery_id(2)
	queryListAttempts = `
SELECT id, organization_id, delivery_id, attempt_no, COALESCE(provider_id, ''),
       COALESCE(provider_kind, ''), status, COALESCE(error_class, ''),
       COALESCE(provider_message_id, ''), COALESCE(latency_ms, 0), created_at
FROM notification_delivery_attempts
WHERE organization_id = ? AND delivery_id = ?
ORDER BY attempt_no ASC`

	// queryCountByStatus 占位符：2（空 organization_id 表示全量，系统指标用）。
	queryCountByStatus = `
SELECT status, COUNT(*) FROM notification_deliveries
WHERE (? = '' OR organization_id = ?)
GROUP BY status`

	// queryListStaleUnknown: updated_before(1), limit(2)
	queryListStaleUnknown = `SELECT ` + deliveryColumns + `
FROM notification_deliveries
WHERE status = 'unknown' AND updated_at < ?
ORDER BY updated_at ASC
LIMIT ?`
)

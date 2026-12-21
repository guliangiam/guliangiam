package notificationledger

// 本包实现 DES-017 / ADR-041 定稿的通知投递台账（V34 新表）。旧
// guliangiam.notifications 已冻结，这里不读写它。

const deliveryColumns = `
id, organization_id, event_id, event_type,
COALESCE(user_id::text, ''), COALESCE(user_notification_id::text, ''),
channel, COALESCE(provider_id::text, ''), COALESCE(provider_kind, ''),
COALESCE(binding_id::text, ''), COALESCE(template_version_id::text, ''),
COALESCE(template_locale, ''), render_source,
COALESCE(subject, ''), content, COALESCE(variables, '{}'::jsonb),
recipient_enc, recipient_masked, idempotency_key, COALESCE(fallback_of::text, ''),
status, attempts, max_attempts, available_at,
COALESCE(locked_by, ''), locked_at, lease_expires_at, COALESCE(provider_message_id, ''),
COALESCE(last_error_code, ''), COALESCE(last_error, ''),
dead_at, sent_at, created_at, updated_at, revision`

// deliveryColumnsMasked 用空串替代密文列：管理面列表永远不解密收件人。
const deliveryColumnsMasked = `
id, organization_id, event_id, event_type,
COALESCE(user_id::text, ''), COALESCE(user_notification_id::text, ''),
channel, COALESCE(provider_id::text, ''), COALESCE(provider_kind, ''),
COALESCE(binding_id::text, ''), COALESCE(template_version_id::text, ''),
COALESCE(template_locale, ''), render_source,
COALESCE(subject, ''), content, COALESCE(variables, '{}'::jsonb),
''::text AS recipient_enc, recipient_masked, idempotency_key, COALESCE(fallback_of::text, ''),
status, attempts, max_attempts, available_at,
COALESCE(locked_by, ''), locked_at, lease_expires_at, COALESCE(provider_message_id, ''),
COALESCE(last_error_code, ''), COALESCE(last_error, ''),
dead_at, sent_at, created_at, updated_at, revision`

// deliveryColumnsD 与 deliveryColumns 完全同序，但每列都用 UPDATE 目标表别名
// `d.` 限定。领取语句是 `UPDATE ... FROM picked`，picked 与目标表都有 id 等
// 同名列，未限定的 RETURNING 会直接报 `column reference "id" is ambiguous (42702)`。
const deliveryColumnsD = `
d.id, d.organization_id, d.event_id, d.event_type,
COALESCE(d.user_id::text, ''), COALESCE(d.user_notification_id::text, ''),
d.channel, COALESCE(d.provider_id::text, ''), COALESCE(d.provider_kind, ''),
COALESCE(d.binding_id::text, ''), COALESCE(d.template_version_id::text, ''),
COALESCE(d.template_locale, ''), d.render_source,
COALESCE(d.subject, ''), d.content, COALESCE(d.variables, '{}'::jsonb),
d.recipient_enc, d.recipient_masked, d.idempotency_key, COALESCE(d.fallback_of::text, ''),
d.status, d.attempts, d.max_attempts, d.available_at,
COALESCE(d.locked_by, ''), d.locked_at, d.lease_expires_at, COALESCE(d.provider_message_id, ''),
COALESCE(d.last_error_code, ''), COALESCE(d.last_error, ''),
d.dead_at, d.sent_at, d.created_at, d.updated_at, d.revision`

const (
	queryInsertEvent = `
INSERT INTO guliangiam.notification_events
    (id, organization_id, idempotency_key, event_type, source, occurred_at, variables_digest, created_at)
VALUES ($1, $2::uuid, $3, $4, $5, $6, NULLIF($7, ''), $8)
ON CONFLICT (organization_id, idempotency_key) DO NOTHING
RETURNING id, organization_id, idempotency_key, event_type, source, occurred_at,
          COALESCE(variables_digest, ''), created_at`

	queryGetEventByID = `
SELECT id, organization_id, idempotency_key, event_type, source, occurred_at,
       COALESCE(variables_digest, ''), created_at
FROM guliangiam.notification_events
WHERE id = $1 AND organization_id = guliangiam.resolve_org_id($2)`

	queryGetEventByIdem = `
SELECT id, organization_id, idempotency_key, event_type, source, occurred_at,
       COALESCE(variables_digest, ''), created_at
FROM guliangiam.notification_events
WHERE organization_id = guliangiam.resolve_org_id($1) AND idempotency_key = $2`

	queryInsertDelivery = `
INSERT INTO guliangiam.notification_deliveries
    (id, organization_id, event_id, event_type, user_id, user_notification_id,
     channel, provider_id, provider_kind, binding_id, template_version_id,
     template_locale, render_source, subject, content, variables,
     recipient_enc, recipient_masked, idempotency_key, fallback_of,
     status, attempts, max_attempts, available_at, created_at, updated_at, sent_at)
VALUES ($1, $2::uuid, $3::uuid, $4, NULLIF($5, '')::uuid, NULLIF($6, '')::uuid,
        $7, NULLIF($8, '')::uuid, NULLIF($9, ''), NULLIF($10, '')::uuid, NULLIF($11, '')::uuid,
        NULLIF($12, ''), $13, NULLIF($14, ''), $15, $16,
        $17, $18, $19, NULLIF($20, '')::uuid,
        $21, $22, $23, $24, $25, $26, $27)`

	queryInsertDeliveryIfAbsent = queryInsertDelivery + `
ON CONFLICT (organization_id, idempotency_key) DO NOTHING`

	queryGetDeliveryByID = `SELECT ` + deliveryColumns + `
FROM guliangiam.notification_deliveries
WHERE id = $1 AND organization_id = guliangiam.resolve_org_id($2)`

	queryGetDeliveryByIdem = `SELECT ` + deliveryColumns + `
FROM guliangiam.notification_deliveries
WHERE organization_id = guliangiam.resolve_org_id($1) AND idempotency_key = $2`

	queryListDeliveries = `SELECT ` + deliveryColumnsMasked + `
FROM guliangiam.notification_deliveries
WHERE organization_id = guliangiam.resolve_org_id($1)
  AND ($2 = '' OR status = $2)
  AND ($3 = '' OR channel = $3)
  AND ($4 = '' OR event_type = $4)
  AND ($5 = '' OR user_id = NULLIF($5, '')::uuid)
  AND ($6::timestamptz IS NULL OR created_at >= $6)
  AND ($7::timestamptz IS NULL OR created_at <= $7)
ORDER BY created_at DESC
LIMIT $8 OFFSET $9`

	queryCountDeliveries = `
SELECT COUNT(*) FROM guliangiam.notification_deliveries
WHERE organization_id = guliangiam.resolve_org_id($1)
  AND ($2 = '' OR status = $2)
  AND ($3 = '' OR channel = $3)
  AND ($4 = '' OR event_type = $4)
  AND ($5 = '' OR user_id = NULLIF($5, '')::uuid)
  AND ($6::timestamptz IS NULL OR created_at >= $6)
  AND ($7::timestamptz IS NULL OR created_at <= $7)`

	// 第一段领取：到期的 pending / retry_wait。
	// CTE 列改名 delivery_id + RETURNING 全部用 d. 限定：`UPDATE ... FROM picked`
	// 时两边都有 id，任何未限定引用都会 42702。
	queryClaimDue = `
WITH picked AS (
    SELECT id AS delivery_id FROM guliangiam.notification_deliveries
    WHERE status IN ('pending', 'retry_wait') AND available_at <= $4
    ORDER BY available_at, created_at
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)
UPDATE guliangiam.notification_deliveries d
SET status = 'processing',
    locked_by = $2,
    locked_at = $4,
    lease_expires_at = $4 + ($3 * interval '1 second'),
    revision = d.revision + 1,
    updated_at = $4
FROM picked
WHERE d.id = picked.delivery_id
RETURNING ` + deliveryColumnsD

	// 第二段领取：过期 processing 租约。置回 pending，由下一轮正常领取；
	// 崩溃不消耗 attempts。参数与调用点一致：$1=limit、$2=now。
	queryReclaimExpired = `
WITH picked AS (
    SELECT id AS delivery_id FROM guliangiam.notification_deliveries
    WHERE status = 'processing' AND lease_expires_at < $2
    ORDER BY lease_expires_at
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)
UPDATE guliangiam.notification_deliveries d
SET status = 'pending',
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    available_at = $2,
    revision = d.revision + 1,
    updated_at = $2
FROM picked
WHERE d.id = picked.delivery_id`

	// fencing：id + owner + revision + processing 四条件同时成立才允许确认。
	queryMarkSent = `
UPDATE guliangiam.notification_deliveries
SET status = 'sent',
    sent_at = $5,
    attempts = LEAST(attempts + 1, max_attempts),
    provider_message_id = NULLIF($4, ''),
    last_error_code = NULL,
    last_error = NULL,
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = $5
WHERE id = $1 AND locked_by = $2 AND revision = $3 AND status = 'processing'`

	queryMarkRetry = `
UPDATE guliangiam.notification_deliveries
SET status = 'retry_wait',
    attempts = LEAST(attempts + 1, max_attempts),
    available_at = $4,
    last_error_code = NULLIF($5, ''),
    last_error = NULLIF($6, ''),
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = $7
WHERE id = $1 AND locked_by = $2 AND revision = $3 AND status = 'processing'`

	queryMarkUnknown = `
UPDATE guliangiam.notification_deliveries
SET status = 'unknown',
    attempts = LEAST(attempts + 1, max_attempts),
    last_error_code = NULLIF($4, ''),
    last_error = NULLIF($5, ''),
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = $6
WHERE id = $1 AND locked_by = $2 AND revision = $3 AND status = 'processing'`

	queryMarkDead = `
UPDATE guliangiam.notification_deliveries
SET status = 'dead',
    attempts = LEAST(attempts + 1, max_attempts),
    dead_at = $6,
    last_error_code = NULLIF($4, ''),
    last_error = NULLIF($5, ''),
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = $6
WHERE id = $1 AND locked_by = $2 AND revision = $3 AND status = 'processing'`

	queryMarkSuppressed = `
UPDATE guliangiam.notification_deliveries
SET status = 'suppressed',
    last_error_code = NULLIF($4, ''),
    last_error = NULLIF($5, ''),
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = $6
WHERE id = $1 AND locked_by = $2 AND revision = $3 AND status = 'processing'`

	queryRequeue = `UPDATE guliangiam.notification_deliveries
SET status = 'pending',
    attempts = 0,
    available_at = $3,
    dead_at = NULL,
    sent_at = NULL,
    last_error_code = NULLIF($4, ''),
    last_error = NULLIF($5, ''),
    locked_by = NULL,
    locked_at = NULL,
    lease_expires_at = NULL,
    revision = revision + 1,
    updated_at = $3
WHERE id = $1 AND organization_id = guliangiam.resolve_org_id($2)
  AND status IN ('dead', 'failed')
RETURNING ` + deliveryColumns

	queryInsertAttempt = `
INSERT INTO guliangiam.notification_delivery_attempts
    (id, organization_id, delivery_id, attempt_no, provider_id, provider_kind,
     status, error_class, provider_message_id, latency_ms, created_at)
VALUES ($1, $2::uuid, $3::uuid, $4, NULLIF($5, '')::uuid, NULLIF($6, ''),
        $7, NULLIF($8, ''), NULLIF($9, ''), $10, $11)
ON CONFLICT (delivery_id, attempt_no) DO NOTHING`

	queryListAttempts = `
SELECT id, organization_id, delivery_id, attempt_no, COALESCE(provider_id::text, ''),
       COALESCE(provider_kind, ''), status, COALESCE(error_class, ''),
       COALESCE(provider_message_id, ''), COALESCE(latency_ms, 0), created_at
FROM guliangiam.notification_delivery_attempts
WHERE organization_id = guliangiam.resolve_org_id($1) AND delivery_id = $2::uuid
ORDER BY attempt_no ASC`

	queryCountByStatus = `
SELECT status, COUNT(*) FROM guliangiam.notification_deliveries
WHERE ($1 = '' OR organization_id = guliangiam.resolve_org_id($1))
GROUP BY status`

	queryListStaleUnknown = `SELECT ` + deliveryColumns + `
FROM guliangiam.notification_deliveries
WHERE status = 'unknown' AND updated_at < $1
ORDER BY updated_at ASC
LIMIT $2`
)

package notificationledger

// 模板查询。templates 承载键（事件/渠道/locale/归属），versions 承载不可变内容。
// MySQL 差异：无 DISTINCT ON，代表版本用 ORDER BY + Go 侧取首条；无 RETURNING。

const (
	templateColumns = `
t.id, COALESCE(t.organization_id, ''), t.scope_organization_id,
t.event_type, t.channel, t.locale, t.created_at, t.updated_at, t.revision`

	templateVersionColumns = `
v.id, v.template_id, COALESCE(v.organization_id, ''), v.scope_organization_id,
v.version, v.status, COALESCE(v.subject_template, ''), v.body_template, v.format,
v.variables_schema, COALESCE(v.sms_provider_template_code, ''), COALESCE(v.link_pattern, ''),
v.checksum, COALESCE(v.reviewed_by, ''), v.published_at, v.retired_at,
v.created_at, v.updated_at, v.revision`

	// queryListTemplates 占位符：organization_id(1)、event_type(2,3)、channel(4,5)、
	// locale(6,7)、status(8,9)、limit(10)、offset(11)。
	queryListTemplates = `SELECT ` + templateColumns + `
FROM notification_templates t
WHERE t.organization_id = ?
  AND (? = '' OR t.event_type = ?)
  AND (? = '' OR t.channel = ?)
  AND (? = '' OR t.locale = ?)
  AND (? = '' OR EXISTS (
        SELECT 1 FROM notification_template_versions v
        WHERE v.template_id = t.id AND v.status = ?))
ORDER BY t.created_at DESC
LIMIT ? OFFSET ?`

	// queryCountTemplates 占位符：9（去掉 limit/offset）。
	queryCountTemplates = `
SELECT COUNT(*) FROM notification_templates t
WHERE t.organization_id = ?
  AND (? = '' OR t.event_type = ?)
  AND (? = '' OR t.channel = ?)
  AND (? = '' OR t.locale = ?)
  AND (? = '' OR EXISTS (
        SELECT 1 FROM notification_template_versions v
        WHERE v.template_id = t.id AND v.status = ?))`

	// queryTemplateRepresentativeVersionsPrefix：MySQL 无 DISTINCT ON，
	// 用 ORDER BY 保证每个 template 的首条即代表版本（published 优先、版本号降序），
	// 由调用方在 Go 侧按 template_id 取第一条。
	queryTemplateRepresentativeVersionsPrefix = `SELECT ` + templateVersionColumns + `
FROM notification_template_versions v
WHERE v.template_id IN (`

	queryTemplateRepresentativeVersionsSuffix = `)
ORDER BY v.template_id, (v.status = 'published') DESC, v.version DESC`

	// queryGetTemplate: id(1), organization_id(2)
	queryGetTemplate = `SELECT ` + templateColumns + `
FROM notification_templates t
WHERE t.id = ? AND t.organization_id = ?`

	// queryListTemplateVersions: template_id(1)
	queryListTemplateVersions = `SELECT ` + templateVersionColumns + `
FROM notification_template_versions v
WHERE v.template_id = ?
ORDER BY v.version DESC`

	// queryInsertTemplate 占位符：8（revision 常量 1）。
	queryInsertTemplate = `
INSERT INTO notification_templates
    (id, organization_id, scope_organization_id, event_type, channel, locale, created_at, updated_at, revision)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1)`

	// queryInsertTemplateVersion 占位符：18（revision 常量 1）。
	queryInsertTemplateVersion = `
INSERT INTO notification_template_versions
    (id, template_id, organization_id, scope_organization_id, version, status,
     subject_template, body_template, format, variables_schema, sms_provider_template_code,
     link_pattern, checksum, reviewed_by, published_at, retired_at, created_at, updated_at, revision)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)`

	// queryGetTemplateVersion: id(1), organization_id(2)；平台版本（organization_id IS NULL）全局可见。
	queryGetTemplateVersion = `SELECT ` + templateVersionColumns + `
FROM notification_template_versions v
WHERE v.id = ?
  AND (v.organization_id IS NULL OR v.organization_id = ?)`

	// queryUpdateDraftVersion 占位符：SET 8 + id(9) + organization_id(10)。
	queryUpdateDraftVersion = `
UPDATE notification_template_versions
SET subject_template = ?, body_template = ?, format = ?,
    variables_schema = ?, sms_provider_template_code = ?,
    link_pattern = ?, checksum = ?, revision = revision + 1, updated_at = ?
WHERE id = ? AND organization_id = ? AND status = 'draft'`

	// queryNextTemplateVersion: template_id(1)
	queryNextTemplateVersion = `
SELECT COALESCE(MAX(version), 0) + 1 FROM notification_template_versions WHERE template_id = ?`

	// queryGetVersionTemplateID: version_id(1)。MySQL 禁止在 UPDATE 的子查询里
	// 引用被更新的表（ERROR 1093），因此下线旧 published 版本改为两步：
	// 先取 template_id，再按 template_id 更新。
	queryGetVersionTemplateID = `
SELECT template_id FROM notification_template_versions WHERE id = ?`

	// queryRetirePublishedForTemplate 占位符：retired_at/updated_at(1,2)、
	// template_id(3)、保留版本 id(4)。
	queryRetirePublishedForTemplate = `
UPDATE notification_template_versions
SET status = 'retired', retired_at = ?, revision = revision + 1, updated_at = ?
WHERE template_id = ? AND status = 'published' AND id <> ?`

	// querySubmitVersion 占位符：updated_at(1)、id(2)、organization_id(3)。
	querySubmitVersion = `
UPDATE notification_template_versions
SET status = 'in_review', revision = revision + 1, updated_at = ?
WHERE id = ? AND organization_id = ? AND status = 'draft'`

	// queryPublishVersion 占位符：published_at/updated_at(1,2)、reviewed_by(3)、
	// id(4)、organization_id(5)。
	queryPublishVersion = `
UPDATE notification_template_versions
SET status = 'published', published_at = ?, retired_at = NULL,
    reviewed_by = ?, revision = revision + 1, updated_at = ?
WHERE id = ? AND organization_id = ? AND status = 'in_review'`

	// queryRetireVersion 占位符：retired_at/updated_at(1,2)、id(3)、organization_id(4)。
	queryRetireVersion = `
UPDATE notification_template_versions
SET status = 'retired', retired_at = ?, revision = revision + 1, updated_at = ?
WHERE id = ? AND organization_id = ? AND status = 'published'`

	// 解析顺序：租户已发布 → 平台已发布。MySQL 用 (published_at IS NULL) 模拟
	// PG 的 NULLS LAST。
	queryFindPublishedTemplate = `SELECT ` + templateVersionColumns + `
FROM notification_template_versions v
JOIN notification_templates t ON t.id = v.template_id
WHERE t.event_type = ? AND t.channel = ? AND t.locale = ?
  AND v.status = 'published'
  AND (t.organization_id IS NULL OR t.organization_id = ?)
ORDER BY (t.organization_id IS NOT NULL) DESC, v.published_at IS NULL, v.published_at DESC
LIMIT 1`
)

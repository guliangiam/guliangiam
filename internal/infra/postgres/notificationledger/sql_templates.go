package notificationledger

// 模板查询。templates 承载键（事件/渠道/locale/归属），versions 承载不可变内容。
const (
	templateColumns = `
t.id, COALESCE(t.organization_id::text, ''), t.scope_organization_id::text,
t.event_type, t.channel, t.locale, t.created_at, t.updated_at, t.revision`

	templateVersionColumns = `
v.id, v.template_id, COALESCE(v.organization_id::text, ''), v.scope_organization_id::text,
v.version, v.status, COALESCE(v.subject_template, ''), v.body_template, v.format,
v.variables_schema, COALESCE(v.sms_provider_template_code, ''), COALESCE(v.link_pattern, ''),
v.checksum, COALESCE(v.reviewed_by, ''), v.published_at, v.retired_at,
v.created_at, v.updated_at, v.revision`

	queryListTemplates = `SELECT ` + templateColumns + `
FROM guliangiam.notification_templates t
WHERE t.organization_id = guliangiam.resolve_org_id($1)
  AND ($2 = '' OR t.event_type = $2)
  AND ($3 = '' OR t.channel = $3)
  AND ($4 = '' OR t.locale = $4)
  AND ($5 = '' OR EXISTS (
        SELECT 1 FROM guliangiam.notification_template_versions v
        WHERE v.template_id = t.id AND v.status = $5))
ORDER BY t.created_at DESC
LIMIT $6 OFFSET $7`

	queryCountTemplates = `
SELECT COUNT(*) FROM guliangiam.notification_templates t
WHERE t.organization_id = guliangiam.resolve_org_id($1)
  AND ($2 = '' OR t.event_type = $2)
  AND ($3 = '' OR t.channel = $3)
  AND ($4 = '' OR t.locale = $4)
  AND ($5 = '' OR EXISTS (
        SELECT 1 FROM guliangiam.notification_template_versions v
        WHERE v.template_id = t.id AND v.status = $5))`

	queryTemplateRepresentativeVersions = `
SELECT DISTINCT ON (v.template_id) ` + templateVersionColumns + `
FROM guliangiam.notification_template_versions v
WHERE v.template_id = ANY($1::uuid[])
ORDER BY v.template_id, (v.status = 'published') DESC, v.version DESC`

	queryGetTemplate = `SELECT ` + templateColumns + `
FROM guliangiam.notification_templates t
WHERE t.id = $1 AND t.organization_id = guliangiam.resolve_org_id($2)`

	queryListTemplateVersions = `SELECT ` + templateVersionColumns + `
FROM guliangiam.notification_template_versions v
WHERE v.template_id = $1
ORDER BY v.version DESC`

	queryInsertTemplate = `
INSERT INTO guliangiam.notification_templates
    (id, organization_id, scope_organization_id, event_type, channel, locale, created_at, updated_at, revision)
VALUES ($1, NULLIF($2, '')::uuid, COALESCE(NULLIF($2, '')::uuid, '00000000-0000-0000-0000-000000000000'::uuid),
        $3, $4, $5, $6, $7, 1)`

	queryInsertTemplateVersion = `
INSERT INTO guliangiam.notification_template_versions
    (id, template_id, organization_id, scope_organization_id, version, status,
     subject_template, body_template, format, variables_schema, sms_provider_template_code,
     link_pattern, checksum, reviewed_by, published_at, retired_at, created_at, updated_at, revision)
VALUES ($1, $2::uuid, NULLIF($3, '')::uuid,
        COALESCE(NULLIF($3, '')::uuid, '00000000-0000-0000-0000-000000000000'::uuid),
        $4, $5, NULLIF($6, ''), $7, $8, $9, NULLIF($10, ''), NULLIF($11, ''), $12,
        NULLIF($13, ''), $14, $15, $16, $17, 1)`

	queryGetTemplateVersion = `SELECT ` + templateVersionColumns + `
FROM guliangiam.notification_template_versions v
WHERE v.id = $1
  AND (v.organization_id IS NULL OR v.organization_id = guliangiam.resolve_org_id($2))`

	queryUpdateDraftVersion = `
UPDATE guliangiam.notification_template_versions
SET subject_template = NULLIF($3, ''), body_template = $4, format = $5,
    variables_schema = $6, sms_provider_template_code = NULLIF($7, ''),
    link_pattern = NULLIF($8, ''), checksum = $9, revision = revision + 1, updated_at = $10
WHERE id = $1 AND organization_id = guliangiam.resolve_org_id($2) AND status = 'draft'`

	queryNextTemplateVersion = `
SELECT COALESCE(MAX(version), 0) + 1 FROM guliangiam.notification_template_versions WHERE template_id = $1`

	querySubmitVersion = `
UPDATE guliangiam.notification_template_versions
SET status = 'in_review', revision = revision + 1, updated_at = $3
WHERE id = $1 AND organization_id = guliangiam.resolve_org_id($2) AND status = 'draft'`

	queryRetirePublishedForTemplate = `
UPDATE guliangiam.notification_template_versions
SET status = 'retired', retired_at = $2, revision = revision + 1, updated_at = $2
WHERE template_id = (SELECT template_id FROM guliangiam.notification_template_versions WHERE id = $1)
  AND status = 'published' AND id <> $1`

	queryPublishVersion = `
UPDATE guliangiam.notification_template_versions
SET status = 'published', published_at = $3, retired_at = NULL,
    reviewed_by = NULLIF($4, ''), revision = revision + 1, updated_at = $3
WHERE id = $1 AND organization_id = guliangiam.resolve_org_id($2) AND status = 'in_review'`

	queryRetireVersion = `
UPDATE guliangiam.notification_template_versions
SET status = 'retired', retired_at = $3, revision = revision + 1, updated_at = $3
WHERE id = $1 AND organization_id = guliangiam.resolve_org_id($2) AND status = 'published'`

	// 解析顺序：租户已发布 → 平台已发布。
	queryFindPublishedTemplate = `SELECT ` + templateVersionColumns + `
FROM guliangiam.notification_template_versions v
JOIN guliangiam.notification_templates t ON t.id = v.template_id
WHERE t.event_type = $1 AND t.channel = $2 AND t.locale = $3
  AND v.status = 'published'
  AND (t.organization_id IS NULL OR t.organization_id = NULLIF($4, '')::uuid)
ORDER BY (t.organization_id IS NOT NULL) DESC, v.published_at DESC NULLS LAST
LIMIT 1`
)

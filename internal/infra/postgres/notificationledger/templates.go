package notificationledger

import (
	"context"
	"encoding/json"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
)

type templateRepo struct{ store *Store }

var _ domain.TemplateRepository = templateRepo{}

func (r templateRepo) List(ctx context.Context, query domain.TemplateListQuery) ([]*domain.TemplateWithVersion, int64, error) {
	pageSize := shared.ClampPageSize(query.PageSize)
	offset := shared.PageOffset(query.Page, pageSize)

	rows, err := r.store.db.Query(ctx, queryListTemplates,
		query.OrganizationID, query.EventType, query.Channel, query.Locale, query.Status, pageSize, offset)
	if err != nil {
		return nil, 0, apperrors.WrapInternal(err, "list notification templates")
	}
	defer rows.Close()

	templates := make([]domain.Template, 0)
	ids := make([]string, 0)
	for rows.Next() {
		row, scanErr := scanTemplate(rows)
		if scanErr != nil {
			return nil, 0, apperrors.WrapInternal(scanErr, "scan notification template")
		}
		templates = append(templates, toTemplate(row))
		ids = append(ids, row.ID)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, 0, apperrors.WrapInternal(rowsErr, "iterate notification templates")
	}

	versions, err := r.representativeVersions(ctx, ids)
	if err != nil {
		return nil, 0, err
	}

	items := make([]*domain.TemplateWithVersion, 0, len(templates))
	for i := range templates {
		items = append(items, &domain.TemplateWithVersion{Template: templates[i], Version: versions[templates[i].ID]})
	}

	var total int64
	if err := r.store.db.QueryRow(ctx, queryCountTemplates,
		query.OrganizationID, query.EventType, query.Channel, query.Locale, query.Status).Scan(&total); err != nil {
		return nil, 0, apperrors.WrapInternal(err, "count notification templates")
	}
	return items, total, nil
}

func (r templateRepo) representativeVersions(ctx context.Context, templateIDs []string) (map[string]*domain.TemplateVersion, error) {
	result := make(map[string]*domain.TemplateVersion, len(templateIDs))
	if len(templateIDs) == 0 {
		return result, nil
	}
	rows, err := r.store.db.Query(ctx, queryTemplateRepresentativeVersions, templateIDs)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "list notification template versions")
	}
	defer rows.Close()
	for rows.Next() {
		row, scanErr := scanTemplateVersion(rows)
		if scanErr != nil {
			return nil, apperrors.WrapInternal(scanErr, "scan notification template version")
		}
		version, mapErr := toTemplateVersion(row)
		if mapErr != nil {
			return nil, mapErr
		}
		result[row.TemplateID] = version
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, apperrors.WrapInternal(rowsErr, "iterate notification template versions")
	}
	return result, nil
}

func (r templateRepo) GetByID(ctx context.Context, organizationID, id string) (*domain.Template, []*domain.TemplateVersion, error) {
	row, err := scanTemplate(r.store.db.QueryRow(ctx, queryGetTemplate, id, organizationID))
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil, apperrors.NewNotFound("notification template not found")
		}
		return nil, nil, apperrors.WrapInternal(err, "get notification template")
	}
	template := toTemplate(row)

	rows, err := r.store.db.Query(ctx, queryListTemplateVersions, id)
	if err != nil {
		return nil, nil, apperrors.WrapInternal(err, "list notification template versions")
	}
	defer rows.Close()
	versions := make([]*domain.TemplateVersion, 0)
	for rows.Next() {
		versionRow, scanErr := scanTemplateVersion(rows)
		if scanErr != nil {
			return nil, nil, apperrors.WrapInternal(scanErr, "scan notification template version")
		}
		version, mapErr := toTemplateVersion(versionRow)
		if mapErr != nil {
			return nil, nil, mapErr
		}
		versions = append(versions, version)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, nil, apperrors.WrapInternal(rowsErr, "iterate notification template versions")
	}
	return &template, versions, nil
}

func (r templateRepo) CreateTemplate(ctx context.Context, template *domain.Template) error {
	_, err := r.store.db.Exec(ctx, queryInsertTemplate,
		template.ID, template.OrganizationID, template.EventType, template.Channel,
		template.Locale, template.CreatedAt, template.UpdatedAt)
	if err != nil {
		return mapWriteError(err, "create notification template")
	}
	return nil
}

func (r templateRepo) CreateVersion(ctx context.Context, version *domain.TemplateVersion) error {
	variables, err := json.Marshal(version.Variables)
	if err != nil {
		return apperrors.WrapInternal(err, "encode notification template variables")
	}
	if len(version.Variables) == 0 {
		variables = []byte("[]")
	}
	_, err = r.store.db.Exec(ctx, queryInsertTemplateVersion,
		version.ID, version.TemplateID, version.OrganizationID, version.Version, version.Status,
		version.SubjectTemplate, version.BodyTemplate, version.Format, variables,
		version.SMSTemplateCode, version.LinkPattern, version.Checksum, version.ReviewedBy,
		version.PublishedAt, version.RetiredAt, version.CreatedAt, version.UpdatedAt)
	if err != nil {
		return mapWriteError(err, "create notification template version")
	}
	return nil
}

func (r templateRepo) GetVersion(ctx context.Context, organizationID, versionID string) (*domain.TemplateVersion, error) {
	row, err := scanTemplateVersion(r.store.db.QueryRow(ctx, queryGetTemplateVersion, versionID, organizationID))
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperrors.NewNotFound("notification template version not found")
		}
		return nil, apperrors.WrapInternal(err, "get notification template version")
	}
	return toTemplateVersion(row)
}

func (r templateRepo) UpdateDraftVersion(ctx context.Context, version *domain.TemplateVersion) error {
	variables, err := json.Marshal(version.Variables)
	if err != nil {
		return apperrors.WrapInternal(err, "encode notification template variables")
	}
	if len(version.Variables) == 0 {
		variables = []byte("[]")
	}
	tag, err := r.store.db.Exec(ctx, queryUpdateDraftVersion,
		version.ID, version.OrganizationID, version.SubjectTemplate, version.BodyTemplate,
		version.Format, variables, version.SMSTemplateCode, version.LinkPattern,
		version.Checksum, time.Now().UTC())
	if err != nil {
		return mapWriteError(err, "update notification template draft")
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewConflict("only draft template versions can be edited")
	}
	return nil
}

func (r templateRepo) NextVersion(ctx context.Context, templateID string) (int, error) {
	var next int
	if err := r.store.db.QueryRow(ctx, queryNextTemplateVersion, templateID).Scan(&next); err != nil {
		return 0, apperrors.WrapInternal(err, "next notification template version")
	}
	return next, nil
}

func (r templateRepo) SubmitVersion(ctx context.Context, organizationID, versionID string) error {
	tag, err := r.store.db.Exec(ctx, querySubmitVersion, versionID, organizationID, time.Now().UTC())
	if err != nil {
		return mapWriteError(err, "submit notification template version")
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewConflict("only draft template versions can be submitted for review")
	}
	return nil
}

func (r templateRepo) PublishVersion(ctx context.Context, organizationID, versionID, reviewedBy string, at time.Time) error {
	// 先下线同模板的旧 published 版本：部分唯一索引只允许一个 published。
	if _, err := r.store.db.Exec(ctx, queryRetirePublishedForTemplate, versionID, at); err != nil {
		return mapWriteError(err, "retire previous notification template version")
	}
	tag, err := r.store.db.Exec(ctx, queryPublishVersion, versionID, organizationID, at, reviewedBy)
	if err != nil {
		return mapWriteError(err, "publish notification template version")
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewConflict("only in_review template versions can be published")
	}
	return nil
}

func (r templateRepo) RetireVersion(ctx context.Context, organizationID, versionID string, at time.Time) error {
	tag, err := r.store.db.Exec(ctx, queryRetireVersion, versionID, organizationID, at)
	if err != nil {
		return mapWriteError(err, "retire notification template version")
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewConflict("only published template versions can be retired")
	}
	return nil
}

func (r templateRepo) FindPublished(ctx context.Context, lookup domain.TemplateLookup) (*domain.TemplateVersion, error) {
	row, err := scanTemplateVersion(r.store.db.QueryRow(ctx, queryFindPublishedTemplate,
		lookup.EventType, lookup.Channel, lookup.Locale, lookup.OrganizationID))
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, apperrors.WrapInternal(err, "resolve published notification template")
	}
	return toTemplateVersion(row)
}

func scanTemplate(scanner interface{ Scan(dest ...any) error }) (templateRow, error) {
	var row templateRow
	err := scanner.Scan(&row.ID, &row.OrganizationID, &row.ScopeOrganizationID,
		&row.EventType, &row.Channel, &row.Locale, &row.CreatedAt, &row.UpdatedAt, &row.Revision)
	return row, err
}

func scanTemplateVersion(scanner interface{ Scan(dest ...any) error }) (templateVersionRow, error) {
	var row templateVersionRow
	err := scanner.Scan(
		&row.ID, &row.TemplateID, &row.OrganizationID, &row.ScopeOrganizationID,
		&row.Version, &row.Status, &row.SubjectTemplate, &row.BodyTemplate, &row.Format,
		&row.VariablesSchema, &row.SMSTemplateCode, &row.LinkPattern, &row.Checksum,
		&row.ReviewedBy, &row.PublishedAt, &row.RetiredAt, &row.CreatedAt, &row.UpdatedAt, &row.Revision,
	)
	return row, err
}

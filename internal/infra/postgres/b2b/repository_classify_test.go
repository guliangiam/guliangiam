package b2b

import (
	stderrors "errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"

	domain "github.com/guliangiam/guliangiam/internal/domain/b2b"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// F8：认领域名时若路径上的组织不存在，organization_domains 的 organization_id
// 外键以 23503 失败 → 目标资源缺失 404；重复域名仍是 409。

func TestClassifyCreateError_OrganizationForeignKeyIsNotFound(t *testing.T) {
	err := &pgconn.PgError{Code: "23503", ConstraintName: orgForeignKeyConstraint}
	d := &domain.OrganizationDomain{Domain: "e2e-missing.example.com", OrganizationID: "11111111-1111-7111-8111-111111111111"}

	got := classifyCreateError(err, d)

	appErr := apperrors.FromError(got)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
	assert.Equal(t, "organization not found", appErr.Message)
}

func TestClassifyCreateError_DuplicateDomainIsAlreadyExists(t *testing.T) {
	err := &pgconn.PgError{Code: "23505", ConstraintName: "uq_org_domain"}
	d := &domain.OrganizationDomain{Domain: "taken.example.com", OrganizationID: "org-1"}

	got := classifyCreateError(err, d)

	assert.Equal(t, apperrors.CodeAlreadyExists, apperrors.FromError(got).Code)
}

func TestClassifyCreateError_OtherErrorsPassThrough(t *testing.T) {
	original := stderrors.New("connection reset")
	d := &domain.OrganizationDomain{Domain: "x.example.com", OrganizationID: "org-1"}

	got := classifyCreateError(original, d)

	assert.Same(t, original, got)
}

func TestClassifyCreateError_NilIsNil(t *testing.T) {
	assert.NoError(t, classifyCreateError(nil, &domain.OrganizationDomain{}))
}

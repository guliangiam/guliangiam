package privacy

import (
	"context"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/privacy"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// F7：GET /api/v1/privacy/consents 在干净库稳定 500，根因是 subjectId 缺失时
// 空串被原样投给仓储的 `$3::uuid`，PostgreSQL 抛 22P02 后被包装成 internal。
// 以下用例锁住「空库/正常/异常」三类分支的裁决位置（app 层）。

func consentListNow() time.Time {
	return time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
}

// 空数据分支：不传 subjectId（干净库最常见的调用形态）→ 仓储返回空集 → 无错误。
func TestConsentList_WithoutSubjectListsWholeOrganization(t *testing.T) {
	repo := &fakeConsentRepo{}
	svc, _ := newConsentService(repo, consentListNow())

	records, err := svc.List(context.Background(), ListConsentsQuery{
		OrganizationID: "org-1",
		SubjectType:    "user",
		Limit:          10,
	})

	require.NoError(t, err)
	assert.Empty(t, records)
	assert.Equal(t, "org-1", repo.listOrg)
	assert.Equal(t, "", repo.listQuery.SubjectID, "空 subjectId 必须原样透传，由仓储走租户级列表")
	assert.Equal(t, 10, repo.listQuery.Limit)
}

// 正常分支：带 subjectId 时按版本链返回。
func TestConsentList_WithSubjectReturnsVersionChain(t *testing.T) {
	subjectID := "6a1d3a8e-8f1b-7c2d-9e3f-0a1b2c3d4e5f"
	repo := &fakeConsentRepo{listItems: []*domain.ConsentRecord{
		{ID: "consent-2", SubjectID: subjectID, Purpose: "marketing", Version: 2},
		{ID: "consent-1", SubjectID: subjectID, Purpose: "marketing", Version: 1},
	}}
	svc, _ := newConsentService(repo, consentListNow())

	records, err := svc.List(context.Background(), ListConsentsQuery{
		OrganizationID: "org-1",
		SubjectType:    "user",
		SubjectID:      subjectID,
		Purpose:        "marketing",
	})

	require.NoError(t, err)
	require.Len(t, records, 2)
	assert.Equal(t, subjectID, repo.listQuery.SubjectID)
	assert.Equal(t, "marketing", repo.listQuery.Purpose)
}

// 异常分支：subjectId 非 UUID 是「query 可解析但格式违反规则」的语义校验，
// 必须在进入 SQL 前落成 422（而不是 22P02 → 500，也不是请求无法解析的 400），
// 且 meta 携带 field/value/reason/format 供 HTTP 层序列化到 error.details。
func TestConsentList_NonUUIDSubjectIsUnprocessableEntity(t *testing.T) {
	repo := &fakeConsentRepo{}
	svc, _ := newConsentService(repo, consentListNow())

	records, err := svc.List(context.Background(), ListConsentsQuery{
		OrganizationID: "org-1",
		SubjectType:    "user",
		SubjectID:      "not-a-uuid",
	})

	require.Error(t, err)
	assert.Nil(t, records)
	appErr := apperrors.FromError(err)
	require.NotNil(t, appErr)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
	assert.Equal(t, "subjectId", appErr.Meta["field"])
	assert.Equal(t, "not-a-uuid", appErr.Meta["value"])
	assert.Equal(t, "subject_id_must_be_uuid", appErr.Meta["reason"])
	assert.Equal(t, "uuid", appErr.Meta["format"])
	assert.Empty(t, repo.calls, "参数非法时不得触达仓储")
}

// 异常分支：缺少组织上下文是 400，不是 500。
func TestConsentList_MissingOrganizationIsInvalidArgument(t *testing.T) {
	repo := &fakeConsentRepo{}
	svc, _ := newConsentService(repo, consentListNow())

	_, err := svc.List(context.Background(), ListConsentsQuery{SubjectType: "user"})

	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
	assert.Empty(t, repo.calls)
}

// 异常分支：仓储错误原样上抛（保持既有 500 语义），不得被吞成空列表。
func TestConsentList_RepositoryErrorPropagates(t *testing.T) {
	repo := &fakeConsentRepo{listErr: apperrors.NewInternal("db unavailable")}
	svc, _ := newConsentService(repo, consentListNow())

	_, err := svc.List(context.Background(), ListConsentsQuery{OrganizationID: "org-1", SubjectType: "user"})

	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInternal, apperrors.FromError(err).Code)
}

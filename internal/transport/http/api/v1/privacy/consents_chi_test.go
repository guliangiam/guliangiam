package privacy

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	appprivacy "github.com/guliangiam/guliangiam/internal/app/privacy"
	domain "github.com/guliangiam/guliangiam/internal/domain/privacy"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	httperr "github.com/guliangiam/guliangiam/internal/platform/http"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// F7 的 HTTP 契约：GET /api/v1/privacy/consents 在干净库必须 200 + items: []，
// 参数非法是 400 invalid_argument，仓储故障仍是 500。

type fakeConsentRepo struct {
	items    []*domain.ConsentRecord
	err      error
	gotOrg   string
	gotQuery domain.ConsentQuery
	calls    int
}

func (f *fakeConsentRepo) List(ctx context.Context, organizationID string, query domain.ConsentQuery) ([]*domain.ConsentRecord, error) {
	f.calls++
	f.gotOrg = organizationID
	f.gotQuery = query
	if f.err != nil {
		return nil, f.err
	}
	return f.items, nil
}

func (f *fakeConsentRepo) LockSubject(ctx context.Context, organizationID, subjectType, subjectID, purpose string) error {
	return nil
}

func (f *fakeConsentRepo) Latest(ctx context.Context, organizationID, subjectType, subjectID, purpose string) (*domain.ConsentRecord, error) {
	return nil, apperrors.NewNotFound("consent record not found")
}

func (f *fakeConsentRepo) Create(ctx context.Context, record *domain.ConsentRecord) error { return nil }

func (f *fakeConsentRepo) WithdrawLatest(ctx context.Context, organizationID, subjectType, subjectID, purpose string, at time.Time) (*domain.ConsentRecord, error) {
	return nil, apperrors.NewNotFound("no active consent to withdraw")
}

func newConsentsTestRouter(consents *fakeConsentRepo) chi.Router {
	runner := fakePrivacyRunner{repo: newFakeDsarRepo(), consents: consents}
	service := appprivacy.NewService(clock.SystemClock{}, platformuuid.V7Generator{}, runner)
	consentService := appprivacy.NewConsentService(clock.SystemClock{}, platformuuid.V7Generator{}, runner)
	router := chi.NewRouter()
	RegisterChiRoutes(router, Handler{Service: service, Consent: consentService})
	return router
}

type consentListEnvelope struct {
	Items []ConsentRecordResponse `json:"items"`
	Page  struct {
		Page     int   `json:"page"`
		PageSize int   `json:"pageSize"`
		Total    int64 `json:"total"`
	} `json:"page"`
}

func decodeConsentList(t *testing.T, body []byte) consentListEnvelope {
	t.Helper()
	var envelope consentListEnvelope
	require.NoError(t, json.Unmarshal(body, &envelope), string(body))
	return envelope
}

// 干净库：没有任何同意记录，也必须 200 且 items 是空数组（不是 null）。
func TestPrivacyRoutes_ListConsentsEmptyDatabase(t *testing.T) {
	consents := &fakeConsentRepo{}
	router := newConsentsTestRouter(consents)

	recorder := doRequest(t, router, http.MethodGet, "/api/v1/privacy/consents?page=1&pageSize=10", "")

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var payload map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	items, ok := payload["items"].([]any)
	require.True(t, ok, "items 必须是数组: %s", recorder.Body.String())
	assert.Empty(t, items)
	envelope := decodeConsentList(t, recorder.Body.Bytes())
	assert.Equal(t, 1, envelope.Page.Page)
	assert.Equal(t, 10, envelope.Page.PageSize, "envelope 必须报告真实生效的页大小")
	assert.Equal(t, "org-1", consents.gotOrg)
	assert.Equal(t, "", consents.gotQuery.SubjectID)
}

// 正常分支：带 subjectId 命中记录。
func TestPrivacyRoutes_ListConsentsWithSubject(t *testing.T) {
	subjectID := "6a1d3a8e-8f1b-7c2d-9e3f-0a1b2c3d4e5f"
	grantedAt := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	consents := &fakeConsentRepo{items: []*domain.ConsentRecord{{
		ID: "consent-1", OrganizationID: "org-1", SubjectType: domain.SubjectTypeUser,
		SubjectID: subjectID, Purpose: "marketing", Version: 1, GrantedAt: grantedAt,
		CreatedAt: grantedAt, UpdatedAt: grantedAt, Revision: 1,
	}}}
	router := newConsentsTestRouter(consents)

	recorder := doRequest(t, router, http.MethodGet,
		"/api/v1/privacy/consents?page=1&pageSize=10&subjectId="+subjectID, "")

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	envelope := decodeConsentList(t, recorder.Body.Bytes())
	require.Len(t, envelope.Items, 1)
	assert.Equal(t, subjectID, envelope.Items[0].SubjectID)
	assert.Equal(t, subjectID, consents.gotQuery.SubjectID)
}

// 异常分支：subjectId 非法是可解析 query 违反 UUID 格式规则 → 422
// unprocessable_entity + 字段级 details（不得落到 SQL 的 22P02，也不回 400）。
func TestPrivacyRoutes_ListConsentsInvalidSubject(t *testing.T) {
	consents := &fakeConsentRepo{}
	router := newConsentsTestRouter(consents)

	recorder := doRequest(t, router, http.MethodGet, "/api/v1/privacy/consents?subjectId=not-a-uuid", "")

	require.Equal(t, http.StatusUnprocessableEntity, recorder.Code, recorder.Body.String())
	var payload httperr.ErrorResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	assert.Equal(t, string(apperrors.CodeUnprocessableEntity), payload.Error.Code)
	require.NotNil(t, payload.Error.Details)
	assert.Equal(t, "subjectId", payload.Error.Details["field"])
	assert.Equal(t, "not-a-uuid", payload.Error.Details["value"])
	assert.Equal(t, "subject_id_must_be_uuid", payload.Error.Details["reason"])
	assert.Equal(t, "uuid", payload.Error.Details["format"])
	assert.Zero(t, consents.calls, "参数非法时不得触达仓储")
}

// 异常分支：仓储故障保持 500 + 固定 internal 文案（不回显驱动错误）。
func TestPrivacyRoutes_ListConsentsRepositoryFailureIsInternal(t *testing.T) {
	consents := &fakeConsentRepo{err: apperrors.NewInternal("db unavailable")}
	router := newConsentsTestRouter(consents)

	recorder := doRequest(t, router, http.MethodGet, "/api/v1/privacy/consents", "")

	require.Equal(t, http.StatusInternalServerError, recorder.Code, recorder.Body.String())
	var payload httperr.ErrorResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	assert.Equal(t, string(apperrors.CodeInternal), payload.Error.Code)
	assert.NotContains(t, recorder.Body.String(), "db unavailable")
}

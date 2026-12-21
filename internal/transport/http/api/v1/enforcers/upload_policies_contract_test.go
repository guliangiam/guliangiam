package enforcers

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	apppkg "github.com/guliangiam/guliangiam/internal/app/enforcers"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/enforcers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	httperr "github.com/guliangiam/guliangiam/internal/platform/http"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// F8：POST /api/v1/enforcers/{id}/upload-policies 的 404/400 契约。
// 修复前：不存在的 enforcer + 非 multipart 请求体 → ParseMultipartForm 的原始
// *http.ProtocolError 直达 route.WriteError → 500。正确契约是路径资源不存在
// 先落 404，资源存在但请求体不是 multipart 才落 400。

const (
	uploadOrgID     = "11111111-1111-7111-8111-111111111111"
	uploadEnforcer  = "22222222-2222-7222-8222-222222222222"
	uploadMissingID = "33333333-3333-7333-8333-333333333333"
)

type uploadEnforcerRepo struct {
	domain.Repository
	enforcer *domain.Enforcer
}

func (r *uploadEnforcerRepo) GetByIDForOrganization(ctx context.Context, id, organizationID string) (*domain.Enforcer, error) {
	if r.enforcer == nil || r.enforcer.ID != id || r.enforcer.OrganizationID != organizationID {
		return nil, apperrors.NewNotFound("enforcer not found")
	}
	return r.enforcer, nil
}

type uploadUoW struct {
	appuow.InfraUoW
	repo domain.Repository
}

func (u *uploadUoW) Enforcers() domain.Repository { return u.repo }

func newUploadRouter(repo *uploadEnforcerRepo) chi.Router {
	router := chi.NewRouter()
	RegisterChiRoutes(router, Handler{Service: apppkg.Service{UOW: &uploadUoW{repo: repo}}})
	return router
}

func uploadRequest(t *testing.T, router chi.Router, enforcerID string, body *bytes.Buffer, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/enforcers/"+enforcerID+"/upload-policies", body)
	request.Header.Set("Content-Type", contentType)
	request = request.WithContext(tenantctx.WithTenantScope(
		request.Context(), uploadOrgID, "built-in", tenantctx.TenantFilterStrict,
	))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

// 不存在的 enforcer + JSON 请求体 → 404（不再被 ParseMultipartForm 抢先成 500）。
func TestEnforcersUploadPolicies_MissingEnforcerIs404(t *testing.T) {
	router := newUploadRouter(&uploadEnforcerRepo{})

	recorder := uploadRequest(t, router, uploadMissingID,
		bytes.NewBufferString(`{"policies":""}`), "application/json")

	require.Equal(t, http.StatusNotFound, recorder.Code, recorder.Body.String())
	var payload httperr.ErrorResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	assert.Equal(t, string(apperrors.CodeNotFound), payload.Error.Code)
}

// 存在的 enforcer + 非 multipart 请求体 → 400 invalid_argument。
func TestEnforcersUploadPolicies_NonMultipartBodyIs400(t *testing.T) {
	router := newUploadRouter(&uploadEnforcerRepo{enforcer: &domain.Enforcer{
		ID: uploadEnforcer, OrganizationID: uploadOrgID, Name: "e2e", IsEnabled: true,
	}})

	recorder := uploadRequest(t, router, uploadEnforcer,
		bytes.NewBufferString(`{"policies":""}`), "application/json")

	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	var payload httperr.ErrorResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	assert.Equal(t, string(apperrors.CodeInvalidArgument), payload.Error.Code)
}

// 存在的 enforcer + multipart 但缺少 file 字段 → 400 invalid_argument。
func TestEnforcersUploadPolicies_MissingFileFieldIs400(t *testing.T) {
	router := newUploadRouter(&uploadEnforcerRepo{enforcer: &domain.Enforcer{
		ID: uploadEnforcer, OrganizationID: uploadOrgID, Name: "e2e", IsEnabled: true,
	}})
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("note", "no file"))
	require.NoError(t, writer.Close())

	recorder := uploadRequest(t, router, uploadEnforcer, &body, writer.FormDataContentType())

	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	var payload httperr.ErrorResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	assert.Equal(t, string(apperrors.CodeInvalidArgument), payload.Error.Code)
}

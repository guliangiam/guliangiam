package actions

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	appactions "github.com/guliangiam/guliangiam/internal/app/actions"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/actions"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	httperr "github.com/guliangiam/guliangiam/internal/platform/http"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// F8：POST /api/v1/actions/{actionId}/versions 的 400/404 契约。
// 反序（先解码请求体、后查找资源）会把「合法但不存在」渲染成 400 或 500；
// 正确契约是：路径资源不存在 → 404 not_found，资源存在但请求体不合法 → 400。

const (
	contractOrgID    = "11111111-1111-7111-8111-111111111111"
	contractActionID = "22222222-2222-7222-8222-222222222222"
	contractMissing  = "33333333-3333-7333-8333-333333333333"
)

type contractActionsRepo struct {
	domain.Repository
	action *domain.Action
}

func (r *contractActionsRepo) Get(ctx context.Context, id, organizationID string) (*domain.Action, error) {
	if r.action == nil {
		return nil, sql.ErrNoRows
	}
	return r.action, nil
}

type contractUoW struct {
	appuow.UnitOfWork
	repo domain.Repository
}

func (u *contractUoW) Actions() domain.Repository { return u.repo }

func (u *contractUoW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

type contractUUID struct{}

func (contractUUID) NewString() (string, error) { return "44444444-4444-7444-8444-444444444444", nil }

type contractClock struct{}

func (contractClock) Now() time.Time { return time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC) }

func newContractRouter(repo *contractActionsRepo) chi.Router {
	service := appactions.NewService(&contractUoW{repo: repo}, contractUUID{}, contractClock{})
	router := chi.NewRouter()
	RegisterChiRoutes(router, Handler{Service: service})
	return router
}

func contractRequest(router chi.Router, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(tenantctx.WithTenantScope(
		request.Context(), contractOrgID, "built-in", tenantctx.TenantFilterStrict,
	))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func liveAction() *domain.Action {
	stamp := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	return &domain.Action{
		ID:             contractActionID,
		OrganizationID: contractOrgID,
		Name:           "e2e-action",
		TriggerType:    domain.TriggerPreLogin,
		Status:         domain.ActionStatusActive,
		CreatedAt:      stamp,
		UpdatedAt:      stamp,
		Revision:       1,
	}
}

// 不存在的 action + 契约外请求体 → 必须 404（不能被 DisallowUnknownFields 抢先成 400）。
func TestActionsPublishVersion_MissingActionIs404(t *testing.T) {
	router := newContractRouter(&contractActionsRepo{})

	recorder := contractRequest(router, http.MethodPost,
		"/api/v1/actions/"+contractMissing+"/versions", `{"version":"1.0.0","definition":{}}`)

	require.Equal(t, http.StatusNotFound, recorder.Code, recorder.Body.String())
	var payload httperr.ErrorResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	assert.Equal(t, string(apperrors.CodeNotFound), payload.Error.Code)
	assert.Equal(t, "action not found", payload.Error.Message)
}

// 错误响应不得夹带自定义字段：顶层只允许 error/requestId/traceId，
// error 只允许既有契约字段。
func TestActionsPublishVersion_ErrorEnvelopeHasNoExtraFields(t *testing.T) {
	router := newContractRouter(&contractActionsRepo{})

	recorder := contractRequest(router, http.MethodPost,
		"/api/v1/actions/"+contractMissing+"/versions", `{}`)

	require.Equal(t, http.StatusNotFound, recorder.Code, recorder.Body.String())
	var envelope map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
	for key := range envelope {
		assert.Contains(t, []string{"error", "requestId", "traceId"}, key)
	}
	var errBody map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(envelope["error"], &errBody))
	for key := range errBody {
		assert.Contains(t, []string{"code", "message", "messageKey", "details", "meta"}, key)
	}
}

// 存在的 action + 非法请求体 → 400 invalid_argument（400 分支仍然生效）。
func TestActionsPublishVersion_InvalidBodyOnExistingActionIs400(t *testing.T) {
	router := newContractRouter(&contractActionsRepo{action: liveAction()})

	recorder := contractRequest(router, http.MethodPost,
		"/api/v1/actions/"+contractActionID+"/versions", `{"version":"1.0.0","definition":{}}`)

	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	var payload httperr.ErrorResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	assert.Equal(t, string(apperrors.CodeInvalidArgument), payload.Error.Code)
}

// GET /actions/{id} 同一契约：不存在 → 404。
func TestActionsGet_MissingActionIs404(t *testing.T) {
	router := newContractRouter(&contractActionsRepo{})

	recorder := contractRequest(router, http.MethodGet, "/api/v1/actions/"+contractMissing, "")

	require.Equal(t, http.StatusNotFound, recorder.Code, recorder.Body.String())
}

// 正常分支：存在的 action 可读，且响应是 DTO 而非错误信封。
func TestActionsGet_ExistingAction(t *testing.T) {
	router := newContractRouter(&contractActionsRepo{action: liveAction()})

	recorder := contractRequest(router, http.MethodGet, "/api/v1/actions/"+contractActionID, "")

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var action appactions.ActionDTO
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &action))
	assert.Equal(t, contractActionID, action.ID)
}

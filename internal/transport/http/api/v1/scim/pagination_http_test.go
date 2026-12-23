package scim

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"

	appscim "github.com/guliangiam/guliangiam/internal/app/scim"
	uowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	domainusers "github.com/guliangiam/guliangiam/internal/domain/users"
	usermock "github.com/guliangiam/guliangiam/internal/domain/users/mock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

type scimListEnvelope struct {
	TotalResults int              `json:"totalResults"`
	StartIndex   int              `json:"startIndex"`
	ItemsPerPage int              `json:"itemsPerPage"`
	Schemas      []string         `json:"schemas"`
	Resources    []map[string]any `json:"Resources"`
}

func newPaginationHandler(t *testing.T, ctrl *gomock.Controller) (*Handler, *uowmock.AuditUnitOfWork) {
	t.Helper()
	uow := uowmock.NewAuditUnitOfWork(ctrl)
	return &Handler{ScimService: appscim.Service{Clock: clock.SystemClock{}, UOW: uow}}, uow
}

func scimPaginationRequest(target string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	return r.WithContext(tenantctx.WithTenantScope(r.Context(), "org-1", "", tenantctx.TenantFilterStrict))
}

// TestListUsersHTTP_PaginationEnvelope verifies the SCIM 2.0 ListResponse
// envelope across a normal page, the explicit count=0 zero-resource projection
// and an out-of-range startIndex.
func TestListUsersHTTP_PaginationEnvelope(t *testing.T) {
	t.Run("normal page echoes total and page size", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		h, uow := newPaginationHandler(t, ctrl)
		userRepo := usermock.NewMockRepository(ctrl)
		uow.EXPECT().Users().Return(userRepo)
		userRepo.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, q domainusers.ListQuery) ([]*domainusers.User, int64, error) {
				assert.Equal(t, 0, q.Offset)
				assert.Equal(t, 2, q.PageSize)
				return []*domainusers.User{{ID: "u-1", Username: "alice"}, {ID: "u-2", Username: "bob"}}, int64(5), nil
			})

		w := httptest.NewRecorder()
		h.ListUsers(w, scimPaginationRequest("/scim/v2/Users?startIndex=1&count=2"))

		require.Equal(t, http.StatusOK, w.Code)
		var body scimListEnvelope
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, 5, body.TotalResults)
		assert.Equal(t, 1, body.StartIndex)
		assert.Equal(t, 2, body.ItemsPerPage)
		require.Len(t, body.Resources, 2)
		assert.Equal(t, "u-1", body.Resources[0]["id"])
	})

	t.Run("explicit count=0 returns totalResults with no resources", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		h, uow := newPaginationHandler(t, ctrl)
		userRepo := usermock.NewMockRepository(ctrl)
		uow.EXPECT().Users().Return(userRepo)
		userRepo.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, q domainusers.ListQuery) ([]*domainusers.User, int64, error) {
				assert.Equal(t, 1, q.PageSize, "rows are fetched minimally then discarded")
				return []*domainusers.User{{ID: "u-1", Username: "alice"}}, int64(5), nil
			})

		w := httptest.NewRecorder()
		h.ListUsers(w, scimPaginationRequest("/scim/v2/Users?count=0"))

		require.Equal(t, http.StatusOK, w.Code)
		var body scimListEnvelope
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, 5, body.TotalResults, "totalResults still reports the filtered match count")
		assert.Equal(t, 1, body.StartIndex, "omitted startIndex defaults to 1")
		assert.Equal(t, 0, body.ItemsPerPage)
		assert.Empty(t, body.Resources)
		assert.NotContains(t, w.Body.String(), `"Resources"`)
	})

	t.Run("startIndex beyond total returns empty page but echoes index", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		h, uow := newPaginationHandler(t, ctrl)
		userRepo := usermock.NewMockRepository(ctrl)
		uow.EXPECT().Users().Return(userRepo)
		userRepo.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, q domainusers.ListQuery) ([]*domainusers.User, int64, error) {
				assert.Equal(t, 999, q.Offset)
				return []*domainusers.User{}, int64(1), nil
			})

		w := httptest.NewRecorder()
		h.ListUsers(w, scimPaginationRequest("/scim/v2/Users?startIndex=1000&count=100"))

		require.Equal(t, http.StatusOK, w.Code)
		var body scimListEnvelope
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, 1, body.TotalResults)
		assert.Equal(t, 1000, body.StartIndex)
		assert.Equal(t, 0, body.ItemsPerPage)
		assert.Empty(t, body.Resources)
	})

	t.Run("negative count keeps the strict 400 SCIM error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		h, _ := newPaginationHandler(t, ctrl)

		w := httptest.NewRecorder()
		h.ListUsers(w, scimPaginationRequest("/scim/v2/Users?count=-1"))

		require.Equal(t, http.StatusBadRequest, w.Code)
		var errBody map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &errBody))
		assert.Equal(t, "400", errBody["status"])
	})
}

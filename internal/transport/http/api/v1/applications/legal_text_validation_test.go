package applications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appuowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	domain "github.com/guliangiam/guliangiam/internal/domain/applications"
	apprepoMock "github.com/guliangiam/guliangiam/internal/domain/applications/mock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// Legal text is HTML body content, not a 255-character URL. These HTTP cases
// pin both sides of the V28 contract: ordinary long bodies pass validation and
// reach the repository, while over-limit bodies fail before any DB access with
// the field/max metadata used by the form shell.
func TestCreateApplication_LegalTextContractHTTP(t *testing.T) {
	t.Run("long_terms_and_privacy_reach_repository", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		uow, repo := newLegalTextUOW(ctrl)

		terms := "<h1>Terms</h1><p>" + strings.Repeat("terms body ", 300) + "</p>"
		privacy := "<h1>Privacy</h1><p>" + strings.Repeat("privacy body ", 300) + "</p>"
		var persisted *domain.Application
		repo.EXPECT().GetByOrganizationAndSlug(gomock.Any(), tenantRegressionSessionOrg, "legal-long").
			Return(nil, apperrors.NewNotFound("application not found"))
		repo.EXPECT().HasDeletedWithOrgAndSlug(gomock.Any(), tenantRegressionSessionOrg, "legal-long").
			Return(false, nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, application *domain.Application) error {
				persisted = application
				return nil
			},
		)

		body, err := json.Marshal(map[string]any{
			"slug": "legal-long", "displayName": "Legal Long", "status": "active",
			"tokenEndpointAuthMethod": "none", "grantTypes": []string{"authorization_code"},
			"termsOfUse": terms, "privacyPolicy": privacy,
		})
		require.NoError(t, err)
		recorder := httptest.NewRecorder()
		tenantRegressionRouter(uow).ServeHTTP(recorder, tenantRegressionRequest(
			http.MethodPost, "/api/v1/applications", string(body)))

		require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
		require.NotNil(t, persisted)
		assert.Equal(t, terms, persisted.TermsOfUse)
		assert.Equal(t, privacy, persisted.PrivacyPolicy)
	})

	t.Run("over_limit_returns_422_before_repository", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		uow, _ := newLegalTextUOW(ctrl)
		// No repository expectation: validation must reject before the transaction.

		body, err := json.Marshal(map[string]any{
			"slug": "legal-too-long", "displayName": "Legal Too Long", "status": "active",
			"termsOfUse": strings.Repeat("x", 100_001),
		})
		require.NoError(t, err)
		recorder := httptest.NewRecorder()
		tenantRegressionRouter(uow).ServeHTTP(recorder, tenantRegressionRequest(
			http.MethodPost, "/api/v1/applications", string(body)))

		assertLegalTextFieldError(t, recorder, "termsOfUse")
	})
}

func TestPatchApplication_OverLimitLegalTextReturns422(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow, _ := newLegalTextUOW(ctrl)
	// No GetByIDForOrganization expectation: validation happens before the tx.

	body, err := json.Marshal(map[string]any{
		"privacyPolicy": strings.Repeat("p", 100_001),
	})
	require.NoError(t, err)
	recorder := httptest.NewRecorder()
	tenantRegressionRouter(uow).ServeHTTP(recorder, tenantRegressionRequest(
		http.MethodPatch, "/api/v1/applications/app-legal", string(body)))

	assertLegalTextFieldError(t, recorder, "privacyPolicy")
}

func newLegalTextUOW(ctrl *gomock.Controller) (*appuowmock.AuditUnitOfWork, *apprepoMock.MockRepository) {
	uow := appuowmock.NewAuditUnitOfWork(ctrl)
	repo := apprepoMock.NewMockRepository(ctrl)
	uow.EXPECT().Applications().Return(repo).AnyTimes()
	uow.EXPECT().WithinTransaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
			return fn(ctx, uow)
		},
	).AnyTimes()
	return uow, repo
}

func assertLegalTextFieldError(t *testing.T, recorder *httptest.ResponseRecorder, field string) {
	t.Helper()
	require.Equal(t, http.StatusUnprocessableEntity, recorder.Code, recorder.Body.String())
	var response struct {
		Error struct {
			Code string         `json:"code"`
			Meta map[string]any `json:"meta"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	assert.Equal(t, "unprocessable_entity", response.Error.Code)
	assert.Equal(t, field, response.Error.Meta["field"])
	assert.EqualValues(t, 100_000, response.Error.Meta["max"])
}

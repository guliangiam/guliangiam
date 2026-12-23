package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	audituow "github.com/guliangiam/guliangiam/internal/app/uow/mock"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appauth "github.com/guliangiam/guliangiam/internal/app/auth"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type logoutStubSessionRepo struct {
	sessiondomain.Repository
	session   *sessiondomain.Session
	revokeErr error
	lookupErr error
}

func (r logoutStubSessionRepo) GetByID(_ context.Context, _ string) (*sessiondomain.Session, error) {
	if r.lookupErr != nil {
		return nil, r.lookupErr
	}
	if r.session != nil {
		return r.session, nil
	}
	return nil, apperrors.NewNotFound("session not found")
}

func (r logoutStubSessionRepo) GetByTokenHash(ctx context.Context, tokenHash string) (*sessiondomain.Session, error) {
	if r.lookupErr != nil {
		return nil, r.lookupErr
	}
	if r.session != nil {
		if r.session.TokenHash == "" {
			r.session.TokenHash = appauth.HashSessionCredential(tokenHash)
		}
		return r.session, nil
	}
	return nil, apperrors.NewNotFound("session not found")
}

func (r logoutStubSessionRepo) Revoke(_ context.Context, _ string, _ time.Time) error {
	return r.revokeErr
}

type logoutStubUOW struct {
	audituow.AuditUOW
	sessions sessiondomain.Repository
	orgs     orgdomain.Repository
}

func (u logoutStubUOW) Sessions() sessiondomain.Repository { return u.sessions }
func (u logoutStubUOW) Organizations() orgdomain.Repository {
	if u.orgs != nil {
		return u.orgs
	}
	return &logoutStubOrgRepo{}
}
func (u *logoutStubUOW) WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func newLogoutStubRouter(repo logoutStubSessionRepo) chi.Router {
	router := chi.NewRouter()
	RegisterChiRoutes(router, Handler{Service: &appauth.Service{
		Clock: clock.SystemClock{},
		UOW:   &logoutStubUOW{sessions: repo},
	}})
	return router
}

// TestLogoutEndpoint_DependencyFailureIsNotReportedAsSuccess pins BE-06 at the
// transport face: a revoke failure answers 5xx and keeps the session cookie,
// instead of swallowing the error, clearing the cookie and claiming logged_out.
func TestLogoutEndpoint_DependencyFailureIsNotReportedAsSuccess(t *testing.T) {
	router := newLogoutStubRouter(logoutStubSessionRepo{
		session: &sessiondomain.Session{
			ID: "sess-001", UserID: "user-001", OrganizationID: "org-1",
			SessionState: sessiondomain.StateActive,
			ExpiresAt:    time.Now().Add(time.Hour), LastSeenAt: time.Now(),
		},
		revokeErr: apperrors.NewInternal("database error"),
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "sess-001"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	for _, cookie := range rec.Result().Cookies() {
		assert.NotEqual(t, SessionCookieName, cookie.Name,
			"a failed logout must not clear the cookie of a still-live session")
	}
}

// TestLogoutEndpoint_MissingSessionStaysIdempotent keeps the repeat-visit
// contract: an absent session is success, and the cookie is cleared.
func TestLogoutEndpoint_MissingSessionStaysIdempotent(t *testing.T) {
	router := newLogoutStubRouter(logoutStubSessionRepo{})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "sess-missing"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var cleared bool
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == SessionCookieName && cookie.MaxAge < 0 {
			cleared = true
		}
	}
	assert.True(t, cleared, "the session cookie must be cleared on success")
}

// 回归（ADR-040 复核）：登出是终态清理，不能因会话已过期/撤销而把 Cookie
// 解析为空 ID，否则 CAS/SSO/front-channel 的 RP 通知会被跳过。
func TestLogoutEndpoint_ExpiredOrRevokedSessionStillResolvesInternalID(t *testing.T) {
	for name, session := range map[string]*sessiondomain.Session{
		"expired": {
			ID: "sess-expired", UserID: "user-001", OrganizationID: "org-1",
			SessionState: sessiondomain.StateExpired,
			ExpiresAt:    time.Now().Add(-time.Hour), LastSeenAt: time.Now().Add(-2 * time.Hour),
		},
		"revoked": {
			ID: "sess-revoked", UserID: "user-001", OrganizationID: "org-1",
			SessionState: sessiondomain.StateRevoked,
			ExpiresAt:    time.Now().Add(time.Hour), LastSeenAt: time.Now(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			router := newLogoutStubRouter(logoutStubSessionRepo{session: session})
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
			req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "gl_sess_terminal"})
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code)
			var cleared bool
			for _, cookie := range rec.Result().Cookies() {
				if cookie.Name == SessionCookieName && cookie.MaxAge < 0 {
					cleared = true
				}
			}
			assert.True(t, cleared)
		})
	}
}

// 会话库不可用不是“未知 Cookie”：logout 必须报 5xx 并保留 Cookie（BE-06）。
func TestLogoutEndpoint_LookupFailureIsNotTreatedAsMissingSession(t *testing.T) {
	router := newLogoutStubRouter(logoutStubSessionRepo{lookupErr: apperrors.NewInternal("database unavailable")})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "gl_sess_test"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	for _, cookie := range rec.Result().Cookies() {
		assert.NotEqual(t, SessionCookieName, cookie.Name)
	}
}

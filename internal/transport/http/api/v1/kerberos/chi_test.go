package kerberos

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	appauth "github.com/guliangiam/guliangiam/internal/app/auth"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testRouter() *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	return r
}

func doRequest(t *testing.T, router chi.Router, method, path string, body io.Reader) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, path, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Result()
}

func newHandlerWithNilService() *Handler {
	return &Handler{AuthService: &appauth.Service{}}
}

func TestRealRoutes_Negotiate(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())
	resp := doRequest(t, router, http.MethodGet, "/api/v1/auth/kerberos/negotiate", nil)
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_Login(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())
	body := bytes.NewBufferString(`{"organizationSlug": "org", "spnegoToken": "token"}`)
	resp := doRequest(t, router, http.MethodPost, "/api/v1/auth/kerberos/login", body)
	assert.NotEqual(t, 0, resp.StatusCode)
}

type fakeKerberosLoginCompleter struct {
	result *appauth.KerberosLoginResult
}

func (f *fakeKerberosLoginCompleter) KerberosLogin(_ context.Context, _ appauth.KerberosLoginCommand) (*appauth.KerberosLoginResult, error) {
	return f.result, nil
}

func successfulKerberosResult() *appauth.KerberosLoginResult {
	return &appauth.KerberosLoginResult{
		LoginResult: appauth.LoginResult{
			SessionID:         "01900000-0000-7000-8000-000000000001",
			SessionCredential: "gl_sess_test-credential",
		},
		Username: "alice",
	}
}

// 回归（ADR-040 审查 K）：Kerberos 两个成功入口都必须把明文凭据只写入
// HttpOnly Cookie；JSON 既不能出现 sessionCredential，也不能把内部 sessionID
// 当成 Cookie 值下发。
func TestKerberosLogin_SetsCredentialCookieAndOmitsPlaintextFromJSON(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, &Handler{LoginCompleter: &fakeKerberosLoginCompleter{result: successfulKerberosResult()}})

	body := bytes.NewBufferString(`{"organizationSlug": "org", "spnegoToken": "token"}`)
	resp := doRequest(t, router, http.MethodPost, "/api/v1/auth/kerberos/login", body)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	require.Len(t, resp.Cookies(), 1)
	cookie := resp.Cookies()[0]
	assert.Equal(t, authtransport.SessionCookieName, cookie.Name)
	assert.Equal(t, "gl_sess_test-credential", cookie.Value)
	assert.True(t, cookie.HttpOnly)

	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "gl_sess_test-credential")
	assert.NotContains(t, string(raw), "SessionCredential")
}

func TestKerberosNegotiate_SetsCredentialCookie(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, &Handler{LoginCompleter: &fakeKerberosLoginCompleter{result: successfulKerberosResult()}})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/kerberos/negotiate?organization=org", nil)
	req.Header.Set("Authorization", "Negotiate dG9rZW4=")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	resp := rec.Result()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, resp.Cookies(), 1)
	assert.Equal(t, "gl_sess_test-credential", resp.Cookies()[0].Value)

	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "gl_sess_test-credential")
}

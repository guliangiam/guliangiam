package saml

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appauth "github.com/guliangiam/guliangiam/internal/app/auth"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
)

type fakeSPACSCompleter struct {
	command *appauth.CompleteSAMLSocialLoginCommand
	result  *appauth.SocialLoginResult
	err     error
}

func (f *fakeSPACSCompleter) CompleteSAMLSocialLogin(_ context.Context, command appauth.CompleteSAMLSocialLoginCommand) (*appauth.SocialLoginResult, error) {
	f.command = &command
	return f.result, f.err
}

type fakeACSContextResolver struct {
	identity   *appauth.SessionIdentity
	err        error
	credential string
}

func (f *fakeACSContextResolver) ResolveSessionContextForClient(_ context.Context, sessionID, _, _ string) (*appauth.SessionIdentity, error) {
	f.credential = sessionID
	return f.identity, f.err
}

func spACSRequest(t *testing.T, path string, form url.Values) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestRegisterPublicChiRoutes_FormParsingAndRedirect(t *testing.T) {
	completer := &fakeSPACSCompleter{
		result: &appauth.SocialLoginResult{
			LoginResult: appauth.LoginResult{
				SessionID:         "session-1",
				SessionCredential: "gl_sess_test-credential",
				Response:          appauth.LoginResponse{RedirectTo: "/"},
			},
		},
	}
	handler := &Handler{SPACSCompleter: completer}
	router := testRouter()
	RegisterPublicChiRoutes(router, handler)

	form := url.Values{
		"SAMLResponse": {"saml-response"},
		"RelayState":   {"signed-state"},
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, spACSRequest(t, "/api/v1/auth/saml/acs/test-org/01a00000-0000-7000-8000-0000000000b1", form))
	resp := rec.Result()

	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	assert.Equal(t, "/", resp.Header.Get("Location"))
	require.Len(t, resp.Cookies(), 1)
	assert.Equal(t, "gl_sess_test-credential", resp.Cookies()[0].Value)

	require.NotNil(t, completer.command)
	assert.Equal(t, "test-org", completer.command.OrganizationSlug)
	assert.Equal(t, "01a00000-0000-7000-8000-0000000000b1", completer.command.ProviderID)
	assert.Equal(t, "saml-response", completer.command.SAMLResponse)
	assert.Equal(t, "signed-state", completer.command.RelayState)
}

func TestRegisterPublicChiRoutes_RejectsMissingForm(t *testing.T) {
	router := testRouter()
	RegisterPublicChiRoutes(router, &Handler{SPACSCompleter: &fakeSPACSCompleter{}})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, spACSRequest(t, "/api/v1/auth/saml/acs/test-org/01a00000-0000-7000-8000-0000000000b1", url.Values{}))
	assert.Equal(t, http.StatusBadRequest, rec.Result().StatusCode)
}

func TestRegisterPublicChiRoutes_ErrorMappingDoesNotEchoAssertion(t *testing.T) {
	completer := &fakeSPACSCompleter{err: apperrors.NewUnauthorized("SAML state is missing, expired, or already used")}
	router := testRouter()
	RegisterPublicChiRoutes(router, &Handler{SPACSCompleter: completer})

	form := url.Values{
		"SAMLResponse": {"<Assertion>very-secret</Assertion>"},
		"RelayState":   {"signed-state"},
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, spACSRequest(t, "/api/v1/auth/saml/acs/test-org/01a00000-0000-7000-8000-0000000000b1", form))
	resp := rec.Result()

	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	var body map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, "invalid_token", body["error"])
	assert.NotContains(t, body["error_description"], "Assertion")
	assert.NotContains(t, body["error_description"], "SAMLResponse")
}

func TestRegisterPublicChiRoutes_RejectsOversizedResponse(t *testing.T) {
	completer := &fakeSPACSCompleter{}
	router := testRouter()
	RegisterPublicChiRoutes(router, &Handler{SPACSCompleter: completer})

	form := url.Values{
		"SAMLResponse": {strings.Repeat("a", maxSPACSResponseBytes+1)},
		"RelayState":   {"signed-state"},
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, spACSRequest(t, "/api/v1/auth/saml/acs/test-org/01a00000-0000-7000-8000-0000000000b1", form))
	assert.Equal(t, http.StatusBadRequest, rec.Result().StatusCode)
	assert.Nil(t, completer.command)
}

func TestRegisterPublicChiRoutes_RejectsOversizedRelayState(t *testing.T) {
	completer := &fakeSPACSCompleter{}
	router := testRouter()
	RegisterPublicChiRoutes(router, &Handler{SPACSCompleter: completer})

	form := url.Values{
		"SAMLResponse": {"saml-response"},
		"RelayState":   {strings.Repeat("a", maxSPACSRelayStateBytes+1)},
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, spACSRequest(t, "/api/v1/auth/saml/acs/test-org/01a00000-0000-7000-8000-0000000000b1", form))
	assert.Equal(t, http.StatusBadRequest, rec.Result().StatusCode)
	assert.Nil(t, completer.command)
}

func TestSPACSRouteIsOnlyOnThePublicGroup(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, &Handler{AuthService: &appauth.Service{}})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, spACSRequest(t, "/api/v1/auth/saml/acs/test-org/01a00000-0000-7000-8000-0000000000b1", url.Values{
		"SAMLResponse": {"saml-response"},
		"RelayState":   {"signed-state"},
	}))
	assert.Equal(t, http.StatusNotFound, rec.Result().StatusCode, "the protected SAML group must not mount the SP ACS")
}

func TestRegisterPublicChiRoutes_OnlyAcceptsPost(t *testing.T) {
	router := testRouter()
	RegisterPublicChiRoutes(router, &Handler{SPACSCompleter: &fakeSPACSCompleter{}})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/saml/acs/test-org/01a00000-0000-7000-8000-0000000000b1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Result().StatusCode)
}

func acsForm() url.Values {
	return url.Values{
		"SAMLResponse": {"saml-response"},
		"RelayState":   {"signed-state"},
	}
}

// 回归（ADR-040 审查 J）：ACS 位于无会话中间件的 public group，必须自行用
// Cookie 凭据换出内部 session ID，供登录成功后撤除旧会话；不能把原始凭据
// 当作 PreviousSessionID 传入，也不能因缺少 SessionContext 而跳过撤销。
func TestRegisterPublicChiRoutes_ResolvesPreviousSessionFromCookie(t *testing.T) {
	completer := &fakeSPACSCompleter{
		result: &appauth.SocialLoginResult{
			LoginResult: appauth.LoginResult{SessionCredential: "gl_sess_new-credential"},
		},
	}
	resolver := &fakeACSContextResolver{identity: &appauth.SessionIdentity{ID: "internal-session-id"}}
	router := testRouter()
	RegisterPublicChiRoutes(router, &Handler{SPACSCompleter: completer, ACSContextResolver: resolver})

	req := spACSRequest(t, "/api/v1/auth/saml/acs/test-org/01a00000-0000-7000-8000-0000000000b1", acsForm())
	req.AddCookie(&http.Cookie{Name: authtransport.SessionCookieName, Value: "gl_sess_previous-credential"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusSeeOther, rec.Result().StatusCode)
	assert.Equal(t, "gl_sess_previous-credential", resolver.credential)
	require.NotNil(t, completer.command)
	assert.Equal(t, "internal-session-id", completer.command.PreviousSessionID)
	assert.NotEqual(t, "gl_sess_previous-credential", completer.command.PreviousSessionID)
}

// 非 401 的会话解析故障必须中止 ACS 并写出错误（BE-06），不得静默跳过旧会话
// 撤销后继续签发新会话。
func TestRegisterPublicChiRoutes_PreviousSessionResolutionErrorAborts(t *testing.T) {
	completer := &fakeSPACSCompleter{}
	resolver := &fakeACSContextResolver{err: apperrors.NewInternal("session store unavailable")}
	router := testRouter()
	RegisterPublicChiRoutes(router, &Handler{SPACSCompleter: completer, ACSContextResolver: resolver})

	req := spACSRequest(t, "/api/v1/auth/saml/acs/test-org/01a00000-0000-7000-8000-0000000000b1", acsForm())
	req.AddCookie(&http.Cookie{Name: authtransport.SessionCookieName, Value: "gl_sess_previous-credential"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assert.GreaterOrEqual(t, rec.Result().StatusCode, http.StatusInternalServerError)
	assert.Nil(t, completer.command, "ACS completion must not run when previous-session resolution fails")
}

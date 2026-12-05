package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/casbin/casbin/v3/model"
	"github.com/go-chi/chi/v5"
	apprebac "github.com/guliangiam/guliangiam/internal/app/rebac"
	casbininfra "github.com/guliangiam/guliangiam/internal/infra/casbin"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	httpmiddleware "github.com/guliangiam/guliangiam/internal/transport/http/middleware"
	"github.com/stretchr/testify/require"
)

// systemPolicyStore loads explicit p/g rows so the test exercises the real
// Casbin matcher selected by apiPermissionOverrides, including role inheritance
// and wildcard rejection.
type systemPolicyStore struct {
	routerPermissionStore
	rules [][]string
}

func (s *systemPolicyStore) LoadPolicy(m model.Model) error {
	for _, rule := range s.rules {
		if len(rule) < 2 {
			continue
		}
		ptype := rule[0]
		sec := "p"
		if ptype == "g" {
			sec = "g"
		}
		if err := m.AddPolicy(sec, ptype, rule[1:]); err != nil {
			return err
		}
	}
	return nil
}

func (s *systemPolicyStore) Scoped(string) casbininfra.PolicyStore { return s }

var _ casbininfra.PolicyStore = (*systemPolicyStore)(nil)

func systemChainRouter(t *testing.T, rules ...[]string) chi.Router {
	t.Helper()
	store := &systemPolicyStore{rules: rules}
	manager := casbininfra.NewManager(store)
	return NewChiRouter(&Runtime{
		Infra: InfraConfig{
			CasbinManager: manager,
			RebacEngine:   apprebac.NewEngine(nil),
		},
		Middleware: MiddlewareConfig{
			ReBACNamespaceResolver: emptyNamespaceResolver{},
			WAFMiddleware:          &httpmiddleware.WAFMiddleware{},
			ServiceIPLimiter:       &httpmiddleware.ServiceIPLimiter{},
		},
	})
}

func systemRequest(method, path string, authenticated bool, metricsToken string) *http.Request {
	req := httptest.NewRequest(method, path, http.NoBody)
	if authenticated {
		req = req.WithContext(authtransport.WithSessionContext(req.Context(), authtransport.SessionContext{
			UserID:           platformAdminUserID,
			OrganizationID:   tenantOrgID,
			OrganizationSlug: "built-in",
			Username:         "alice",
			Source:           "repository",
		}))
	}
	if metricsToken != "" {
		req.Header.Set("X-Metrics-Token", metricsToken)
	}
	return req
}

func serveSystemRequest(router http.Handler, req *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func TestSystemPermissionOverridesBypassResourceReBAC(t *testing.T) {
	for _, override := range apiPermissionOverrides() {
		if override.Permission != "system:read" {
			continue
		}
		if !override.RestrictWildcardPolicies || !override.SkipReBAC {
			t.Errorf("%s: system override must require exact grant and skip resource ReBAC: %+v", override.Pattern, override)
		}
	}
}

func TestSystemVersionManagementAuthorization(t *testing.T) {
	t.Setenv("METRICS_SCRAPE_TOKEN", "system-ops-token")
	const versionPath = "/api/v1/system/version"

	t.Run("anonymous is rejected even with ops token", func(t *testing.T) {
		router := systemChainRouter(t, []string{"p", "alice", "built-in", "system", "read"})
		recorder := serveSystemRequest(router, systemRequest(http.MethodGet, versionPath, false, "system-ops-token"))
		require.Equal(t, http.StatusUnauthorized, recorder.Code, recorder.Body.String())
	})

	t.Run("tenant wildcard read is insufficient", func(t *testing.T) {
		router := systemChainRouter(t, []string{"p", "alice", "built-in", "*", "read"})
		recorder := serveSystemRequest(router, systemRequest(http.MethodGet, versionPath, true, ""))
		require.Equal(t, http.StatusForbidden, recorder.Code, recorder.Body.String())
	})

	t.Run("tenant wildcard write is insufficient for GET", func(t *testing.T) {
		router := systemChainRouter(t, []string{"p", "alice", "built-in", "*", "write"})
		recorder := serveSystemRequest(router, systemRequest(http.MethodGet, versionPath, true, ""))
		require.Equal(t, http.StatusForbidden, recorder.Code, recorder.Body.String())
	})

	t.Run("system wildcard action is insufficient", func(t *testing.T) {
		router := systemChainRouter(t, []string{"p", "alice", "built-in", "system", "*"})
		recorder := serveSystemRequest(router, systemRequest(http.MethodGet, versionPath, true, ""))
		require.Equal(t, http.StatusForbidden, recorder.Code, recorder.Body.String())
	})

	t.Run("explicit system read succeeds", func(t *testing.T) {
		router := systemChainRouter(t, []string{"p", "alice", "built-in", "system", "read"})
		recorder := serveSystemRequest(router, systemRequest(http.MethodGet, versionPath, true, ""))
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	})

	t.Run("built-in admin role inheritance succeeds", func(t *testing.T) {
		router := systemChainRouter(t,
			[]string{"p", "built-in-admin", "built-in", "system", "read"},
			[]string{"g", "alice", "built-in-admin", "built-in"},
		)
		recorder := serveSystemRequest(router, systemRequest(http.MethodGet, versionPath, true, ""))
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	})

	t.Run("full super admin wildcard retains access", func(t *testing.T) {
		router := systemChainRouter(t, []string{"p", "alice", "built-in", "*", "*"})
		recorder := serveSystemRequest(router, systemRequest(http.MethodGet, versionPath, true, ""))
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	})

	t.Run("explicit grant in another tenant does not match", func(t *testing.T) {
		router := systemChainRouter(t, []string{"p", "alice", "other-org", "system", "read"})
		recorder := serveSystemRequest(router, systemRequest(http.MethodGet, versionPath, true, ""))
		require.Equal(t, http.StatusForbidden, recorder.Code, recorder.Body.String())
	})
}

func TestSystemManagementRoutesAndLivenessMounts(t *testing.T) {
	t.Setenv("METRICS_SCRAPE_TOKEN", "system-ops-token")
	router := systemChainRouter(t, []string{"p", "alice", "built-in", "system", "read"})

	for _, path := range []string{
		"/api/v1/system/ready",
		"/api/v1/system/info",
		"/api/v1/system/version",
		"/api/v1/system/metrics",
		"/api/v1/system/prometheus-info",
	} {
		t.Run("authorized "+path, func(t *testing.T) {
			recorder := serveSystemRequest(router, systemRequest(http.MethodGet, path, true, ""))
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		})
	}

	for _, path := range []string{"/api/v1/system/health", "/api/v1/system/live"} {
		t.Run("anonymous liveness "+path, func(t *testing.T) {
			recorder := serveSystemRequest(router, systemRequest(http.MethodGet, path, false, ""))
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		})
	}
}

func TestOpsReadyzRemainsMetricsTokenProtected(t *testing.T) {
	t.Setenv("METRICS_SCRAPE_TOKEN", "system-ops-token")
	router := systemChainRouter(t, []string{"p", "alice", "built-in", "system", "read"})

	t.Run("missing token is 401 even with a management session", func(t *testing.T) {
		recorder := serveSystemRequest(router, systemRequest(http.MethodGet, "/readyz", true, ""))
		require.Equal(t, http.StatusUnauthorized, recorder.Code, recorder.Body.String())
	})

	t.Run("invalid token is 403", func(t *testing.T) {
		recorder := serveSystemRequest(router, systemRequest(http.MethodGet, "/readyz", false, "wrong-token"))
		require.Equal(t, http.StatusForbidden, recorder.Code, recorder.Body.String())
	})

	t.Run("valid ops token passes authentication", func(t *testing.T) {
		// The synthetic runtime has no DB; 503 degraded is expected after the
		// metrics-token gate and proves /readyz was not moved behind session PEP.
		recorder := serveSystemRequest(router, systemRequest(http.MethodGet, "/readyz", false, "system-ops-token"))
		require.Equal(t, http.StatusServiceUnavailable, recorder.Code, recorder.Body.String())
	})
}

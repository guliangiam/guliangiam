package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/casbin/casbin/v3/model"
	appb2b "github.com/guliangiam/guliangiam/internal/app/b2b"
	apprebac "github.com/guliangiam/guliangiam/internal/app/rebac"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainb2b "github.com/guliangiam/guliangiam/internal/domain/b2b"
	casbininfra "github.com/guliangiam/guliangiam/internal/infra/casbin"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	b2btransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/b2b"
	rebactransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/rebac"
	httpmiddleware "github.com/guliangiam/guliangiam/internal/transport/http/middleware"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
)

func TestAllRouteDefinitionsDeclarePermissionOrPublic(t *testing.T) {
	if err := validateRouteDefinitions(allRouteDefinitions()); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRouteDefinitionsRejectsMissingPermission(t *testing.T) {
	err := validateRouteDefinitions([]route.Definition{{Method: "GET", Pattern: "/api/v1/private", Permission: ""}})
	if err == nil {
		t.Fatal("expected missing permission to fail")
	}
}

type permissionRecordingPDP struct {
	allowed map[string]bool
	calls   []string
}

func (s *permissionRecordingPDP) ResolveEnforcerUUID(context.Context, string) (string, error) {
	return "enforcer-1", nil
}

func (s *permissionRecordingPDP) Enforce(_ context.Context, _, _ string, rvals ...interface{}) (bool, error) {
	if len(rvals) != 4 {
		return false, fmt.Errorf("unexpected Casbin arguments: %v", rvals)
	}
	resource, resourceOK := rvals[2].(string)
	action, actionOK := rvals[3].(string)
	if !resourceOK || !actionOK {
		return false, fmt.Errorf("unexpected Casbin resource/action: %v", rvals)
	}
	permission := resource + ":" + action
	s.calls = append(s.calls, permission)
	return s.allowed[permission], nil
}

type emptyNamespaceResolver struct{}

func (emptyNamespaceResolver) Resolve(context.Context, string) (string, error) {
	return "", nil
}

func TestReBACEvaluationRoutesHonorDeclaredPermissions(t *testing.T) {
	routes := rebactransport.Routes()
	for _, pattern := range []string{
		"/api/v1/rebac/namespaces/{namespaceId}/check",
		"/api/v1/rebac/namespaces/{namespaceId}/expand",
		"/api/v1/rebac/namespaces/{namespaceId}/batch-check",
	} {
		t.Run(pattern, func(t *testing.T) {
			var def route.Definition
			found := false
			for _, candidate := range routes {
				if candidate.Method == http.MethodPost && candidate.Pattern == pattern {
					def = candidate
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("POST route %q is not registered", pattern)
			}
			if def.Permission != "rebac:check" {
				t.Fatalf("permission = %q, want rebac:check", def.Permission)
			}
			path := strings.Replace(pattern, "{namespaceId}", "namespace-1", 1)

			for _, tc := range []struct {
				name       string
				permission string
				wantStatus int
				wantNext   int
			}{
				{name: "declared permission allows", permission: "rebac:check", wantStatus: http.StatusNoContent, wantNext: 1},
				{name: "write permission rejected", permission: "rebac:write", wantStatus: http.StatusForbidden},
			} {
				t.Run(tc.name, func(t *testing.T) {
					pdp := &permissionRecordingPDP{allowed: map[string]bool{tc.permission: true}}
					nextCalls := 0
					handler := auth.APIAuthorizationMiddleware(
						pdp,
						apprebac.NewEngine(nil),
						emptyNamespaceResolver{},
						apiPermissionOverrides()...,
					)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
						nextCalls++
						w.WriteHeader(http.StatusNoContent)
					}))
					req := httptest.NewRequest(http.MethodPost, path, nil)
					req = req.WithContext(auth.WithSessionContext(req.Context(), auth.SessionContext{
						OrganizationID:   "org-uuid",
						OrganizationSlug: "acme",
						Username:         "alice",
						Source:           "repository",
					}))
					recorder := httptest.NewRecorder()

					handler.ServeHTTP(recorder, req)

					if recorder.Code != tc.wantStatus {
						t.Fatalf("status = %d, want %d; Casbin calls = %v", recorder.Code, tc.wantStatus, pdp.calls)
					}
					if nextCalls != tc.wantNext {
						t.Fatalf("protected handler calls = %d, want %d", nextCalls, tc.wantNext)
					}
					if len(pdp.calls) != 1 || pdp.calls[0] != "rebac:check" {
						t.Fatalf("Casbin calls = %v, want [rebac:check]", pdp.calls)
					}
				})
			}
		})
	}
}

func TestB2BDomainRoutesHonorDeclaredPermissions(t *testing.T) {
	for _, def := range b2btransport.Routes() {
		t.Run(def.Method+" "+def.Pattern, func(t *testing.T) {
			declaredResource, declaredAction, ok := strings.Cut(def.Permission, ":")
			if !ok || declaredResource != "b2b" {
				t.Fatalf("permission = %q, want b2b resource", def.Permission)
			}
			derivedAction := "write"
			switch def.Method {
			case http.MethodGet:
				derivedAction = "read"
			case http.MethodDelete:
				derivedAction = "delete"
			}
			path := strings.NewReplacer("{orgId}", "org-1", "{domainId}", "domain-1").Replace(def.Pattern)

			for _, tc := range []struct {
				name       string
				permission string
				wantStatus int
				wantNext   int
			}{
				{name: "declared permission allows", permission: def.Permission, wantStatus: http.StatusNoContent, wantNext: 1},
				{name: "organization permission rejected", permission: "organizations:" + derivedAction, wantStatus: http.StatusForbidden},
			} {
				t.Run(tc.name, func(t *testing.T) {
					pdp := &permissionRecordingPDP{allowed: map[string]bool{tc.permission: true}}
					nextCalls := 0
					handler := auth.APIAuthorizationMiddleware(
						pdp,
						apprebac.NewEngine(nil),
						emptyNamespaceResolver{},
						apiPermissionOverrides()...,
					)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
						nextCalls++
						w.WriteHeader(http.StatusNoContent)
					}))
					req := httptest.NewRequest(def.Method, path, nil)
					req = req.WithContext(auth.WithSessionContext(req.Context(), auth.SessionContext{
						OrganizationID:   "org-uuid",
						OrganizationSlug: "acme",
						Username:         "alice",
						Source:           "repository",
					}))
					recorder := httptest.NewRecorder()

					handler.ServeHTTP(recorder, req)

					if recorder.Code != tc.wantStatus {
						t.Fatalf("status = %d, want %d; Casbin calls = %v", recorder.Code, tc.wantStatus, pdp.calls)
					}
					if nextCalls != tc.wantNext {
						t.Fatalf("protected handler calls = %d, want %d", nextCalls, tc.wantNext)
					}
					wantCalls := []string{"b2b:" + declaredAction}
					if strings.Join(pdp.calls, ",") != strings.Join(wantCalls, ",") {
						t.Fatalf("Casbin calls = %v, want %v", pdp.calls, wantCalls)
					}
				})
			}
		})
	}
}

type routerPermissionStore struct {
	resource string
	action   string
}

var _ casbininfra.PolicyStore = (*routerPermissionStore)(nil)

func (s *routerPermissionStore) Scoped(string) casbininfra.PolicyStore { return s }

func (s *routerPermissionStore) LoadPolicy(m model.Model) error {
	m["p"]["p"].Policy = [][]string{{"alice", "acme", s.resource, s.action}}
	return nil
}

func (*routerPermissionStore) SavePolicy(model.Model) error { return nil }

func (*routerPermissionStore) AddPolicy(string, string, []string) error { return nil }

func (*routerPermissionStore) RemovePolicy(string, string, []string) error { return nil }

func (*routerPermissionStore) RemoveFilteredPolicy(string, string, int, ...string) error {
	return nil
}

func (*routerPermissionStore) ReplaceUserGroupings(context.Context, string, string, []string) error {
	return nil
}

func (*routerPermissionStore) EnforceJIT(context.Context, string, string, ...interface{}) (bool, error) {
	return false, nil
}

func (*routerPermissionStore) ResolveEnforcerID(context.Context, string) (string, error) {
	return "enforcer-1", nil
}

func (*routerPermissionStore) ResolveEnforcerUUID(context.Context, string) (string, error) {
	return "enforcer-1", nil
}

type authorizationProbeRepository struct{ domainb2b.Repository }

func (authorizationProbeRepository) List(context.Context, domainb2b.ListQuery) ([]*domainb2b.OrganizationDomain, int64, error) {
	return nil, 0, apperrors.NewInvalidArgument("authorization probe reached application")
}

func (authorizationProbeRepository) GetByIDForOrganization(context.Context, string, string) (*domainb2b.OrganizationDomain, error) {
	return nil, apperrors.NewInvalidArgument("authorization probe reached application")
}

type authorizationProbeUOW struct{ appuow.UnitOfWork }

func (authorizationProbeUOW) B2BDomains() domainb2b.Repository {
	return authorizationProbeRepository{}
}

func (authorizationProbeUOW) WithinTransaction(context.Context, func(context.Context, appuow.UnitOfWork) error) error {
	return apperrors.NewInvalidArgument("authorization probe reached application")
}

func TestNewChiRouterWiresDeclaredPermissionOverrides(t *testing.T) {
	for _, tc := range []struct {
		method           string
		pattern          string
		declaredResource string
		declaredAction   string
		derivedResource  string
		derivedAction    string
	}{
		{http.MethodPost, "/api/v1/organizations/{orgId}/domains", "b2b", "write", "organizations", "post"},
		{http.MethodGet, "/api/v1/organizations/{orgId}/domains", "b2b", "read", "organizations", "read"},
		{http.MethodDelete, "/api/v1/organizations/{orgId}/domains/{domainId}", "b2b", "write", "organizations", "delete"},
		{http.MethodPost, "/api/v1/organizations/{orgId}/domains/{domainId}/verify", "b2b", "write", "organizations", "post"},
		{http.MethodPost, "/api/v1/rebac/namespaces/{namespaceId}/check", "rebac", "check", "rebac", "post"},
		{http.MethodPost, "/api/v1/rebac/namespaces/{namespaceId}/expand", "rebac", "check", "rebac", "post"},
		{http.MethodPost, "/api/v1/rebac/namespaces/{namespaceId}/batch-check", "rebac", "check", "rebac", "post"},
	} {
		t.Run(tc.method+" "+tc.pattern, func(t *testing.T) {
			for _, policy := range []struct {
				name     string
				resource string
				action   string
				want     int
			}{
				{name: "declared permission reaches handler", resource: tc.declaredResource, action: tc.declaredAction, want: http.StatusBadRequest},
				{name: "derived permission is rejected", resource: tc.derivedResource, action: tc.derivedAction, want: http.StatusForbidden},
			} {
				t.Run(policy.name, func(t *testing.T) {
					store := &routerPermissionStore{resource: policy.resource, action: policy.action}
					service := appb2b.Service{UOW: authorizationProbeUOW{}}
					router := NewChiRouter(&Runtime{
						Services: AppServices{B2BService: service},
						Handlers: TransportHandlers{
							B2BHandler: b2btransport.Handler{Service: service},
						},
						Infra: InfraConfig{
							CasbinManager: casbininfra.NewManager(store),
							RebacEngine:   apprebac.NewEngine(nil),
						},
						Middleware: MiddlewareConfig{
							ReBACNamespaceResolver: emptyNamespaceResolver{},
							WAFMiddleware:          &httpmiddleware.WAFMiddleware{},
							ServiceIPLimiter:       &httpmiddleware.ServiceIPLimiter{},
						},
					})
					path := strings.NewReplacer(
						"{orgId}", "11111111-1111-4111-8111-111111111111",
						"{domainId}", "22222222-2222-4222-8222-222222222222",
						"{namespaceId}", "33333333-3333-4333-8333-333333333333",
					).Replace(tc.pattern)
					req := httptest.NewRequest(tc.method, path, http.NoBody)
					req = req.WithContext(auth.WithSessionContext(req.Context(), auth.SessionContext{
						UserID:           "44444444-4444-4444-8444-444444444444",
						OrganizationID:   "11111111-1111-4111-8111-111111111111",
						OrganizationSlug: "acme",
						Username:         "alice",
						AccessToken:      "router-permission-test-token",
						Source:           "header",
					}))
					recorder := httptest.NewRecorder()

					router.ServeHTTP(recorder, req)

					if recorder.Code != policy.want {
						t.Fatalf("status = %d, want %d; body = %s", recorder.Code, policy.want, recorder.Body.String())
					}
					if policy.want == http.StatusForbidden {
						if !strings.Contains(recorder.Body.String(), "insufficient permissions") {
							t.Fatalf("body = %s, want authorization denial", recorder.Body.String())
						}
					} else if !strings.Contains(recorder.Body.String(), "invalid_argument") {
						t.Fatalf("body = %s, want handler validation after authorization", recorder.Body.String())
					}
				})
			}
		})
	}
}

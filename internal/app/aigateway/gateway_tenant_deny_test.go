package aigateway

import (
	"context"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// staticRouteEngine returns a fixed resolution regardless of the requested
// tenant, so the caller-side tenant check in GatewayService.route is the only
// thing standing between a mismatched resolution and the upstream adapter.
type staticRouteEngine struct {
	resolution *domain.RouteResolution
}

func (e staticRouteEngine) Resolve(context.Context, string, string, *domain.CanonicalRequest) (*domain.RouteResolution, error) {
	return e.resolution, nil
}

// TestGatewayRoute_CrossTenantResolutionRejected pins the P5 resource-server
// deny path: the data plane has no session tenant, so the only trusted tenant
// is the authenticated API key's org. Any resolver result whose route, model or
// provider belongs to another org must surface as unauthorized rather than
// reach BuildAdapter.
func TestGatewayRoute_CrossTenantResolutionRejected(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*domain.RouteResolution)
	}{
		{"route org mismatch", func(r *domain.RouteResolution) { r.Route.OrganizationID = "org-2" }},
		{"model org mismatch", func(r *domain.RouteResolution) { r.Model.OrganizationID = "org-2" }},
		{"provider org mismatch", func(r *domain.RouteResolution) { r.Provider.OrganizationID = "org-2" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolution := sameOrgResolution()
			tc.mutate(resolution)
			service := &GatewayService{Routers: staticRouteEngine{resolution: resolution}}

			_, _, err := service.route(context.Background(), "org-1", "gpt-4", &domain.CanonicalRequest{})
			assertAppErrorCode(t, err, apperrors.CodeUnauthorized)
		})
	}

	// Control: when every entity belongs to the key's org the tenant gate passes
	// and the next missing dependency (no upstream registry) is reported instead.
	// This proves the cases above fail on the tenant check, not on wiring.
	t.Run("same org passes tenant gate", func(t *testing.T) {
		service := &GatewayService{Routers: staticRouteEngine{resolution: sameOrgResolution()}}
		_, _, err := service.route(context.Background(), "org-1", "gpt-4", &domain.CanonicalRequest{})
		assertAppErrorCode(t, err, apperrors.CodeUnavailable)
	})
}

func sameOrgResolution() *domain.RouteResolution {
	return &domain.RouteResolution{
		Provider: &domain.LlmProvider{ID: "p-1", OrganizationID: "org-1"},
		Model:    &domain.LlmModel{ID: "m-1", OrganizationID: "org-1"},
		Route:    &domain.LlmRoute{ID: "r-1", OrganizationID: "org-1"},
	}
}

func assertAppErrorCode(t *testing.T, err error, want apperrors.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with code %s, got nil", want)
	}
	appErr, ok := err.(*apperrors.Error)
	if !ok {
		t.Fatalf("expected *apperrors.Error, got %T (%v)", err, err)
	}
	if appErr.Code != want {
		t.Fatalf("error code = %s, want %s (err=%v)", appErr.Code, want, err)
	}
}

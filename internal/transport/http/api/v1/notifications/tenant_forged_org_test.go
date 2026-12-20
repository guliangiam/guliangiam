package notifications

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	trustedOrg = "11111111-1111-1111-1111-111111111111"
	forgedOrg  = "22222222-2222-2222-2222-222222222222"
)

func forgedOrgRequest(target string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	return req.WithContext(tenantctx.WithTenantScope(req.Context(), trustedOrg, "session-org", tenantctx.TenantFilterStrict))
}

// TestTrustedOrgID_IgnoresForgedQuery pins the tenant boundary of every
// notification route: a caller-supplied organizationId must never widen or move
// the scope away from the authenticated tenant.
func TestTrustedOrgID_IgnoresForgedQuery(t *testing.T) {
	resolved, err := trustedOrgID(forgedOrgRequest("/api/v1/notifications?organizationId="+forgedOrg), forgedOrg)
	require.NoError(t, err)
	assert.Equal(t, trustedOrg, resolved)
}

// TestTrustedOrgID_EmptyScopeRejected pins that a request without any usable
// tenant scope is a client error instead of silently querying every tenant.
func TestTrustedOrgID_EmptyScopeRejected(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/notifications", nil)
	if _, err := trustedOrgID(req, ""); err == nil {
		t.Fatal("expected organizationId requirement error")
	}
}

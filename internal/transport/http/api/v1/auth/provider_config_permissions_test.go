package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pdpAllowing 记录每次裁决的 (resource:action)，仅对 allow 集合放行。
// 用于断言 PEP 的候选展开顺序与 kind 作用域。
type pdpAllowing struct {
	allow  map[string]bool
	probes []string
}

func (p *pdpAllowing) ResolveEnforcerUUID(context.Context, string) (string, error) {
	return "enforcer-1", nil
}

func (p *pdpAllowing) Enforce(_ context.Context, _, _ string, rvals ...interface{}) (bool, error) {
	// APIAuthorizationMiddleware 的 rvals 顺序：(subject, orgSlug, resource, action)。
	resource, _ := rvals[2].(string)
	action, _ := rvals[3].(string)
	key := resource + ":" + action
	p.probes = append(p.probes, key)
	return p.allow[key], nil
}

func TestBuildAuthorizationCandidates_ProviderConfigUnifiedKeyFirst(t *testing.T) {
	t.Run("legacy resource inside its kind falls back after the unified key", func(t *testing.T) {
		got := buildAuthorizationCandidates("captcha-providers", []string{"write"}, "/api/v1/captcha-providers")
		require.Len(t, got, 2)
		assert.Equal(t, authorizationCandidate{resource: ProviderConfigUnifiedResource, action: "write"}, got[0])
		assert.Equal(t, authorizationCandidate{resource: "captcha-providers", action: "write", legacy: true}, got[1])
	})

	t.Run("each kind falls back only to its own legacy key", func(t *testing.T) {
		got := buildAuthorizationCandidates("face-id-providers", []string{"read"}, "/api/v1/face-id-providers")
		require.Len(t, got, 2)
		assert.Equal(t, ProviderConfigUnifiedResource, got[0].resource)
		assert.Equal(t, "face-id-providers", got[1].resource)
		for _, candidate := range got {
			assert.NotEqual(t, "captcha-providers", candidate.resource,
				"face-id request must never consult the captcha legacy key")
		}
	})

	t.Run("unknown kind fails closed instead of falling back", func(t *testing.T) {
		// /api/v1/global/captcha-providers → resource 仍是旧键，但路径不含 kind。
		got := buildAuthorizationCandidates("captcha-providers", []string{"write"}, "/api/v1/global/captcha-providers")
		require.Len(t, got, 1)
		assert.Equal(t, ProviderConfigUnifiedResource, got[0].resource)
	})

	t.Run("non provider-config resources keep the original candidate shape", func(t *testing.T) {
		got := buildAuthorizationCandidates("orders", []string{"read", "GET"}, "/api/v1/orders")
		require.Len(t, got, 2)
		assert.Equal(t, authorizationCandidate{resource: "orders", action: "read"}, got[0])
		assert.Equal(t, authorizationCandidate{resource: "orders", action: "GET"}, got[1])
	})

	t.Run("identity providers are out of scope", func(t *testing.T) {
		got := buildAuthorizationCandidates("providers", []string{"write"}, "/api/v1/providers")
		require.Len(t, got, 1)
		assert.Equal(t, "providers", got[0].resource)
	})
}

// TestPEP_ProviderConfigPermissionKeys 覆盖 DES-016 兼容窗口的运行期契约：
// 统一键先行；旧键仅在 kind 命中 kind_scope 时回退；跨 kind 与未知 kind 一律 403。
func TestPEP_ProviderConfigPermissionKeys(t *testing.T) {
	cases := []struct {
		name       string
		method     string
		path       string
		allow      map[string]bool
		wantStatus int
		wantProbes []string
	}{
		{
			name:       "same kind legacy key still authorizes during the compatibility window",
			method:     http.MethodPost,
			path:       "/api/v1/captcha-providers",
			allow:      map[string]bool{"captcha-providers:write": true},
			wantStatus: http.StatusNoContent,
			wantProbes: []string{"provider-configs:post", "provider-configs:write", "captcha-providers:post", "captcha-providers:write"},
		},
		{
			name:       "legacy key of another kind is denied",
			method:     http.MethodPost,
			path:       "/api/v1/face-id-providers",
			allow:      map[string]bool{"captcha-providers:write": true},
			wantStatus: http.StatusForbidden,
			wantProbes: []string{"provider-configs:post", "provider-configs:write", "face-id-providers:post", "face-id-providers:write"},
		},
		{
			name:       "unified key authorizes every kind",
			method:     http.MethodDelete,
			path:       "/api/v1/notification-providers/7f00c1f0-0000-0000-0000-000000000000",
			allow:      map[string]bool{"provider-configs:delete": true},
			wantStatus: http.StatusNoContent,
			wantProbes: []string{"provider-configs:delete"},
		},
		{
			name:       "unknown kind never falls back to the legacy key",
			method:     http.MethodPost,
			path:       "/api/v1/global/captcha-providers",
			allow:      map[string]bool{"captcha-providers:write": true},
			wantStatus: http.StatusForbidden,
			wantProbes: []string{"provider-configs:post", "provider-configs:write"},
		},
		{
			name:       "no grant at all is denied",
			method:     http.MethodGet,
			path:       "/api/v1/captcha-providers",
			allow:      map[string]bool{},
			wantStatus: http.StatusForbidden,
			wantProbes: []string{"provider-configs:get", "provider-configs:read", "captcha-providers:get", "captcha-providers:read"},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			nextCalls := 0
			pdp := &pdpAllowing{allow: testCase.allow}
			handler := testAPIAuthorizationMiddleware(pdp)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				nextCalls++
				w.WriteHeader(http.StatusNoContent)
			}))
			req := httptest.NewRequest(testCase.method, testCase.path, nil)
			req = req.WithContext(WithSessionContext(req.Context(), SessionContext{
				OrganizationID:   "org-uuid",
				OrganizationSlug: "acme",
				Username:         "alice",
				Source:           "repository",
			}))
			recorder := httptest.NewRecorder()

			handler.ServeHTTP(recorder, req)

			assert.Equal(t, testCase.wantStatus, recorder.Code)
			assert.Equal(t, testCase.wantProbes, pdp.probes, "candidate expansion order and kind scoping")
			if testCase.wantStatus == http.StatusNoContent {
				assert.Equal(t, 1, nextCalls)
			} else {
				assert.Zero(t, nextCalls)
			}
		})
	}
}

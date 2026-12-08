package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	apprebac "github.com/guliangiam/guliangiam/internal/app/rebac"
	"github.com/stretchr/testify/assert"
)

// TestContextFaces_DenyMatrix pins the P5 resource-server deny paths on the one
// PEP that guards the whole protected face. AI gateway admin, orders and payment
// channel configs all derive their Casbin resource from the request path, so the
// same gate must answer 401 without a session and 403 when the PDP denies.
func TestContextFaces_DenyMatrix(t *testing.T) {
	paths := []struct {
		name string
		path string
	}{
		{"ai gateway admin", "/api/v1/ai/providers"},
		{"orders admin", "/api/v1/orders"},
		{"payment channel config admin", "/api/v1/pay-channel-configs"},
	}
	// An empty namespace means "no ReBAC policy seeded": the ReBAC overlay is
	// skipped cleanly and only the Casbin decision is exercised.
	engine := apprebac.NewEngine(failingReBACTupleStore{})

	for _, tc := range paths {
		t.Run(tc.name+"/no_session_401", func(t *testing.T) {
			handler := APIAuthorizationMiddleware(&baseAuthorizationPDPStub{allowed: true}, engine, fixedNamespaceResolver(""))(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					t.Fatal("anonymous request must not reach the protected handler")
				}),
			)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, tc.path, nil))
			assert.Equal(t, http.StatusUnauthorized, recorder.Code)
		})

		t.Run(tc.name+"/pdp_deny_403", func(t *testing.T) {
			handler := APIAuthorizationMiddleware(&baseAuthorizationPDPStub{allowed: false}, engine, fixedNamespaceResolver(""))(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					t.Fatal("denied request must not reach the protected handler")
				}),
			)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, tc.path))
			assert.Equal(t, http.StatusForbidden, recorder.Code)
		})

		t.Run(tc.name+"/pdp_allow_204", func(t *testing.T) {
			handler := APIAuthorizationMiddleware(&baseAuthorizationPDPStub{allowed: true}, engine, fixedNamespaceResolver(""))(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusNoContent)
				}),
			)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, tc.path))
			assert.Equal(t, http.StatusNoContent, recorder.Code)
		})
	}
}

func authenticatedRequest(method, path string) *http.Request {
	request := httptest.NewRequest(method, path, nil)
	return request.WithContext(WithSessionContext(request.Context(), SessionContext{
		OrganizationID:   "org-uuid",
		OrganizationSlug: "acme",
		Username:         "alice",
		Source:           "repository",
	}))
}

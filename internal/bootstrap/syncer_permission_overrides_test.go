package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"

	apprebac "github.com/guliangiam/guliangiam/internal/app/rebac"
	"github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
)

func TestSyncerActionOverridesRequireDeclaredPermissions(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		permission string
		allowed    string
		wantStatus int
		wantCall   string
	}{
		{name: "run needs run not write", method: http.MethodPost, path: "/api/v1/syncers/syncer-1/run", permission: "syncers:run", allowed: "syncers:write", wantStatus: http.StatusForbidden, wantCall: "syncers:run"},
		{name: "run allowed", method: http.MethodPost, path: "/api/v1/syncers/syncer-1/run", permission: "syncers:run", allowed: "syncers:run", wantStatus: http.StatusNoContent, wantCall: "syncers:run"},
		{name: "test needs run", method: http.MethodPost, path: "/api/v1/syncers/syncer-1/test-connection", permission: "syncers:run", allowed: "syncers:run", wantStatus: http.StatusNoContent, wantCall: "syncers:run"},
		{name: "delete needs admin not write", method: http.MethodDelete, path: "/api/v1/syncers/syncer-1", permission: "syncers:admin", allowed: "syncers:write", wantStatus: http.StatusForbidden, wantCall: "syncers:admin"},
		{name: "delete allowed", method: http.MethodDelete, path: "/api/v1/syncers/syncer-1", permission: "syncers:admin", allowed: "syncers:admin", wantStatus: http.StatusNoContent, wantCall: "syncers:admin"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pdp := &permissionRecordingPDP{allowed: map[string]bool{tc.allowed: true}}
			nextCalls := 0
			handler := auth.APIAuthorizationMiddleware(
				pdp, apprebac.NewEngine(nil), emptyNamespaceResolver{}, apiPermissionOverrides()...,
			)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				nextCalls++
				w.WriteHeader(http.StatusNoContent)
			}))
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req = req.WithContext(auth.WithSessionContext(req.Context(), auth.SessionContext{
				OrganizationID: "org-uuid", OrganizationSlug: "acme", Username: "alice", Source: "repository",
			}))
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)
			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; calls=%v", recorder.Code, tc.wantStatus, pdp.calls)
			}
			if len(pdp.calls) != 1 || pdp.calls[0] != tc.wantCall {
				t.Fatalf("Casbin calls = %v, want [%s]", pdp.calls, tc.wantCall)
			}
			wantNext := 0
			if tc.wantStatus == http.StatusNoContent {
				wantNext = 1
			}
			if nextCalls != wantNext {
				t.Fatalf("next calls = %d, want %d", nextCalls, wantNext)
			}
		})
	}
}

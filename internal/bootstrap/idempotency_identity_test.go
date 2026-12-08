package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
)

func TestIdempotencyIdentityUsesTrustedSession(t *testing.T) {
	for _, tc := range []struct {
		name    string
		session auth.SessionContext
		org     string
		subject string
	}{
		{
			name: "user",
			session: auth.SessionContext{
				OrganizationID: "org-trusted", OrganizationSlug: "acme",
				UserID: "user-1", ClientID: "client-1", Subject: "external-subject",
			},
			org: "org-trusted", subject: "user-1",
		},
		{
			name: "client credential",
			session: auth.SessionContext{
				OrganizationID: "org-trusted", ClientID: "client-1", Subject: "external-subject",
			},
			org: "org-trusted", subject: "client-1",
		},
		{
			name: "external subject",
			session: auth.SessionContext{
				OrganizationID: "org-trusted", Subject: "external-subject",
			},
			org: "org-trusted", subject: "external-subject",
		},
		{name: "missing session"},
		{
			name:    "authorized effective tenant",
			session: auth.SessionContext{OrganizationID: "org-session", UserID: "platform-admin"},
			org:     "org-effective", subject: "platform-admin",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			if tc.session != (auth.SessionContext{}) {
				ctx = auth.WithSessionContext(ctx, tc.session)
			}
			if tc.name == "authorized effective tenant" {
				ctx = tenantctx.WithTenantScope(ctx, tc.org, "effective", tenantctx.TenantFilterSuperAdmin)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/orders?organizationId=forged", nil).
				WithContext(ctx)
			req.Header.Set("X-Organization-Id", "forged")
			org, subject := idempotencyIdentity(req.Context())
			if org != tc.org || subject != tc.subject {
				t.Fatalf("identity=(%q,%q), want (%q,%q)", org, subject, tc.org, tc.subject)
			}
		})
	}
}

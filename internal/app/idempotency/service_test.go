package idempotency

import "testing"

func TestScopeFor(t *testing.T) {
	tests := []struct {
		name     string
		resource string
		orgID    string
		subject  string
		want     string
	}{
		{name: "organization and subject scoped", resource: "orders:/api/v1/orders", orgID: "org-1", subject: "u-1", want: "orders:/api/v1/orders:org-1:u-1"},
		{name: "empty organization keeps separators", resource: "orders:/api/v1/orders", orgID: "", subject: "u-1", want: "orders:/api/v1/orders::u-1"},
		{name: "empty subject keeps separators", resource: "orders:/api/v1/orders", orgID: "org-1", subject: "", want: "orders:/api/v1/orders:org-1:"},
		{name: "client credential subject", resource: "tokens:/oauth2/token", orgID: "org-1", subject: "client-1", want: "tokens:/oauth2/token:org-1:client-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ScopeFor(tt.resource, tt.orgID, tt.subject); got != tt.want {
				t.Fatalf("ScopeFor(%q, %q, %q) = %q, want %q", tt.resource, tt.orgID, tt.subject, got, tt.want)
			}
		})
	}
}

// TestScopeFor_UsersCannotCollide pins BE-E-01: two users in the same tenant
// sending the same key to the same path must land in different scopes, and an
// empty identity component can never alias another combination.
func TestScopeFor_UsersCannotCollide(t *testing.T) {
	a := ScopeFor("orders:/api/v1/orders", "org-1", "user-a")
	b := ScopeFor("orders:/api/v1/orders", "org-1", "user-b")
	if a == b {
		t.Fatalf("scopes for different users collide: %q", a)
	}
	if ScopeFor("orders:/p", "", "acme") == ScopeFor("orders:/p", "acme", "") {
		t.Fatal("empty org/user combinations alias each other")
	}
}

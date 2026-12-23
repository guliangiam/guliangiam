package notificationproviders

import (
	"testing"
)

// TestActorAuditFieldsKeepRequestEvidence 固定 G-12：Provider 写审计必须带
// actor/ip/ua/requestID/traceID，而不是全空串。
func TestActorAuditFieldsKeepRequestEvidence(t *testing.T) {
	actor := Actor{
		ID:        "user-1",
		IP:        "203.0.113.10",
		UserAgent: "console/1.0",
		Surface:   "management",
		RequestID: "req-1",
		TraceID:   "trace-1",
	}
	ip, userAgent, surface, requestID, traceID := actor.auditFields()
	if ip != actor.IP || userAgent != actor.UserAgent || surface != actor.Surface ||
		requestID != actor.RequestID || traceID != actor.TraceID {
		t.Fatalf("audit fields = %q %q %q %q %q", ip, userAgent, surface, requestID, traceID)
	}
}

// TestAuditSecretNamesNeverCarriesValues 确保审计只记录凭据键名。
func TestAuditSecretNamesNeverCarriesValues(t *testing.T) {
	names := auditSecretNames(map[string]string{
		"password":     "s3cr3t",
		"clientSecret": "another",
	})
	if len(names) != 2 || names[0] != "clientSecret" || names[1] != "password" {
		t.Fatalf("names = %v (must be sorted keys only)", names)
	}
}

// TestPatchedProviderFieldsListsOnlyTouchedFields 固定审计 payload 的字段口径。
func TestPatchedProviderFieldsListsOnlyTouchedFields(t *testing.T) {
	name := "smtp"
	enabled := true
	fields := patchedProviderFields(PatchNotificationProviderCommand{Name: &name, IsEnabled: &enabled})
	if len(fields) != 2 || fields[0] != "name" || fields[1] != "isEnabled" {
		t.Fatalf("fields = %v", fields)
	}
	if got := patchedProviderFields(PatchNotificationProviderCommand{}); len(got) != 0 {
		t.Fatalf("empty patch must not report fields, got %v", got)
	}
}

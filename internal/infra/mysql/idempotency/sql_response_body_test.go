package idempotency

import (
	"strings"
	"testing"
)

func TestQueryGetByScopeKeyExcludesExpiredRecords(t *testing.T) {
	if !strings.Contains(QueryGetByScopeKey, "AND expires_at > NOW()") {
		t.Fatal("QueryGetByScopeKey must not replay an expired idempotency record")
	}
}

func TestQueryCompleteStoresRawResponseBytes(t *testing.T) {
	if strings.Contains(QueryComplete, "CAST(? AS JSON)") {
		t.Fatal("QueryComplete must bind response_body as raw text, not normalized JSON")
	}
	if !strings.Contains(QueryComplete, "response_body = ?") {
		t.Fatal("QueryComplete must bind response_body directly")
	}
}

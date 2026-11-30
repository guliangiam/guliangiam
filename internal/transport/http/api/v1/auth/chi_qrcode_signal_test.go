package auth

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/transport/http/route"
)

func TestScanQRCodeRequestRejectsClientSuppliedMetadata(t *testing.T) {
	r := httptest.NewRequest("POST", "/api/v1/auth/qrcode/scan", strings.NewReader(`{"code":"qr-1","username":"scanner","ipAddress":"198.51.100.99","userAgent":"forged-agent"}`))
	r.Header.Set("Content-Type", "application/json")
	var request ScanQRCodeRequest
	require.ErrorContains(t, route.DecodeJSON(r, &request), "unknown field")
}

func TestScanQRCodeCommandUsesTrustedRequestMetadata(t *testing.T) {
	r := httptest.NewRequest("POST", "/api/v1/auth/qrcode/scan", strings.NewReader(`{"code":"qr-1","username":"scanner"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", "trusted-agent")
	r.RemoteAddr = "203.0.113.17:43210"
	var request ScanQRCodeRequest
	require.NoError(t, route.DecodeJSON(r, &request))

	command := request.toCommand(r, "session-user", "org-1")
	assert.Equal(t, "203.0.113.17", command.IPAddress)
	assert.Equal(t, "trusted-agent", command.UserAgent)
	assert.Equal(t, "session-user", command.ScannerUsername)
	assert.Equal(t, "org-1", command.ScannerOrganizationID)
}

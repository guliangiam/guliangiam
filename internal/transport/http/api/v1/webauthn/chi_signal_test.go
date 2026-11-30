package webauthn

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAuthenticationFinishCommandUsesTrustedRequestMetadata(t *testing.T) {
	r := httptest.NewRequest("POST", "/api/v1/auth/webauthn/authentication/finish", nil)
	r.Header.Set("User-Agent", "trusted-agent")
	r.RemoteAddr = "203.0.113.23:43210"
	request := WebAuthnAuthenticationFinishRequest{Username: "alice"}

	command := authenticationFinishCommand(r, request)
	assert.Equal(t, "203.0.113.23", command.IPAddress)
	assert.Equal(t, "trusted-agent", command.UserAgent)
}

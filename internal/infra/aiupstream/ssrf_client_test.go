package aiupstream

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 出站 SSRF 收敛（S-04）后，AI upstream 不再内置「无条件放行环回/私网」的
// isAllowedIP 判定；地址策略统一由 platform/ssrf.SafeDialContext +
// PROVIDER_ALLOW_PRIVATE_TARGETS 承担。拨号层默认拒绝/显式放行的回归见
// ssrf_rebind_test.go；DNS rebinding 固定 IP 的回归在 platform/ssrf 包。

// ── NewSSRFClient wiring ────────────────────────────────────────────────

func TestNewSSRFClient_ReturnsHTTPClient(t *testing.T) {
	client := NewSSRFClient(5 * time.Second)
	require.NotNil(t, client)
	assert.Equal(t, 5*time.Second, client.Timeout)

	transport, ok := client.Transport.(*http.Transport)
	require.True(t, ok, "Transport must be *http.Transport")
	assert.NotNil(t, transport.DialContext, "DialContext must be set")
	assert.NotNil(t, transport.Proxy, "Proxy should be set (env-based)")
	assert.NotNil(t, client.CheckRedirect, "redirects must share the platform credential/body policy")
}

func TestNewSSRFClient_WithZeroTimeout_SetsTransportTimeouts(t *testing.T) {
	client := NewSSRFClient(0)
	require.NotNil(t, client)

	transport := client.Transport.(*http.Transport)
	assert.Equal(t, 10*time.Second, transport.TLSHandshakeTimeout)
	assert.Equal(t, 90*time.Second, transport.IdleConnTimeout)
	assert.Equal(t, 1*time.Second, transport.ExpectContinueTimeout)
}

// 以下两个重定向用例使用 httptest 环回服务器；严格默认下环回被拒，因此显式
// 打开 PROVIDER_ALLOW_PRIVATE_TARGETS（与自托管 AI 网关部署的放行开关一致）。
func TestSSRFClientStripsCredentialsAndBodyOnCrossOriginRedirect(t *testing.T) {
	t.Setenv("PROVIDER_ALLOW_PRIVATE_TARGETS", "true")

	var targetAuth, targetBody, targetContentType string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetAuth = r.Header.Get("Authorization")
		targetContentType = r.Header.Get("Content-Type")
		body, _ := io.ReadAll(r.Body)
		targetBody = string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/catch", http.StatusTemporaryRedirect)
	}))
	defer origin.Close()

	client := NewSSRFClient(5 * time.Second)
	req, err := http.NewRequest(http.MethodPost, origin.URL+"/v1/chat", bytes.NewBufferString(`{"secret":"prompt"}`))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer ai-provider-key")
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.Empty(t, targetAuth)
	assert.Empty(t, targetContentType)
	assert.Empty(t, targetBody)
}

func TestSSRFClientPreservesBodyOnSameOriginRedirect(t *testing.T) {
	t.Setenv("PROVIDER_ALLOW_PRIVATE_TARGETS", "true")

	var targetAuth, targetBody string
	var origin *httptest.Server
	origin = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, origin.URL+"/final", http.StatusPermanentRedirect)
			return
		}
		targetAuth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		targetBody = string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer origin.Close()

	client := NewSSRFClient(5 * time.Second)
	req, err := http.NewRequest(http.MethodPost, origin.URL+"/start", bytes.NewBufferString(`{"prompt":"same-origin"}`))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer ai-provider-key")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.Equal(t, "Bearer ai-provider-key", targetAuth)
	assert.Equal(t, `{"prompt":"same-origin"}`, targetBody)
}

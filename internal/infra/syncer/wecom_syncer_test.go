package syncer

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	domainsyncers "github.com/guliangiam/guliangiam/internal/domain/syncers"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	weComTestCorpid     = "ww-corpid-secret-value"
	weComTestCorpsecret = "corpsecret-secret-value"
	weComTestToken      = "access-token-secret-value"
)

func TestRedactWeComSecrets(t *testing.T) {
	cases := []struct {
		name  string
		raw   string
		clean string // substring that must disappear
	}{
		{
			name:  "token endpoint url error with corpid and corpsecret",
			raw:   `Get "https://qyapi.weixin.qq.com/cgi-bin/gettoken?corpid=ww-corpid-secret-value&corpsecret=corpsecret-secret-value": dial tcp: i/o timeout`,
			clean: weComTestCorpsecret,
		},
		{
			name:  "directory url with access_token and other params",
			raw:   `Get "https://qyapi.weixin.qq.com/cgi-bin/user/list?access_token=access-token-secret-value&department_id=2": dial tcp: connection refused`,
			clean: weComTestToken,
		},
		{
			name:  "percent encoded secret value",
			raw:   `gettoken?corpid=ww%2Fcorpid&corpsecret=sec%2Fret%2B1 failed`,
			clean: "sec%2Fret%2B1",
		},
		{
			name:  "json body fragment",
			raw:   `upstream body {"errcode":0,"access_token":"access-token-secret-value","expires_in":7200}`,
			clean: weComTestToken,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			redacted := redactWeComSecrets(tc.raw)
			assert.NotContains(t, redacted, tc.clean)
			assert.Contains(t, redacted, weComSecretRedaction)
		})
	}

	// Non-credential text is untouched and parameter names survive.
	plain := "wecom dept list error: code=40013, msg=invalid corpid"
	assert.Equal(t, plain, redactWeComSecrets(plain))
	assert.Equal(t, "", redactWeComSecrets(""))

	redacted := redactWeComSecrets(`https://x/gettoken?corpid=ww1&corpsecret=s3cr3t`)
	assert.Contains(t, redacted, "corpid="+weComSecretRedaction)
	assert.Contains(t, redacted, "corpsecret="+weComSecretRedaction)
	assert.NotContains(t, redacted, "s3cr3t")
}

// withClosedWeComServer points APIURL at a closed local server and installs a
// proxy-free client so client.Do deterministically fails with a *url.Error
// carrying the full request URL.
func withClosedWeComServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	server.Close()

	prev := wecomHTTPClient
	wecomHTTPClient = func(time.Duration) *http.Client {
		return &http.Client{
			Timeout:   5 * time.Second,
			Transport: &http.Transport{Proxy: nil},
		}
	}
	t.Cleanup(func() { wecomHTTPClient = prev })
	return server
}

func TestWeComGetToken_TransportErrorRedactsCredentials(t *testing.T) {
	server := withClosedWeComServer(t)
	syncer := &WeComSyncer{}
	config := &SyncerConfig{
		APIURL:       server.URL,
		ClientID:     weComTestCorpid,
		ClientSecret: weComTestCorpsecret,
	}

	_, err := syncer.getWeComAccessToken(context.Background(), config)
	require.Error(t, err)

	msg := err.Error()
	assert.NotContains(t, msg, weComTestCorpid)
	assert.NotContains(t, msg, weComTestCorpsecret)
	assert.Contains(t, msg, "corpid="+weComSecretRedaction)
	assert.Contains(t, msg, "corpsecret="+weComSecretRedaction)

	// The original transport error stays reachable through the chain.
	var urlErr *url.Error
	assert.True(t, errors.As(err, &urlErr), "expected *url.Error in chain, got %T: %v", err, err)
}

func TestWeComListDepartments_TransportErrorRedactsAccessToken(t *testing.T) {
	server := withClosedWeComServer(t)
	syncer := &WeComSyncer{}

	depts, errs := syncer.listDepartments(context.Background(), weComTestToken, &SyncerConfig{APIURL: server.URL})
	assert.Empty(t, depts)
	require.Len(t, errs, 1)
	assert.NotContains(t, errs[0], weComTestToken)
	assert.Contains(t, errs[0], "access_token="+weComSecretRedaction)
}

func TestWeComListDepartmentUsers_TransportErrorRedactsAccessToken(t *testing.T) {
	server := withClosedWeComServer(t)
	syncer := &WeComSyncer{}

	users, errs := syncer.listDepartmentUsers(context.Background(), weComTestToken, &SyncerConfig{APIURL: server.URL}, 7)
	assert.Empty(t, users)
	require.Len(t, errs, 1)
	assert.NotContains(t, errs[0], weComTestToken)
	assert.Contains(t, errs[0], "access_token="+weComSecretRedaction)
}

// The successful gettoken call proves the bridged ClientID/ClientSecret are
// actually sent as the corpid/corpsecret query contract.
func TestWeComGetToken_SuccessSendsBridgedCredentials(t *testing.T) {
	var gotCorpid, gotCorpsecret string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCorpid = r.URL.Query().Get("corpid")
		gotCorpsecret = r.URL.Query().Get("corpsecret")
		writeJSON(w, map[string]any{"errcode": 0, "errmsg": "ok", "access_token": "fresh-token", "expires_in": 7200})
	}))
	defer server.Close()

	prev := wecomHTTPClient
	wecomHTTPClient = func(time.Duration) *http.Client {
		return &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil}}
	}
	defer func() { wecomHTTPClient = prev }()

	syncer := &WeComSyncer{}
	token, err := syncer.getWeComAccessToken(context.Background(), &SyncerConfig{
		APIURL:       server.URL,
		ClientID:     weComTestCorpid,
		ClientSecret: weComTestCorpsecret,
	})
	require.NoError(t, err)
	assert.Equal(t, "fresh-token", token)
	assert.Equal(t, weComTestCorpid, gotCorpid)
	assert.Equal(t, weComTestCorpsecret, gotCorpsecret)
}

// The app-layer bridge produces domain config; the infra adapter must pass the
// bridged fields through to the engine SyncerConfig unchanged.
func TestDomainConfigToInfra_WeComBridgeFieldsPassThrough(t *testing.T) {
	domainConfig := &domainsyncers.SyncEngineConfig{
		ProviderType: "wecom",
		Username:     "ww-corp-id",
		Password:     "corp-secret",
		ClientID:     "ww-corp-id",
		ClientSecret: "corp-secret",
	}

	infraConfig := domainConfigToInfra(domainConfig)
	assert.Equal(t, "ww-corp-id", infraConfig.ClientID)
	assert.Equal(t, "corp-secret", infraConfig.ClientSecret)
}

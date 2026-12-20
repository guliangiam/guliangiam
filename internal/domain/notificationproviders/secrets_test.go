package notificationproviders

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsSecretKey(t *testing.T) {
	cases := []struct {
		key  string
		want bool
	}{
		{"password", true},
		{"smtpPassword", true},
		{"app_secret", true},
		{"appSecret", true},
		{"apiKey", true},
		{"api_key", true},
		{"clientSecret", true},
		{"clientSecret2", true},
		{"accessToken", true},
		{"botToken", true},
		{"host", false},
		{"port", false},
		{"from", false},
		{"corpId", false},
		{"agentId", false},
		{"region", false},
		{"", false},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			assert.Equal(t, tc.want, IsSecretKey(tc.key))
		})
	}
}

func TestSplitConfig(t *testing.T) {
	t.Run("nil config", func(t *testing.T) {
		params, secrets := SplitConfig(nil)
		assert.Nil(t, params)
		assert.Nil(t, secrets)
	})

	t.Run("splits top-level string secrets", func(t *testing.T) {
		params, secrets := SplitConfig(map[string]any{
			"host":         "smtp.example.com",
			"port":         587,
			"password":     "smtp-password",
			"app_secret":   "wechat-app-secret",
			"clientSecret": "push-secret",
			"enabled":      true,
		})
		require.NotNil(t, params)
		require.NotNil(t, secrets)
		assert.Equal(t, map[string]any{
			"host":    "smtp.example.com",
			"port":    587,
			"enabled": true,
		}, params)
		assert.Equal(t, map[string]string{
			"password":     "smtp-password",
			"app_secret":   "wechat-app-secret",
			"clientSecret": "push-secret",
		}, secrets)
	})

	t.Run("keeps nested structures verbatim", func(t *testing.T) {
		nested := map[string]any{"apiKey": "nested-secret", "region": "cn"}
		items := []any{map[string]any{"token": "array-secret"}}
		params, secrets := SplitConfig(map[string]any{
			"nested": nested,
			"items":  items,
		})
		assert.Equal(t, map[string]any{"nested": nested, "items": items}, params)
		assert.Nil(t, secrets, "only top-level keys are partitioned")
	})

	t.Run("non-string secret values stay in params", func(t *testing.T) {
		params, secrets := SplitConfig(map[string]any{"password": 12345})
		assert.Equal(t, map[string]any{"password": 12345}, params)
		assert.Nil(t, secrets)
	})

	t.Run("no secret yields nil secrets", func(t *testing.T) {
		params, secrets := SplitConfig(map[string]any{"host": "smtp.example.com"})
		assert.Equal(t, map[string]any{"host": "smtp.example.com"}, params)
		assert.Nil(t, secrets)
	})

	t.Run("explicit empty secret stays a secret", func(t *testing.T) {
		params, secrets := SplitConfig(map[string]any{"host": "h", "password": ""})
		assert.Equal(t, map[string]any{"host": "h"}, params, "config must not keep the key")
		assert.Equal(t, map[string]string{"password": ""}, secrets)
	})
}

func TestFingerprintSecret(t *testing.T) {
	// sha256("secret") — a fixed vector keeps the audit/comparison contract stable.
	assert.Equal(t, "2bb80d537b1da3e38bd30361aa855686bde0eacd7162fef6a25fe97bf527a25b", FingerprintSecret("secret"))
	// Empty plaintext is not a stored credential, but the helper stays total.
	assert.Equal(t, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", FingerprintSecret(""))
	assert.NotEqual(t, FingerprintSecret("secret"), FingerprintSecret("secret2"))
	assert.Len(t, FingerprintSecret("any"), 64)
}

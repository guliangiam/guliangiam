package main

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
)

func TestNotificationSecretPairs(t *testing.T) {
	pairs := notificationSecretPairs(map[string]any{
		"host":             "smtp.example.com",
		"port":             587,
		"password":         "smtp-password",
		"clientSecret2":    "push-secret-2",
		"app_secret":       "wechat-secret",
		"emptySecret":      "",
		"nested":           map[string]any{"apiKey": "nested"},
		"credentialNumber": 42,
	})
	require.Len(t, pairs, 3)
	// Sorted by key so operator output and failure queues are stable.
	assert.Equal(t, "app_secret", pairs[0].Name)
	assert.Equal(t, "wechat-secret", pairs[0].Value)
	assert.Equal(t, "clientSecret2", pairs[1].Name)
	assert.Equal(t, "password", pairs[2].Name)
}

func TestNotificationSecretPairs_EmptyConfig(t *testing.T) {
	assert.Empty(t, notificationSecretPairs(nil))
	assert.Empty(t, notificationSecretPairs(map[string]any{"host": "h"}))
}

func TestNotificationConfigWithoutSecretKeysJSON(t *testing.T) {
	raw := []byte(`{"host":"smtp.example.com","port":587,"password":"p","clientSecret2":"s2","nested":{"apiKey":"nested"}}`)

	out, names, err := notificationConfigWithoutSecretKeysJSON(raw)
	require.NoError(t, err)
	assert.Equal(t, []string{"clientSecret2", "password"}, names)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(out, &decoded))
	assert.Equal(t, map[string]any{
		"host":   "smtp.example.com",
		"port":   float64(587),
		"nested": map[string]any{"apiKey": "nested"},
	}, decoded, "only top-level credential keys are removed")
}

func TestNotificationConfigWithoutSecretKeysJSON_NoSecrets(t *testing.T) {
	out, names, err := notificationConfigWithoutSecretKeysJSON([]byte(`{"host":"h"}`))
	require.NoError(t, err)
	assert.Empty(t, names)
	assert.JSONEq(t, `{"host":"h"}`, string(out))

	out, names, err = notificationConfigWithoutSecretKeysJSON(nil)
	require.NoError(t, err)
	assert.Empty(t, names)
	assert.JSONEq(t, `{}`, string(out))
}

func TestNotificationConfigWithoutSecretKeysJSON_Malformed(t *testing.T) {
	_, _, err := notificationConfigWithoutSecretKeysJSON([]byte(`not-json`))
	require.Error(t, err)
}

func TestNotificationSecretStageValid(t *testing.T) {
	for _, stage := range []string{"s1", "s2", "s3", "all"} {
		assert.True(t, notificationSecretStageValid(stage), stage)
	}
	for _, stage := range []string{"", "S1", "s4", "backfill"} {
		assert.False(t, notificationSecretStageValid(stage), stage)
	}
}

func TestCompareNotificationSecretState(t *testing.T) {
	const (
		providerID = "np-1"
		rowID      = "secret-1"
	)
	config := func(password string) []byte {
		return []byte(`{"host":"smtp.example.com","password":"` + password + `"}`)
	}

	t.Run("matching rows produce no failure", func(t *testing.T) {
		failures := compareNotificationSecretState(notificationSecretState{
			ID:     providerID,
			Config: config("smtp-password"),
			Rows: []notificationSecretRowState{{
				ID: rowID, Name: "password", Plaintext: "smtp-password",
				Fingerprint: domain.FingerprintSecret("smtp-password"),
			}},
		})
		assert.Empty(t, failures)
	})

	t.Run("missing row is reported", func(t *testing.T) {
		failures := compareNotificationSecretState(notificationSecretState{
			ID: providerID, Config: config("smtp-password"),
		})
		require.Len(t, failures, 1)
		assert.Equal(t, notificationSecretReasonMissing, failures[0].Reason)
		assert.Equal(t, "password", failures[0].SecretName)
		assert.Equal(t, providerID, failures[0].ProviderID)
	})

	t.Run("value drift is reported", func(t *testing.T) {
		failures := compareNotificationSecretState(notificationSecretState{
			ID:     providerID,
			Config: config("rotated-password"),
			Rows: []notificationSecretRowState{{
				ID: rowID, Name: "password", Plaintext: "smtp-password",
				Fingerprint: domain.FingerprintSecret("smtp-password"),
			}},
		})
		require.Len(t, failures, 1)
		assert.Equal(t, notificationSecretReasonValueDiff, failures[0].Reason)
	})

	t.Run("stored fingerprint mismatch is reported", func(t *testing.T) {
		failures := compareNotificationSecretState(notificationSecretState{
			ID:     providerID,
			Config: config("smtp-password"),
			Rows: []notificationSecretRowState{{
				ID: rowID, Name: "password", Plaintext: "smtp-password",
				Fingerprint: domain.FingerprintSecret("other"),
			}},
		})
		require.Len(t, failures, 1)
		assert.Equal(t, notificationSecretReasonFingerprint, failures[0].Reason)
	})

	t.Run("unreadable row is reported once", func(t *testing.T) {
		failures := compareNotificationSecretState(notificationSecretState{
			ID:     providerID,
			Config: config("smtp-password"),
			Rows: []notificationSecretRowState{{
				ID: rowID, Name: "password", Unreadable: true,
			}},
		})
		require.Len(t, failures, 1)
		assert.Equal(t, notificationSecretReasonUndecryptable, failures[0].Reason)
	})
}

func TestRecordNotificationSecretFailure(t *testing.T) {
	stats := notificationSecretStats{}
	for i := 0; i < 3; i++ {
		recordNotificationSecretFailure(&stats, 2, notificationSecretFailure{
			ProviderID: "np-1", SecretName: "password", Stage: "s2", Reason: notificationSecretReasonMissing,
		})
	}
	assert.Len(t, stats.Failures, 2)
	assert.True(t, stats.FailuresTruncated)

	unlimited := notificationSecretStats{}
	recordNotificationSecretFailure(&unlimited, 0, notificationSecretFailure{ProviderID: "np-1"})
	assert.Len(t, unlimited.Failures, 1)
	assert.False(t, unlimited.FailuresTruncated)
}

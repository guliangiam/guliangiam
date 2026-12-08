package notificationproviders

import (
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	"github.com/stretchr/testify/assert"
)

func TestToListItem(t *testing.T) {
	now := time.Now()
	p := &domain.NotificationProvider{
		ID: "np-1", OrganizationID: "org-1", Name: "webhook",
		ProviderType: "webhook", WebhookURL: "https://example.com/hook",
		IsEnabled: true, CreatedAt: now, UpdatedAt: now,
	}
	item := toListItem(p)
	assert.Equal(t, "np-1", item.ID)
	assert.Equal(t, "webhook", item.Name)
	assert.Equal(t, "https://example.com/hook", item.WebhookURL)
}

func TestToDetail(t *testing.T) {
	p := &domain.NotificationProvider{
		ID: "np-1", OrganizationID: "org-1", Name: "webhook",
		AccessToken: "token123", Config: map[string]any{"key": "val"}, Revision: 1,
	}
	detail := toDetail(p)
	assert.Equal(t, "np-1", detail.ID)
	assert.True(t, detail.AccessTokenSet)
	assert.Equal(t, "to***23", detail.AccessTokenMasked)
	assert.Equal(t, int64(1), detail.Revision)
}

func TestToDetail_RedactsConfigCredentialsWithoutMutatingStoredRow(t *testing.T) {
	storedSecret := "push-client-secret-value"
	p := &domain.NotificationProvider{
		ID: "np-push", OrganizationID: "org-1", ProviderType: "pushbullet",
		Config: map[string]any{
			"clientId":     "client-id",
			"clientSecret": storedSecret,
			"nested":       map[string]any{"clientSecret2": "second-secret-value", "region": "cn"},
			"items":        []any{map[string]any{"apiKey": "array-api-key", "name": "visible"}},
		},
	}

	detail := toDetail(p)
	assert.Equal(t, "pu***ue", detail.Config["clientSecret"])
	assert.NotEqual(t, storedSecret, detail.Config["clientSecret"])
	assert.Equal(t, "client-id", detail.Config["clientId"])
	nested := detail.Config["nested"].(map[string]any)
	assert.Equal(t, "se***ue", nested["clientSecret2"])
	assert.Equal(t, "cn", nested["region"])
	items := detail.Config["items"].([]any)
	assert.Equal(t, "ar***ey", items[0].(map[string]any)["apiKey"])
	// The read projection must not destroy the runtime resolver's stored value.
	assert.Equal(t, storedSecret, p.Config["clientSecret"])
}

func TestMergeNotificationConfig_PreservesMaskedSecretsAndAllowsExplicitClear(t *testing.T) {
	existing := map[string]any{
		"clientId":      "client-id",
		"clientSecret":  "stored-secret",
		"clientSecret2": "stored-secret-2",
		"regionId":      "cn-shanghai",
	}
	masked := redactNotificationConfig(existing)

	merged := mergeNotificationConfig(existing, map[string]any{
		"clientId":      "client-id",
		"clientSecret":  masked["clientSecret"],
		"clientSecret2": "",
		"regionId":      "cn-beijing",
	})
	assert.Equal(t, "stored-secret", merged["clientSecret"])
	// Empty string remains an explicit clear; the console omits blank fields.
	assert.Equal(t, "", merged["clientSecret2"])
	assert.Equal(t, "cn-beijing", merged["regionId"])

	replaced := mergeNotificationConfig(existing, map[string]any{
		"clientSecret": "new-plaintext-secret",
	})
	assert.Equal(t, "new-plaintext-secret", replaced["clientSecret"])

	withArray := map[string]any{
		"items": []any{map[string]any{"apiKey": "array-secret-value", "name": "first"}},
	}
	maskedArray := redactNotificationConfig(withArray)
	mergedArray := mergeNotificationConfig(withArray, maskedArray)
	items := mergedArray["items"].([]any)
	assert.Equal(t, "array-secret-value", items[0].(map[string]any)["apiKey"])
}

func TestToDetail_NoAccessToken(t *testing.T) {
	p := &domain.NotificationProvider{ID: "np-2", OrganizationID: "org-1"}
	detail := toDetail(p)
	assert.False(t, detail.AccessTokenSet)
	assert.Empty(t, detail.AccessTokenMasked)
}

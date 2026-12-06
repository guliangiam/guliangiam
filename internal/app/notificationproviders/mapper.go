package notificationproviders

import (
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	"github.com/guliangiam/guliangiam/internal/platform/redact"
)

func toListItem(provider *domain.NotificationProvider) NotificationProviderListItem {
	return NotificationProviderListItem{
		ID:             provider.ID,
		OrganizationID: provider.OrganizationID,
		Name:           provider.Name,
		ProviderType:   provider.ProviderType,
		WebhookURL:     provider.WebhookURL,
		IsEnabled:      provider.IsEnabled,
		CreatedAt:      provider.CreatedAt,
		UpdatedAt:      provider.UpdatedAt,
	}
}

func toDetail(provider *domain.NotificationProvider) NotificationProviderDetail {
	return NotificationProviderDetail{
		NotificationProviderListItem: toListItem(provider),
		AccessTokenSet:               provider.AccessToken != "",
		AccessTokenMasked:            maskSecret(provider.AccessToken),
		Config:                       redactNotificationConfig(provider.Config),
		Revision:                     provider.Revision,
	}
}

// isNotificationSecretKey recognizes the platform vocabulary plus numbered
// variants such as clientSecret2 (the canonical redact matcher does not treat
// a trailing "2" as a suffix).
func isNotificationSecretKey(key string) bool {
	return redact.IsSensitiveField(key) ||
		redact.IsSensitiveField(strings.TrimRight(key, "0123456789"))
}

// redactNotificationConfig copies the JSON object and masks credential-like
// keys. Push MFA reads clientSecret/clientSecret2 from this same map, so
// returning it verbatim to management readers disclosed usable credentials.
// The stored domain row/runtime resolver is deliberately untouched.
func redactNotificationConfig(config map[string]any) map[string]any {
	if config == nil {
		return nil
	}
	out := make(map[string]any, len(config))
	for key, value := range config {
		switch typed := value.(type) {
		case string:
			if typed != "" && isNotificationSecretKey(key) {
				out[key] = maskSecret(typed)
			} else {
				out[key] = typed
			}
		case map[string]any:
			out[key] = redactNotificationConfig(typed)
		case []any:
			items := make([]any, len(typed))
			for i, item := range typed {
				if nested, ok := item.(map[string]any); ok {
					items[i] = redactNotificationConfig(nested)
				} else {
					items[i] = item
				}
			}
			out[key] = items
		default:
			out[key] = value
		}
	}
	return out
}

// mergeNotificationConfig preserves stored credentials when the client echoes
// a masked read projection or leaves a secret editor blank. Non-secret keys use
// full-map replacement semantics: omitted keys are removed, so channel forms
// must send their complete editable config.
func mergeNotificationConfig(existing, incoming map[string]any) map[string]any {
	out := make(map[string]any, len(incoming))
	for key, value := range incoming {
		if currentMap, currentOK := existing[key].(map[string]any); currentOK {
			if incomingMap, incomingOK := value.(map[string]any); incomingOK {
				out[key] = mergeNotificationConfig(currentMap, incomingMap)
				continue
			}
		}
		if currentItems, currentOK := existing[key].([]any); currentOK {
			if incomingItems, incomingOK := value.([]any); incomingOK {
				out[key] = mergeNotificationConfigItems(currentItems, incomingItems)
				continue
			}
		}
		if isNotificationSecretKey(key) {
			if text, ok := value.(string); ok {
				if current, exists := existing[key].(string); exists && current != "" &&
					text == maskSecret(current) {
					out[key] = current
					continue
				}
			}
		}
		out[key] = value
	}
	return out
}

// mergeNotificationConfigItems preserves masked credentials inside arrays.
// Items are positional JSON objects (e.g. multiple push recipients/channels);
// array length and non-secret values otherwise follow the incoming replacement.
func mergeNotificationConfigItems(existing, incoming []any) []any {
	out := make([]any, len(incoming))
	for i, value := range incoming {
		current, _ := existing[i].(map[string]any)
		switch typed := value.(type) {
		case map[string]any:
			if current != nil {
				out[i] = mergeNotificationConfig(current, typed)
			} else {
				out[i] = typed
			}
		case []any:
			currentItems, _ := existing[i].([]any)
			out[i] = mergeNotificationConfigItems(currentItems, typed)
		default:
			out[i] = value
		}
	}
	return out
}

// maskSecret returns first 2 chars + *** + last 2 chars, or empty string.
// Short secrets (< 6 chars) return fully masked "******".
func maskSecret(s string) string {
	if s == "" {
		return ""
	}
	if len(s) < 6 {
		return "******"
	}
	return s[:2] + "***" + s[len(s)-2:]
}

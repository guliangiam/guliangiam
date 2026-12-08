package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	domainnotifications "github.com/guliangiam/guliangiam/internal/domain/notifications"
	"github.com/guliangiam/guliangiam/internal/infra/notification"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/ssrf"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingNotificationFactory struct {
	providerType string
	notification *domainnotifications.SendNotification
}

func (f *recordingNotificationFactory) SendNotification(_ context.Context, providerType string, notification *domainnotifications.SendNotification) error {
	f.providerType = providerType
	f.notification = notification
	return nil
}

func TestDefaultPushNotifierProjectsProviderMetadata(t *testing.T) {
	for _, tc := range []struct {
		name         string
		providerType string
		config       pushProviderConfig
		metadataKey  string
		metadata     string
		expectedType string
		recipient    string
	}{
		{
			name:         "pushbullet token",
			providerType: "Pushbullet",
			config:       pushProviderConfig{clientSecret: "synthetic-token"},
			metadataKey:  "accessToken",
			metadata:     "synthetic-token",
			expectedType: "pushbullet",
			recipient:    "receiver",
		},
		{
			name:         "slack webhook",
			providerType: "slack",
			config:       pushProviderConfig{clientSecret: "https://hooks.example.com/synthetic"},
			metadataKey:  "webhook_url",
			metadata:     "https://hooks.example.com/synthetic",
			expectedType: "slack",
			recipient:    "https://hooks.example.com/synthetic",
		},
		{
			name:         "bark receiver only",
			providerType: "bark",
			config:       pushProviderConfig{},
			metadataKey:  "deviceKey",
			metadata:     "receiver",
			expectedType: "bark",
			recipient:    "receiver",
		},
		{
			name:         "bark receiver overrides provider key",
			providerType: "bark",
			config:       pushProviderConfig{clientSecret: "provider-device-key"},
			metadataKey:  "deviceKey",
			metadata:     "receiver",
			expectedType: "bark",
			recipient:    "receiver",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			factory := &recordingNotificationFactory{}
			notifier := NewDefaultPushNotifier(factory)

			err := notifier.Send(context.Background(), tc.providerType, tc.config, "receiver", "title", "body")

			require.NoError(t, err)
			assert.Equal(t, tc.metadata, factory.notification.Metadata[tc.metadataKey])
			assert.Equal(t, tc.expectedType, factory.providerType)
			assert.Equal(t, tc.recipient, factory.notification.Recipient)
			assert.Equal(t, "title", factory.notification.Subject)
			assert.Equal(t, "body", factory.notification.Content)
		})
	}
}

func TestDefaultPushNotifierDeliversNativeWebhook(t *testing.T) {
	var requests int
	var requestPath string
	var payload map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		requestPath = r.URL.RequestURI()
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode notification: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	webhookURL, err := url.Parse(server.URL)
	require.NoError(t, err)
	webhookURL.Path = "/synthetic-push-webhook"
	notifier := notification.NewSlackNotifier()
	notifier.HTTPClient = ssrf.SafeHTTPClientWithAllowlist(time.Second, []string{webhookURL.Hostname()})
	factory := notification.NewFactory()
	factory.Register("slack", notifier)

	err = NewDefaultPushNotifier(factory).Send(context.Background(), "slack", pushProviderConfig{
		clientSecret: webhookURL.String(),
	}, "synthetic-user-receiver", "synthetic title", "synthetic body")
	require.NoError(t, err)
	assert.Equal(t, 1, requests)
	assert.Equal(t, webhookURL.RequestURI(), requestPath)
	assert.Equal(t, "synthetic body", payload["text"])
}

func TestDefaultPushNotifierWithoutFactoryIsUnavailable(t *testing.T) {
	err := NewDefaultPushNotifier(nil).Send(context.Background(), "pushbullet", pushProviderConfig{}, "receiver", "title", "body")

	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnavailable, apperrors.FromError(err).Code)
}

func TestDefaultPushNotifierUsesConfiguredWebhookAsRecipient(t *testing.T) {
	for _, tc := range []struct {
		name         string
		providerType string
		config       pushProviderConfig
		webhook      string
	}{
		{name: "slack", providerType: "slack", config: pushProviderConfig{clientSecret: "https://hooks.example.com/synthetic-slack"}, webhook: "https://hooks.example.com/synthetic-slack"},
		{name: "lark", providerType: "lark", config: pushProviderConfig{clientSecret: "https://hooks.example.com/synthetic-lark"}, webhook: "https://hooks.example.com/synthetic-lark"},
		{name: "wecom", providerType: "wecom", config: pushProviderConfig{clientSecret: "https://hooks.example.com/synthetic-wecom"}, webhook: "https://hooks.example.com/synthetic-wecom"},
		{name: "dingtalk", providerType: "dingtalk", config: pushProviderConfig{clientID: "synthetic-dingtalk-token"}, webhook: "https://oapi.dingtalk.com/robot/send?access_token=synthetic-dingtalk-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			factory := &recordingNotificationFactory{}
			notifier := NewDefaultPushNotifier(factory)

			require.NoError(t, notifier.Send(context.Background(), tc.providerType, tc.config, "user-device-receiver", "title", "body"))
			assert.Equal(t, tc.webhook, factory.notification.Recipient)
			assert.Equal(t, tc.webhook, factory.notification.Metadata["webhook_url"])
		})
	}
}

package notification

import (
	"context"
	"net/http"
	"testing"

	domainnotifications "github.com/guliangiam/guliangiam/internal/domain/notifications"
	"github.com/stretchr/testify/require"
)

func TestFactorySendNotificationResolvesRecipientWebhook(t *testing.T) {
	providerTypes := []string{"dingtalk", "lark", "wecom", "slack", "discord", "rocketchat", "teams"}
	scenarios := []struct {
		name      string
		recipient string
		expected  string
	}{
		{
			name:     "metadata fallback",
			expected: "https://provider.example.com/webhook?token=synthetic",
		},
		{
			name:      "explicit recipient takes precedence",
			recipient: "https://recipient.example.com/webhook?token=synthetic",
			expected:  "https://recipient.example.com/webhook?token=synthetic",
		},
	}

	for _, providerType := range providerTypes {
		t.Run(providerType, func(t *testing.T) {
			for _, scenario := range scenarios {
				t.Run(scenario.name, func(t *testing.T) {
					client, recorded := captureClient(http.StatusOK, `{"errcode":0,"code":0,"status":0,"ok":true}`)
					factory := NewFactory()
					factory.Register(providerType, newRecipientWebhookNotifier(providerType, client))

					err := factory.SendNotification(context.Background(), providerType, &domainnotifications.SendNotification{
						Type:      providerType,
						Recipient: scenario.recipient,
						Subject:   "synthetic subject",
						Content:   "synthetic content",
						Metadata: map[string]interface{}{
							"webhook_url": "https://provider.example.com/webhook?token=synthetic",
						},
					})
					require.NoError(t, err)
					require.NotNil(t, recorded.url)
					require.Equal(t, scenario.expected, recorded.url.String())
				})
			}
		})
	}
}

func TestFactorySendNotificationPreservesOtherRecipientSemantics(t *testing.T) {
	for _, providerType := range []string{"email", "bark", "webpush"} {
		t.Run(providerType, func(t *testing.T) {
			factory := NewFactory()
			recorder := &recipientRecordingProvider{}
			factory.Register(providerType, recorder)

			err := factory.SendNotification(context.Background(), providerType, &domainnotifications.SendNotification{
				Type:     providerType,
				Metadata: map[string]interface{}{"webhook_url": "https://provider.example.com/webhook"},
			})
			require.NoError(t, err)
			require.NotNil(t, recorder.notification)
			require.Empty(t, recorder.notification.Recipient)
		})
	}
}

func TestFactorySendNotificationRejectsInvalidWebhookMetadata(t *testing.T) {
	for _, value := range []interface{}{nil, 42} {
		t.Run("metadata_webhook_url="+stringifyWebhookMetadata(value), func(t *testing.T) {
			client, recorded := captureClient(http.StatusOK, `{}`)
			factory := NewFactory()
			factory.Register("slack", newRecipientWebhookNotifier("slack", client))

			err := factory.SendNotification(context.Background(), "slack", &domainnotifications.SendNotification{
				Type:     "slack",
				Metadata: map[string]interface{}{"webhook_url": value},
			})
			require.Error(t, err)
			require.Nil(t, recorded.url)
		})
	}
}

func newRecipientWebhookNotifier(providerType string, client *http.Client) Provider {
	switch providerType {
	case "dingtalk":
		notifier := NewDingTalkNotifier()
		notifier.HTTPClient = client
		return notifier
	case "lark":
		notifier := NewLarkNotifier()
		notifier.HTTPClient = client
		return notifier
	case "wecom":
		notifier := NewWeComNotifier()
		notifier.HTTPClient = client
		return notifier
	case "slack":
		notifier := NewSlackNotifier()
		notifier.HTTPClient = client
		return notifier
	case "discord":
		notifier := NewDiscordNotifier()
		notifier.HTTPClient = client
		return notifier
	case "rocketchat":
		notifier := NewRocketChatNotifier()
		notifier.HTTPClient = client
		return notifier
	case "teams":
		notifier := NewTeamsNotifier()
		notifier.HTTPClient = client
		return notifier
	default:
		panic("unsupported test webhook provider: " + providerType)
	}
}

type recipientRecordingProvider struct {
	notification *Notification
}

func (p *recipientRecordingProvider) Send(_ context.Context, notification *Notification) error {
	p.notification = notification
	return nil
}

func stringifyWebhookMetadata(value interface{}) string {
	if value == nil {
		return "missing"
	}
	return "invalid_type"
}

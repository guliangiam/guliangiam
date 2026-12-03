package bootstrap

import (
	"errors"
	"testing"

	"github.com/guliangiam/guliangiam/internal/infra/notification"
)

func TestPushTokenNotificationBuilderUsesRecordCredential(t *testing.T) {
	for _, tc := range []struct {
		providerType string
		metadataKey  string
		readToken    func(notification.Provider) string
	}{
		{providerType: "telegram", metadataKey: "botToken", readToken: func(provider notification.Provider) string {
			return provider.(*notification.TelegramNotifier).BotToken
		}},
		{providerType: "pushover", metadataKey: "appToken", readToken: func(provider notification.Provider) string {
			return provider.(*notification.PushoverNotifier).AppToken
		}},
		{providerType: "pushbullet", metadataKey: "accessToken", readToken: func(provider notification.Provider) string {
			return provider.(*notification.PushbulletNotifier).AccessToken
		}},
	} {
		t.Run(tc.providerType, func(t *testing.T) {
			builder := newPushTokenNotificationBuilder(tc.providerType, func() (notification.Provider, error) {
				return nil, errors.New("static fallback must not be used")
			})

			provider, err := builder(&notification.Notification{Metadata: map[string]any{tc.metadataKey: "synthetic-record-token"}})

			if err != nil {
				t.Fatalf("builder() error = %v", err)
			}
			if got := tc.readToken(provider); got != "synthetic-record-token" {
				t.Fatalf("token = %q, want record credential", got)
			}
		})
	}
}

func TestPushTokenNotificationBuilderFallsBackWithoutRecordCredential(t *testing.T) {
	expected := notification.NewTelegramNotifier("synthetic-static-token")
	builder := newPushTokenNotificationBuilder("telegram", func() (notification.Provider, error) {
		return expected, nil
	})

	provider, err := builder(&notification.Notification{Metadata: map[string]any{"botToken": "  "}})

	if err != nil {
		t.Fatalf("builder() error = %v", err)
	}
	if provider != expected {
		t.Fatalf("builder() provider = %T, want static fallback", provider)
	}
}

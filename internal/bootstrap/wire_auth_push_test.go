package bootstrap

import (
	"context"
	"os"
	"strings"
	"testing"

	appauth "github.com/guliangiam/guliangiam/internal/app/auth"
	"github.com/guliangiam/guliangiam/internal/infra/notification"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/outbox"
)

func TestPushNotifierSourceBeforeAssemblyIsRetryable(t *testing.T) {
	source := pushNotifierSource{}
	err := source.Send(context.Background(), "pushbullet", appauth.PushProviderConfig{}, "receiver", "title", "body")
	if err == nil || outbox.IsPermanent(err) || apperrors.FromError(err).Code != apperrors.CodeUnavailable {
		t.Fatalf("Send() error = %v, want retryable unavailable", err)
	}
}

func TestPushNotifierSourceRejectsNilNotifierAsRetryable(t *testing.T) {
	source := pushNotifierSource{load: func() appauth.PushNotifier { return nil }}
	err := source.Send(context.Background(), "pushbullet", appauth.PushProviderConfig{}, "receiver", "title", "body")
	if err == nil || outbox.IsPermanent(err) || apperrors.FromError(err).Code != apperrors.CodeUnavailable {
		t.Fatalf("Send() error = %v, want retryable unavailable", err)
	}
}

func TestWirePushMfaNotifierUsesNotificationFactory(t *testing.T) {
	authService := appauth.NewService(nil)
	factory := notification.NewFactory()

	wirePushMfaNotifier(&authService, factory)

	if authService.PushNotifier == nil {
		t.Fatal("PushNotifier must use the production notification factory")
	}
}

func TestRuntimeStoresPushNotifierAfterAuthSecurity(t *testing.T) {
	source, err := os.ReadFile("runtime.go")
	if err != nil {
		t.Fatal(err)
	}
	assembly := strings.Index(string(source), "authDeps, err := wireAuthSecurity(")
	store := strings.Index(string(source), "pushNotifier.store(services.AuthService.PushNotifier)")
	if assembly < 0 || store < 0 || store < assembly {
		t.Fatalf("runtime must publish the push notifier only after wireAuthSecurity injects it: assembly=%d store=%d", assembly, store)
	}
}

package auth

import (
	"context"
	"strings"
	"time"

	"github.com/guliangiam/guliangiam/internal/app/mfa"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const sessionTTL = 30 * 24 * time.Hour
const shortSessionTTL = 24 * time.Hour
const mfaChallengeTTL = 10 * time.Minute

const (
	LoginStatusSuccess     = "success"
	LoginStatusMfaRequired = "mfa_required"
	LoginStatusMfaSetup    = "required_mfa_setup"
	mfaTypeTotp            = "totp"
	mfaTypeEmail           = "email"
	mfaTypeSms             = "sms"
	mfaTypeRadius          = "radius"
	mfaTypePush            = "push"
	mfaTypeRecovery        = "recovery"
	tokenPrefixMaxLength   = 18
)

type radiusProviderConfig = mfa.RadiusProviderConfig

type PushProviderConfig = pushProviderConfig

type pushProviderConfig struct {
	providerType  string
	clientID      string
	clientSecret  string
	clientID2     string
	clientSecret2 string
	appID         string
	method        string
	title         string
	metadata      string
	regionID      string
	webhookURL    string
	accessToken   string
	nativeConfig  map[string]any
}

var resolveRadiusProvider = func(ctx context.Context, tx appuow.UnitOfWork, providerID, organizationID string) (radiusProviderConfig, error) {
	if tx == nil {
		return radiusProviderConfig{}, apperrors.NewUnauthorized("radius mfa provider is not configured for the user")
	}
	return mfa.ResolveRadiusProvider(ctx, tx.Providers(), providerID, organizationID)
}

var verifyRadiusCredentials = mfa.VerifyRadiusCredentials

var resolvePushProvider = func(ctx context.Context, tx appuow.UnitOfWork, providerID, organizationID string) (pushProviderConfig, error) {
	if tx == nil || tx.Providers() == nil || tx.NotificationProviders() == nil || strings.TrimSpace(organizationID) == "" {
		return pushProviderConfig{}, apperrors.NewUnauthorized("push mfa provider is not configured for the user")
	}

	provider, err := tx.Providers().GetByIDForOrganization(ctx, strings.TrimSpace(providerID), organizationID)
	if err != nil {
		if apperrors.FromError(err).Code == apperrors.CodeNotFound {
			return pushProviderConfig{}, apperrors.NewUnauthorized("push mfa provider is not configured for the user")
		}
		return pushProviderConfig{}, err
	}
	if provider == nil || provider.OrganizationID != organizationID ||
		provider.Category != providerdomain.CategoryNotification || !provider.Enabled {
		return pushProviderConfig{}, apperrors.NewUnauthorized("push mfa provider is not configured for the user")
	}

	providerType := strings.TrimSpace(string(provider.ProviderType))
	if err := validatePushProviderType(providerType); err != nil {
		return pushProviderConfig{}, apperrors.NewUnauthorized("push mfa provider type is not supported")
	}
	native, err := tx.NotificationProviders().GetByIDForOrganization(ctx, provider.ID, organizationID)
	if err != nil {
		if apperrors.FromError(err).Code == apperrors.CodeNotFound {
			return pushProviderConfig{}, apperrors.NewUnauthorized("push mfa provider is not configured for the user")
		}
		return pushProviderConfig{}, err
	}
	if native == nil || native.OrganizationID != organizationID || !native.IsEnabled ||
		!strings.EqualFold(native.ProviderType, providerType) {
		return pushProviderConfig{}, apperrors.NewUnauthorized("push mfa provider is not configured for the user")
	}

	resolved := pushProviderConfig{
		providerType:  providerType,
		clientID:      stringConfigValue(native.Config, "clientId"),
		clientSecret:  stringConfigValue(native.Config, "clientSecret"),
		clientID2:     stringConfigValue(native.Config, "clientId2"),
		clientSecret2: stringConfigValue(native.Config, "clientSecret2"),
		appID:         stringConfigValue(native.Config, "appId"),
		method:        stringConfigValue(native.Config, "method"),
		title:         stringConfigValue(native.Config, "title"),
		metadata:      stringConfigValue(native.Config, "metadata"),
		regionID:      stringConfigValue(native.Config, "regionId"),
		webhookURL:    strings.TrimSpace(native.WebhookURL),
		accessToken:   strings.TrimSpace(native.AccessToken),
		nativeConfig:  native.Config,
	}
	switch strings.ToLower(providerType) {
	case "pushbullet", "pushover", "telegram":
		if resolved.accessToken == "" {
			return pushProviderConfig{}, apperrors.NewUnauthorized("push mfa provider access token is not configured")
		}
	case "slack", "dingtalk", "lark", "wecom":
		if resolved.webhookURL == "" {
			return pushProviderConfig{}, apperrors.NewUnauthorized("push mfa provider webhook url is not configured")
		}
	}
	return resolved, nil
}

// sendPushAuthentication remains an injectable test seam. Production Push MFA
// delivery exclusively runs through PushMfaOutboxHandler after commit.
var sendPushAuthentication = func(ctx context.Context, config pushProviderConfig, receiver string, title string, message string) error {
	notifier := NewDefaultPushNotifier(nil)
	return notifier.Send(ctx, config.providerType, config, receiver, title, message)
}

type LoginResult struct {
	SessionID string
	// SessionCredential is the one-time plaintext cookie value. It is distinct
	// from SessionID (internal UUID) and must only be written to Set-Cookie.
	SessionCredential string `json:"-"`
	Response          LoginResponse
	// RememberMeToken is the rotated/new plaintext handed to the client exactly
	// once. Empty when no remember-me flow took part in this login.
	RememberMeToken     string
	RememberMeExpiresAt *time.Time
}

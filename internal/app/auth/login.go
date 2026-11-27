package auth

import (
	"context"
	"strings"
	"time"

	"github.com/guliangiam/guliangiam/internal/app/mfa"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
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
}

var resolveRadiusProvider = func(ctx context.Context, tx appuow.UnitOfWork, providerID, organizationID string) (radiusProviderConfig, error) {
	if tx == nil {
		return radiusProviderConfig{}, apperrors.NewUnauthorized("radius mfa provider is not configured for the user")
	}
	return mfa.ResolveRadiusProvider(ctx, tx.Providers(), providerID, organizationID)
}

var verifyRadiusCredentials = mfa.VerifyRadiusCredentials

var resolvePushProvider = func(ctx context.Context, tx appuow.UnitOfWork, providerID string) (pushProviderConfig, error) {
	if tx == nil {
		return pushProviderConfig{}, apperrors.NewUnauthorized("push mfa provider is not configured for the user")
	}

	provider, err := tx.Providers().GetByID(ctx, strings.TrimSpace(providerID))
	if err != nil {
		return pushProviderConfig{}, err
	}
	config, err := tx.Providers().GetConfig(ctx, provider.ID)
	if err != nil {
		return pushProviderConfig{}, err
	}

	providerType := firstNonEmpty(string(provider.ProviderType), stringConfigValue(config.Config, "type"))
	if providerType == "" {
		return pushProviderConfig{}, apperrors.NewUnauthorized("push mfa provider type is not configured")
	}

	return pushProviderConfig{
		providerType:  providerType,
		clientID:      firstNonEmpty(provider.ClientID, stringConfigValue(config.Config, "clientId")),
		clientSecret:  firstNonEmpty(provider.ClientSecret, stringConfigValue(config.Config, "clientSecret")),
		clientID2:     stringConfigValue(config.Config, "clientId2"),
		clientSecret2: stringConfigValue(config.Config, "clientSecret2"),
		appID:         firstNonEmpty(provider.AppId, stringConfigValue(config.Config, "appId")),
		method:        firstNonEmpty(provider.Method, stringConfigValue(config.Config, "method")),
		title:         stringConfigValue(config.Config, "title"),
		metadata:      stringConfigValue(config.Config, "metadata"),
		regionID:      stringConfigValue(config.Config, "regionId"),
	}, nil
}

var sendPushAuthentication = func(ctx context.Context, config pushProviderConfig, receiver string, title string, message string) error {
	notifier := NewDefaultPushNotifier(nil)
	return notifier.Send(ctx, config.providerType, config, receiver, title, message)
}

type LoginResult struct {
	SessionID string
	Response  LoginResponse
	// RememberMeToken is the rotated/new plaintext handed to the client exactly
	// once. Empty when no remember-me flow took part in this login.
	RememberMeToken     string
	RememberMeExpiresAt *time.Time
}

package mfa

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/radiusauth"
	"layeh.com/radius"
	"layeh.com/radius/rfc2865"
)

const (
	defaultRadiusPort    = 1812
	radiusRequestTimeout = 10 * time.Second
)

type RadiusProviderConfig struct {
	Host                        string
	Port                        int
	SharedSecret                string
	RequireMessageAuthenticator bool
}

func ResolveRadiusProvider(ctx context.Context, repository providerdomain.Repository, providerID, organizationID string) (RadiusProviderConfig, error) {
	if repository == nil {
		return RadiusProviderConfig{}, apperrors.NewUnauthorized("radius mfa provider is not configured for the user")
	}

	organizationID = strings.TrimSpace(organizationID)
	provider, err := repository.GetByIDForOrganization(ctx, strings.TrimSpace(providerID), organizationID)
	if err != nil {
		return RadiusProviderConfig{}, err
	}
	if provider == nil || provider.OrganizationID != organizationID {
		return RadiusProviderConfig{}, apperrors.NewNotFound("radius mfa provider not found")
	}
	if !provider.Enabled || provider.Category != providerdomain.CategoryMFA || !strings.EqualFold(string(provider.ProviderType), "radius") {
		return RadiusProviderConfig{}, apperrors.NewUnauthorized("radius mfa provider is not available")
	}
	config, err := repository.GetConfig(ctx, provider.ID)
	if err != nil {
		return RadiusProviderConfig{}, err
	}

	host := firstNonEmpty(
		stringConfigValue(config.Config, "host"),
		hostFromProviderURL(provider.ProviderURL),
	)
	if host == "" {
		return RadiusProviderConfig{}, apperrors.NewUnauthorized("radius mfa provider host is not configured")
	}

	secret := firstNonEmpty(
		strings.TrimSpace(provider.ClientSecret),
		stringConfigValue(config.Config, "sharedSecret"),
	)
	if secret == "" {
		return RadiusProviderConfig{}, apperrors.NewUnauthorized("radius mfa provider shared secret is not configured")
	}

	port := intConfigValue(config.Config, "port")
	if port <= 0 {
		port = portFromProviderURL(provider.ProviderURL)
	}
	if port <= 0 {
		port = defaultRadiusPort
	}

	return RadiusProviderConfig{
		Host:                        host,
		Port:                        port,
		SharedSecret:                secret,
		RequireMessageAuthenticator: provider.RequireMessageAuthenticator,
	}, nil
}

func VerifyRadiusCredentials(ctx context.Context, config RadiusProviderConfig, username string, password string) error {
	packet := radius.New(radius.CodeAccessRequest, []byte(config.SharedSecret))
	if err := rfc2865.UserName_SetString(packet, strings.TrimSpace(username)); err != nil {
		return apperrors.NewInternal("set radius username")
	}
	if err := rfc2865.UserPassword_SetString(packet, password); err != nil {
		return apperrors.NewWithMeta(
			apperrors.CodeUnprocessableEntity,
			"radius password must not exceed 128 bytes",
			map[string]any{"field": "passcode", "max": 128},
		)
	}
	if config.RequireMessageAuthenticator {
		if err := radiusauth.Sign(packet); err != nil {
			return apperrors.NewInternal("sign radius request")
		}
	}

	requestCtx, cancel := context.WithTimeout(ctx, radiusRequestTimeout)
	defer cancel()

	response, err := radius.Exchange(requestCtx, packet, net.JoinHostPort(config.Host, strconv.Itoa(config.Port)))
	if err != nil {
		return apperrors.NewInternal("radius authentication failed")
	}
	if config.RequireMessageAuthenticator {
		if err := radiusauth.VerifyResponse(response, packet); err != nil {
			return apperrors.NewUnauthorized("radius response failed Message-Authenticator verification")
		}
	}
	if response.Code != radius.CodeAccessAccept {
		return apperrors.NewUnauthorized("radius authentication rejected")
	}

	return nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func stringConfigValue(config map[string]any, key string) string {
	value, ok := config[key]
	if !ok {
		return ""
	}
	if typed, ok := value.(string); ok {
		return strings.TrimSpace(typed)
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func intConfigValue(config map[string]any, key string) int {
	switch typed := config[key].(type) {
	case int:
		return typed
	case int32:
		return int(typed)
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return 0
		}
		return parsed
	default:
		return 0
	}
}

func hostFromProviderURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if !strings.Contains(trimmed, "://") {
		if host, _, err := net.SplitHostPort(trimmed); err == nil {
			return host
		}
		return trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

func portFromProviderURL(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0
	}
	if !strings.Contains(trimmed, "://") {
		_, port, err := net.SplitHostPort(trimmed)
		if err != nil {
			return 0
		}
		parsed, err := strconv.Atoi(port)
		if err != nil {
			return 0
		}
		return parsed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Port() == "" {
		return 0
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		return 0
	}
	return port
}

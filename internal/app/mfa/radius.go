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
	"github.com/guliangiam/guliangiam/internal/platform/ssrf"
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
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "radius password must not exceed 128 bytes", map[string]any{"field": "password", "max": 128})
	}
	if config.RequireMessageAuthenticator {
		if err := radiusauth.Sign(packet); err != nil {
			return apperrors.NewInternal("sign radius request")
		}
	}

	requestCtx, cancel := context.WithTimeout(ctx, radiusRequestTimeout)
	defer cancel()

	destination := net.JoinHostPort(config.Host, strconv.Itoa(config.Port))
	// 出站 SSRF 收敛（S-03）：RADIUS 基于 UDP 无连接拨号，无法复用
	// SafeDialContext「校验后直拨已固定 numeric IP」的路径，因此在 Exchange 前
	// 做等价的 DNS 解析 + 逐地址预检。默认仅允许公网；环回/RFC1918/链路本地/
	// 云元数据被拒，显式 RUNTIME_ALLOW_PRIVATE_TARGETS=true 才套用注册私网网段
	// （元数据/链路本地在任何情况下仍阻断）。预检拒绝与 Exchange 失败返回完全
	// 相同的通用错误，不回显主机、解析 IP 或底层拨号细节。
	if err := ssrf.CheckDestination(requestCtx, "udp", destination, ssrf.AllowlistRuntimePrivateTargets()); err != nil {
		return apperrors.NewInternal("radius authentication failed")
	}

	response, err := radius.Exchange(requestCtx, packet, destination)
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

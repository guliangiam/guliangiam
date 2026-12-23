package mfa

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"net"
	"strconv"
	"testing"
	"time"

	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/radiusauth"
	"github.com/stretchr/testify/require"
	"layeh.com/radius"
	"layeh.com/radius/rfc2865"
	"layeh.com/radius/rfc2869"
)

type radiusProviderRepository struct {
	providerdomain.Repository
	provider        *providerdomain.Provider
	config          *providerdomain.ProviderConfig
	ids             []string
	organizationIDs []string
}

func (r *radiusProviderRepository) GetByIDForOrganization(_ context.Context, id, organizationID string) (*providerdomain.Provider, error) {
	r.ids = append(r.ids, id)
	r.organizationIDs = append(r.organizationIDs, organizationID)
	return r.provider, nil
}

func (r *radiusProviderRepository) GetConfig(_ context.Context, id string) (*providerdomain.ProviderConfig, error) {
	return r.config, nil
}

func TestResolveRadiusProvider(t *testing.T) {
	tests := []struct {
		name         string
		providerURL  string
		clientSecret string
		config       map[string]any
		want         RadiusProviderConfig
	}{
		{
			name:         "native fields take precedence",
			providerURL:  "radius://url.example:2812",
			clientSecret: " native-secret ",
			config: map[string]any{
				"host":         " config.example ",
				"port":         2813,
				"sharedSecret": "config-secret",
			},
			want: RadiusProviderConfig{
				Host:                        "config.example",
				Port:                        2813,
				SharedSecret:                "native-secret",
				RequireMessageAuthenticator: true,
			},
		},
		{
			name:        "provider URL supplies host and port",
			providerURL: "radius://url.example:2812",
			config:      map[string]any{"sharedSecret": "config-secret"},
			want: RadiusProviderConfig{
				Host:         "url.example",
				Port:         2812,
				SharedSecret: "config-secret",
			},
		},
		{
			name:         "default port and numeric config secret",
			providerURL:  "url.example",
			clientSecret: "secret",
			want: RadiusProviderConfig{
				Host:         "url.example",
				Port:         1812,
				SharedSecret: "secret",
			},
		},
		{
			name:         "string port",
			providerURL:  "url.example:2812",
			clientSecret: "secret",
			config:       map[string]any{"port": "2814"},
			want: RadiusProviderConfig{
				Host:         "url.example",
				Port:         2814,
				SharedSecret: "secret",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.want.RequireMessageAuthenticator = tt.name == "native fields take precedence"
			repository := &radiusProviderRepository{
				provider: &providerdomain.Provider{
					ID:                          "provider-1",
					OrganizationID:              "org-1",
					Category:                    providerdomain.CategoryMFA,
					ProviderType:                "radius",
					Enabled:                     true,
					ProviderURL:                 tt.providerURL,
					ClientSecret:                tt.clientSecret,
					RequireMessageAuthenticator: tt.want.RequireMessageAuthenticator,
				},
				config: &providerdomain.ProviderConfig{
					ProviderID: "provider-1",
					Config:     tt.config,
				},
			}

			got, err := ResolveRadiusProvider(context.Background(), repository, " provider-1 ", "org-1")
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
			require.Equal(t, []string{"provider-1"}, repository.ids)
			require.Equal(t, []string{"org-1"}, repository.organizationIDs)
		})
	}
}

func TestResolveRadiusProviderRejectsIncompleteConfiguration(t *testing.T) {
	tests := []struct {
		name     string
		provider *providerdomain.Provider
		config   *providerdomain.ProviderConfig
	}{
		{
			name:     "missing host",
			provider: &providerdomain.Provider{ID: "provider-1", OrganizationID: "org-1", Category: providerdomain.CategoryMFA, ProviderType: "radius", Enabled: true, ClientSecret: "secret"},
			config:   &providerdomain.ProviderConfig{ProviderID: "provider-1"},
		},
		{
			name:     "missing shared secret",
			provider: &providerdomain.Provider{ID: "provider-1", OrganizationID: "org-1", Category: providerdomain.CategoryMFA, ProviderType: "radius", Enabled: true, ProviderURL: "radius.example"},
			config:   &providerdomain.ProviderConfig{ProviderID: "provider-1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ResolveRadiusProvider(context.Background(), &radiusProviderRepository{
				provider: tt.provider,
				config:   tt.config,
			}, "provider-1", "org-1")
			var appErr *apperrors.Error
			require.ErrorAs(t, err, &appErr)
			require.Equal(t, apperrors.CodeUnauthorized, appErr.Code)
		})
	}

	_, err := ResolveRadiusProvider(context.Background(), nil, "provider-1", "org-1")
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeUnauthorized, appErr.Code)
}

func TestResolveRadiusProviderRejectsUnusableProvider(t *testing.T) {
	tests := []struct {
		name     string
		provider *providerdomain.Provider
		wantCode apperrors.Code
	}{
		{
			name:     "foreign organization",
			provider: &providerdomain.Provider{ID: "provider-1", OrganizationID: "org-2", Category: providerdomain.CategoryMFA, ProviderType: "radius", Enabled: true, ProviderURL: "radius.example", ClientSecret: "secret"},
			wantCode: apperrors.CodeNotFound,
		},
		{
			name:     "disabled provider",
			provider: &providerdomain.Provider{ID: "provider-1", OrganizationID: "org-1", Category: providerdomain.CategoryMFA, ProviderType: "radius", ProviderURL: "radius.example", ClientSecret: "secret"},
			wantCode: apperrors.CodeUnauthorized,
		},
		{
			name:     "non radius provider",
			provider: &providerdomain.Provider{ID: "provider-1", OrganizationID: "org-1", Category: providerdomain.CategoryMFA, ProviderType: "totp", Enabled: true, ProviderURL: "radius.example", ClientSecret: "secret"},
			wantCode: apperrors.CodeUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &radiusProviderRepository{provider: tt.provider}
			_, err := ResolveRadiusProvider(context.Background(), repository, "provider-1", "org-1")
			var appErr *apperrors.Error
			require.ErrorAs(t, err, &appErr)
			require.Equal(t, tt.wantCode, appErr.Code)
			require.Equal(t, []string{"org-1"}, repository.organizationIDs)
		})
	}
}

func TestVerifyRadiusCredentials(t *testing.T) {
	// 环回 RADIUS fixture 属于显式批准的运行时私网目标；默认 SSRF 策略拒绝
	// 环回，因此测试进程内显式打开开关（元数据/链路本地仍被拦截）。
	t.Setenv("RUNTIME_ALLOW_PRIVATE_TARGETS", "true")
	tests := []struct {
		name                  string
		responseCode          radius.Code
		password              string
		requireAuthentication bool
		signResponse          bool
		tamperResponse        bool
		wantCode              apperrors.Code
	}{
		{name: "accept", responseCode: radius.CodeAccessAccept},
		{name: "preserve password whitespace", responseCode: radius.CodeAccessAccept, password: "  radius passcode  "},
		{name: "reject", responseCode: radius.CodeAccessReject, wantCode: apperrors.CodeUnauthorized},
		{name: "message authenticator", responseCode: radius.CodeAccessAccept, requireAuthentication: true, signResponse: true},
		{name: "missing response message authenticator", responseCode: radius.CodeAccessAccept, requireAuthentication: true, wantCode: apperrors.CodeUnauthorized},
		{name: "tampered response message authenticator", responseCode: radius.CodeAccessAccept, requireAuthentication: true, signResponse: true, tamperResponse: true, wantCode: apperrors.CodeUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const (
				username = "radius-user"
				secret   = "synthetic-radius-secret"
			)
			password := tt.password
			if password == "" {
				password = "radius-passcode"
			}
			requests := make(chan *radius.Packet, 1)
			addr, server := startRadiusServer(t, secret, tt.signResponse, tt.tamperResponse, tt.responseCode, requests)
			_, portString, err := net.SplitHostPort(addr)
			require.NoError(t, err)
			port, err := strconv.Atoi(portString)
			require.NoError(t, err)

			err = VerifyRadiusCredentials(context.Background(), RadiusProviderConfig{
				Host:                        "127.0.0.1",
				Port:                        port,
				SharedSecret:                secret,
				RequireMessageAuthenticator: tt.requireAuthentication,
			}, username, password)

			if tt.wantCode == "" {
				require.NoError(t, err)
			} else {
				var appErr *apperrors.Error
				require.ErrorAs(t, err, &appErr)
				require.Equal(t, tt.wantCode, appErr.Code)
			}

			select {
			case request := <-requests:
				require.Equal(t, radius.CodeAccessRequest, request.Code)
				require.Equal(t, username, rfc2865.UserName_GetString(request))
				require.Equal(t, password, rfc2865.UserPassword_GetString(request))
				if tt.requireAuthentication {
					value := rfc2869.MessageAuthenticator_Get(request)
					require.Len(t, value, 16)
					require.NoError(t, rfc2869.MessageAuthenticator_Set(request, make([]byte, md5.Size)))
					wire, marshalErr := request.MarshalBinary()
					require.NoError(t, marshalErr)
					mac := hmac.New(md5.New, []byte(secret))
					_, writeErr := mac.Write(wire)
					require.NoError(t, writeErr)
					require.Equal(t, mac.Sum(nil), value)
				}
			case <-time.After(time.Second):
				t.Fatal("RADIUS server did not receive a request")
			}
			require.NoError(t, server.Shutdown(context.Background()))
		})
	}
}

func TestVerifyRadiusCredentialsRejectsOverlongPassword(t *testing.T) {
	err := VerifyRadiusCredentials(context.Background(), RadiusProviderConfig{
		Host:         "127.0.0.1",
		Port:         1812,
		SharedSecret: "secret",
	}, "radius-user", string(make([]byte, 140)))
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
}

func TestVerifyRadiusCredentialsHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := VerifyRadiusCredentials(ctx, RadiusProviderConfig{
		Host:         "127.0.0.1",
		Port:         1812,
		SharedSecret: "secret",
	}, "radius-user", "passcode")
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeInternal, appErr.Code)
}

// TestVerifyRadiusCredentials_BlocksLoopbackByDefault 验证 S-03 收敛：
// 默认严格策略下 RADIUS UDP 预检拒绝环回，且对外只返回不含主机/IP/底层原因的
// 通用错误，避免把内网拓扑泄漏给认证调用方。
func TestVerifyRadiusCredentials_BlocksLoopbackByDefault(t *testing.T) {
	err := VerifyRadiusCredentials(context.Background(), RadiusProviderConfig{
		Host:         "127.0.0.1",
		Port:         1812,
		SharedSecret: "synthetic-radius-secret",
	}, "radius-user", "passcode")

	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeInternal, appErr.Code)
	require.Equal(t, "radius authentication failed", appErr.Message)
	for _, leaked := range []string{"127.0.0.1", "1812", "ssrf", "blocked", "destination"} {
		require.NotContains(t, err.Error(), leaked)
	}
}

// TestVerifyRadiusCredentials_BlocksPrivateRangesByDefault 验证 RFC1918
// 在默认策略下同样被 UDP 预检拒绝。
func TestVerifyRadiusCredentials_BlocksPrivateRangesByDefault(t *testing.T) {
	for _, host := range []string{"10.0.0.1", "172.16.0.1", "192.168.1.1"} {
		err := VerifyRadiusCredentials(context.Background(), RadiusProviderConfig{
			Host:         host,
			Port:         1812,
			SharedSecret: "synthetic-radius-secret",
		}, "radius-user", "passcode")
		var appErr *apperrors.Error
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, apperrors.CodeInternal, appErr.Code, "host %s must be blocked", host)
		require.NotContains(t, err.Error(), host)
	}
}

// TestVerifyRadiusCredentials_MetadataBlockedEvenWithRuntimeSwitch 验证即使
// 显式打开 RUNTIME_ALLOW_PRIVATE_TARGETS，云元数据/链路本地仍不在注册放行
// 网段内，RADIUS 预检必须拒绝且错误不泄漏元数据地址。
func TestVerifyRadiusCredentials_MetadataBlockedEvenWithRuntimeSwitch(t *testing.T) {
	t.Setenv("RUNTIME_ALLOW_PRIVATE_TARGETS", "true")
	err := VerifyRadiusCredentials(context.Background(), RadiusProviderConfig{
		Host:         "169.254.169.254",
		Port:         1812,
		SharedSecret: "synthetic-radius-secret",
	}, "radius-user", "passcode")

	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeInternal, appErr.Code)
	require.Equal(t, "radius authentication failed", appErr.Message)
	require.NotContains(t, err.Error(), "169.254.169.254")
}

func startRadiusServer(
	t *testing.T,
	secret string,
	signResponse bool,
	tamperResponse bool,
	responseCode radius.Code,
	requests chan<- *radius.Packet,
) (string, *radius.PacketServer) {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &radius.PacketServer{
		SecretSource: radius.StaticSecretSource([]byte(secret)),
		Handler: radius.HandlerFunc(func(w radius.ResponseWriter, r *radius.Request) {
			requests <- r.Packet
			response := r.Response(responseCode)
			if signResponse {
				_ = radiusauth.Sign(response)
				if tamperResponse {
					value := rfc2869.MessageAuthenticator_Get(response)
					value[0] ^= 0xff
					_ = rfc2869.MessageAuthenticator_Set(response, value)
				}
			}
			_ = w.Write(response)
		}),
	}
	go func() {
		_ = server.Serve(conn)
	}()
	t.Cleanup(func() {
		_ = server.Shutdown(context.Background())
	})
	return conn.LocalAddr().String(), server
}

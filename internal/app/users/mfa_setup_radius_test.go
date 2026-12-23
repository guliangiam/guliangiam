package users

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
	"layeh.com/radius"
	"layeh.com/radius/rfc2865"
)

type radiusSetupProviderRepository struct {
	providerdomain.Repository
	provider           *providerdomain.Provider
	config             *providerdomain.ProviderConfig
	requestedIDs       []string
	requestedOrgIDs    []string
	requestedConfigIDs []string
	onGet              func()
	onGetConfig        func()
}

func (r *radiusSetupProviderRepository) GetByIDForOrganization(_ context.Context, id, organizationID string) (*providerdomain.Provider, error) {
	if r.onGet != nil {
		r.onGet()
	}
	r.requestedIDs = append(r.requestedIDs, id)
	r.requestedOrgIDs = append(r.requestedOrgIDs, organizationID)
	return r.provider, nil
}

func (r *radiusSetupProviderRepository) GetConfig(_ context.Context, id string) (*providerdomain.ProviderConfig, error) {
	if r.onGetConfig != nil {
		r.onGetConfig()
	}
	r.requestedConfigIDs = append(r.requestedConfigIDs, id)
	return r.config, nil
}

type radiusSetupTxUnitOfWork struct {
	*svcTestUnitOfWork
	inTransaction bool
	transactions  int
}

func (u *radiusSetupTxUnitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	u.transactions++
	u.inTransaction = true
	defer func() { u.inTransaction = false }()
	return fn(ctx, u.svcTestUnitOfWork)
}

type radiusSetupRequest struct {
	username string
	password string
}

func TestService_InitiateUserMfaSetup_RadiusRequiresProvider(t *testing.T) {
	svc := Service{
		Clock: svcFakeClock{fixedTime: time.Now()},
		UUID:  svcFakeUUID{fixedID: "recovery-code-1"},
		UOW: &svcTestUnitOfWork{
			users: &svcMockUserRepo{
				getByIDFn: func(context.Context, string) (*userdomain.User, error) {
					return &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "alice"}, nil
				},
			},
			organizations: &svcMockOrgRepo{
				getByIDFn: func(context.Context, string) (*orgdomain.Organization, error) {
					return &orgdomain.Organization{ID: "org-1", Slug: "example"}, nil
				},
			},
		},
	}

	_, err := svc.InitiateUserMfaSetup(context.Background(), InitiateUserMfaSetupCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		MfaType:        "radius",
	})
	require.Error(t, err)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
}

func TestService_InitiateUserMfaSetup_Radius(t *testing.T) {
	user := &userdomain.User{
		ID:             "user-1",
		OrganizationID: "org-1",
		Username:       "alice",
	}
	organization := &orgdomain.Organization{ID: "org-1", Slug: "example"}
	svc := Service{
		Clock: svcFakeClock{fixedTime: time.Now()},
		UUID:  svcFakeUUID{fixedID: "recovery-code-1"},
		UOW: &svcTestUnitOfWork{
			users: &svcMockUserRepo{
				getByIDFn: func(context.Context, string) (*userdomain.User, error) {
					return user, nil
				},
			},
			organizations: &svcMockOrgRepo{
				getByIDFn: func(context.Context, string) (*orgdomain.Organization, error) {
					return organization, nil
				},
			},
			providers: &radiusSetupProviderRepository{
				provider: &providerdomain.Provider{
					ID:             "provider-radius-1",
					OrganizationID: "org-1",
					Category:       providerdomain.CategoryMFA,
					ProviderType:   "radius",
					Enabled:        true,
					ProviderURL:    "radius://radius.example",
					ClientSecret:   "synthetic-radius-secret",
				},
				config: &providerdomain.ProviderConfig{ProviderID: "provider-radius-1"},
			},
		},
	}

	result, err := svc.InitiateUserMfaSetup(context.Background(), InitiateUserMfaSetupCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		MfaType:        "radius",
		ProviderID:     "provider-radius-1",
	})
	require.NoError(t, err)
	require.Equal(t, []string{"recovery-code-1"}, result.RecoveryCodes)
	require.Equal(t, "provider-radius-1", result.Secret)
	require.Empty(t, result.URL)
}

func TestService_RadiusSetupUsesProviderConfigurationForVerificationAndEnable(t *testing.T) {
	const (
		providerID   = "provider-radius-1"
		sharedSecret = "synthetic-radius-secret"
		username     = "radius-user"
		passcode     = "   "
	)

	for _, entry := range []string{"verify", "enable"} {
		t.Run(entry, func(t *testing.T) {
			requests := make(chan radiusSetupRequest, 1)
			addr, server := startRadiusSetupServer(t, sharedSecret, requests)
			_, portString, err := net.SplitHostPort(addr)
			require.NoError(t, err)
			port, err := strconv.Atoi(portString)
			require.NoError(t, err)

			providers := &radiusSetupProviderRepository{
				provider: &providerdomain.Provider{
					ID:             providerID,
					OrganizationID: "org-1",
					Category:       providerdomain.CategoryMFA,
					ProviderType:   "radius",
					Enabled:        true,
					ProviderURL:    "radius://127.0.0.1",
					ClientSecret:   sharedSecret,
				},
				config: &providerdomain.ProviderConfig{
					ProviderID: providerID,
					Config:     map[string]any{"port": port},
				},
			}
			user := &userdomain.User{
				ID:             "user-1",
				OrganizationID: "org-1",
				Username:       "alice",
			}
			uow := &radiusSetupTxUnitOfWork{svcTestUnitOfWork: &svcTestUnitOfWork{
				users: &svcMockUserRepo{
					getByIDFn: func(context.Context, string) (*userdomain.User, error) {
						return user, nil
					},
				},
				providers: providers,
			}}
			var resolutionTransactionStates []bool
			providers.onGet = func() {
				resolutionTransactionStates = append(resolutionTransactionStates, uow.inTransaction)
			}
			svc := Service{
				Clock: svcFakeClock{fixedTime: time.Now()},
				UUID:  svcFakeUUID{fixedID: "method-id-1"},
				UOW:   uow,
			}

			if entry == "verify" {
				err = svc.VerifyUserMfaSetup(context.Background(), VerifyUserMfaSetupCommand{
					OrganizationID: "org-1",
					UserID:         "user-1",
					MfaType:        "radius",
					Secret:         providerID,
					Dest:           username,
					Passcode:       passcode,
				})
			} else {
				_, err = svc.EnableUserMfaSetup(context.Background(), EnableUserMfaSetupCommand{
					OrganizationID: "org-1",
					UserID:         "user-1",
					MfaType:        "radius",
					Secret:         providerID,
					Dest:           username,
					Passcode:       passcode,
					RecoveryCodes:  []string{"synthetic-recovery-code"},
				})
			}
			require.NoError(t, err)
			expectedResolves := 1
			if entry == "enable" {
				expectedResolves = 2
			}
			require.Len(t, providers.requestedIDs, expectedResolves)
			require.Len(t, providers.requestedConfigIDs, expectedResolves)
			for _, requestedID := range providers.requestedIDs {
				require.Equal(t, providerID, requestedID)
			}
			for _, requestedID := range providers.requestedConfigIDs {
				require.Equal(t, providerID, requestedID)
			}
			for _, organizationID := range providers.requestedOrgIDs {
				require.Equal(t, "org-1", organizationID)
			}
			if entry == "verify" {
				require.Zero(t, uow.transactions)
				require.Equal(t, []bool{false}, resolutionTransactionStates)
			} else {
				require.Equal(t, 1, uow.transactions)
				require.Equal(t, []bool{false, true}, resolutionTransactionStates)
			}

			select {
			case request := <-requests:
				require.Equal(t, username, request.username)
				require.Equal(t, passcode, request.password)
			case <-time.After(time.Second):
				t.Fatal("RADIUS server did not receive the setup verification request")
			}
			if entry == "enable" {
				require.Equal(t, providerID, user.MfaRadiusProvider)
				require.Equal(t, username, user.MfaRadiusUsername)
				require.Len(t, user.MfaMethods, 1)
				require.True(t, user.MfaMethods[0].Verified)
				require.True(t, user.MfaMethods[0].Enabled)
			}
			require.NoError(t, server.Shutdown(context.Background()))
		})
	}
}

func TestService_EnableUserMfaSetup_RadiusRejectsEmptyPassword(t *testing.T) {
	requests := make(chan radiusSetupRequest, 1)
	addr, server := startRadiusSetupServer(t, "synthetic-radius-secret", requests)
	_, portString, err := net.SplitHostPort(addr)
	require.NoError(t, err)
	port, err := strconv.Atoi(portString)
	require.NoError(t, err)
	providers := &radiusSetupProviderRepository{
		provider: &providerdomain.Provider{
			ID: "provider-radius-1", OrganizationID: "org-1", Category: providerdomain.CategoryMFA,
			ProviderType: "radius", Enabled: true, ProviderURL: "radius://127.0.0.1",
			ClientSecret: "synthetic-radius-secret",
		},
		config: &providerdomain.ProviderConfig{ProviderID: "provider-radius-1", Config: map[string]any{"port": port}},
	}
	user := &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "alice"}
	uow := &radiusSetupTxUnitOfWork{svcTestUnitOfWork: &svcTestUnitOfWork{
		users:     &svcMockUserRepo{getByIDFn: func(context.Context, string) (*userdomain.User, error) { return user, nil }},
		providers: providers,
	}}
	svc := Service{Clock: svcFakeClock{fixedTime: time.Now()}, UUID: svcFakeUUID{fixedID: "method-id-1"}, UOW: uow}

	_, err = svc.EnableUserMfaSetup(context.Background(), EnableUserMfaSetupCommand{
		OrganizationID: "org-1", UserID: "user-1", MfaType: "radius",
		Secret: "provider-radius-1", Dest: "radius-user", Passcode: "",
		RecoveryCodes: []string{"synthetic-recovery-code"},
	})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
	require.Empty(t, providers.requestedIDs)
	require.Empty(t, user.MfaMethods)
	require.Empty(t, user.MfaRadiusProvider)
	require.Empty(t, user.RecoveryCodeHashes)
	select {
	case request := <-requests:
		t.Fatalf("empty password must not be sent to RADIUS: %+v", request)
	default:
	}
	require.NoError(t, server.Shutdown(context.Background()))
}

func TestService_EnableUserMfaSetup_RadiusRejectsWithoutChangingState(t *testing.T) {
	for _, entry := range []struct {
		name         string
		responseCode radius.Code
		drift        bool
	}{
		{name: "access rejected", responseCode: radius.CodeAccessReject},
		{name: "configuration changed after proof", responseCode: radius.CodeAccessAccept, drift: true},
	} {
		t.Run(entry.name, func(t *testing.T) {
			const (
				providerID   = "provider-radius-1"
				sharedSecret = "synthetic-radius-secret"
			)
			requests := make(chan radiusSetupRequest, 1)
			addr, server := startRadiusSetupServerResponse(t, sharedSecret, requests, entry.responseCode)
			_, portString, err := net.SplitHostPort(addr)
			require.NoError(t, err)
			port, err := strconv.Atoi(portString)
			require.NoError(t, err)

			provider := &providerdomain.Provider{
				ID:             providerID,
				OrganizationID: "org-1",
				Category:       providerdomain.CategoryMFA,
				ProviderType:   "radius",
				Enabled:        true,
				ProviderURL:    "radius://127.0.0.1",
				ClientSecret:   sharedSecret,
			}
			providers := &radiusSetupProviderRepository{
				provider: provider,
				config: &providerdomain.ProviderConfig{
					ProviderID: providerID,
					Config:     map[string]any{"port": port},
				},
			}
			resolutions := 0
			providers.onGet = func() {
				resolutions++
				if entry.drift && resolutions == 2 {
					provider.ClientSecret = "changed-synthetic-radius-secret"
				}
			}
			user := &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "alice"}
			uow := &radiusSetupTxUnitOfWork{svcTestUnitOfWork: &svcTestUnitOfWork{
				users: &svcMockUserRepo{
					getByIDFn: func(context.Context, string) (*userdomain.User, error) {
						return user, nil
					},
				},
				providers: providers,
			}}
			svc := Service{
				Clock: svcFakeClock{fixedTime: time.Now()},
				UUID:  svcFakeUUID{fixedID: "method-id-1"},
				UOW:   uow,
			}

			_, err = svc.EnableUserMfaSetup(context.Background(), EnableUserMfaSetupCommand{
				OrganizationID: "org-1",
				UserID:         "user-1",
				MfaType:        "radius",
				Secret:         providerID,
				Dest:           "radius-user",
				Passcode:       "radius-passcode",
				RecoveryCodes:  []string{"synthetic-recovery-code"},
			})
			var appErr *apperrors.Error
			require.ErrorAs(t, err, &appErr)
			require.Equal(t, apperrors.CodeUnauthorized, appErr.Code)
			require.Empty(t, user.MfaMethods)
			require.Empty(t, user.MfaRadiusProvider)
			require.Empty(t, user.MfaRadiusUsername)
			require.Empty(t, user.RecoveryCodeHashes)
			if entry.drift {
				require.Equal(t, 1, uow.transactions)
				require.Equal(t, 2, resolutions)
			} else {
				require.Zero(t, uow.transactions)
				require.Equal(t, 1, resolutions)
			}

			select {
			case request := <-requests:
				require.Equal(t, "radius-user", request.username)
				require.Equal(t, "radius-passcode", request.password)
			case <-time.After(time.Second):
				t.Fatal("RADIUS server did not receive the enable request")
			}
			require.NoError(t, server.Shutdown(context.Background()))
		})
	}
}

func startRadiusSetupServer(t *testing.T, sharedSecret string, requests chan<- radiusSetupRequest) (string, *radius.PacketServer) {
	t.Helper()
	return startRadiusSetupServerResponse(t, sharedSecret, requests, radius.CodeAccessAccept)
}

func startRadiusSetupServerResponse(t *testing.T, sharedSecret string, requests chan<- radiusSetupRequest, responseCode radius.Code) (string, *radius.PacketServer) {
	t.Helper()
	// 环回 RADIUS fixture 显式选择加入运行时私网目标放行；默认 SSRF 策略
	// 拒绝环回，元数据/链路本地在开关打开时仍被阻断。
	t.Setenv("RUNTIME_ALLOW_PRIVATE_TARGETS", "true")
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &radius.PacketServer{
		SecretSource: radius.StaticSecretSource([]byte(sharedSecret)),
		Handler: radius.HandlerFunc(func(w radius.ResponseWriter, r *radius.Request) {
			requests <- radiusSetupRequest{
				username: rfc2865.UserName_GetString(r.Packet),
				password: rfc2865.UserPassword_GetString(r.Packet),
			}
			_ = w.Write(r.Response(responseCode))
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

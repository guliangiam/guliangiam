package syncers

import (
	"context"
	"sync"
	"testing"

	appuowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	domain "github.com/guliangiam/guliangiam/internal/domain/syncers"
	syncersmock "github.com/guliangiam/guliangiam/internal/domain/syncers/mock"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// recordingWeComEngine records whether an engine call happened and with which
// config, so missing-credential tests can prove the engine was never reached.
type recordingWeComEngine struct {
	mu sync.Mutex

	testCalls  int
	userCalls  int
	groupCalls int

	testConfig  *domain.SyncEngineConfig
	userConfig  *domain.SyncEngineConfig
	groupConfig *domain.SyncEngineConfig
}

func (e *recordingWeComEngine) SyncUsers(_ context.Context, config *domain.SyncEngineConfig) (*domain.SyncEngineResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.userCalls++
	e.userConfig = config
	return &domain.SyncEngineResult{}, nil
}

func (e *recordingWeComEngine) SyncGroups(_ context.Context, config *domain.SyncEngineConfig) (*domain.SyncEngineResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.groupCalls++
	e.groupConfig = config
	return &domain.SyncEngineResult{}, nil
}

func (e *recordingWeComEngine) TestConnection(_ context.Context, config *domain.SyncEngineConfig) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.testCalls++
	e.testConfig = config
	return nil
}

func (e *recordingWeComEngine) snapshot() (test, user, group int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.testCalls, e.userCalls, e.groupCalls
}

// The WeCom zero-migration bridge maps the generic username/password columns
// (corpid/corpsecret) onto ClientID/ClientSecret without dropping the source
// fields.
func TestBuildEngineConfig_WeComCredentialBridgeRoundTrip(t *testing.T) {
	syncer := &domain.Syncer{
		Type:     domain.SyncerTypeWeCom,
		Username: "  ww-corp-id  ",
		Password: "  corp-secret-value  ",
	}

	config, err := buildEngineConfig(syncer)
	require.NoError(t, err)
	require.NotNil(t, config)

	assert.Equal(t, "wecom", config.ProviderType)
	assert.Equal(t, "ww-corp-id", config.ClientID)
	assert.Equal(t, "corp-secret-value", config.ClientSecret)
	// The generic columns stay populated for shared engine plumbing.
	assert.Equal(t, "ww-corp-id", config.Username)
	assert.Equal(t, "corp-secret-value", config.Password)
}

// Non-WeCom providers must not get ClientID/ClientSecret synthesized from the
// LDAP-style bind columns.
func TestBuildEngineConfig_NonWeComHasNoCredentialBridge(t *testing.T) {
	syncer := &domain.Syncer{
		Type:     domain.SyncerTypeOkta,
		Username: "bind-user",
		Password: "bind-pass",
	}

	config, err := buildEngineConfig(syncer)
	require.NoError(t, err)
	assert.Empty(t, config.ClientID)
	assert.Empty(t, config.ClientSecret)
	assert.Equal(t, "bind-user", config.Username)
	assert.Equal(t, "bind-pass", config.Password)
}

// Missing bridge fields are a 400 missing-input failure with a static message
// (no stored value is echoed), for both the pure builder and the service path.
func TestBuildEngineConfig_WeComMissingCredentialsAnswer400(t *testing.T) {
	cases := []struct {
		name     string
		username string
		password string
	}{
		{name: "missing username", username: "", password: "corp-secret-value"},
		{name: "missing password", username: "ww-corp-id", password: ""},
		{name: "both missing", username: "   ", password: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config, err := buildEngineConfig(&domain.Syncer{
				Type:     domain.SyncerTypeWeCom,
				Username: tc.username,
				Password: tc.password,
			})
			require.Error(t, err)
			assert.Nil(t, config)

			appErr := apperrors.FromError(err)
			require.NotNil(t, appErr)
			assert.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
			assert.Equal(t, 400, appErr.HTTPStatus())
			assert.Equal(t, weComMissingCredentialsMessage, appErr.Message)
		})
	}
}

func TestService_TestConnection_WeComMissingCredentialsDoNotCallEngine(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUOW := appuowmock.NewAuditUnitOfWork(ctrl)
	syncerRepo := syncersmock.NewMockRepository(ctrl)
	engine := &recordingWeComEngine{}

	svc := Service{
		Clock:   clock.SystemClock{},
		UOW:     mockUOW,
		Factory: &mockSyncEngineFactoryUOW{engine: engine},
		mu:      &sync.Mutex{},
		running: make(map[string]struct{}),
	}

	syncer := &domain.Syncer{
		ID:             "sync-wecom-1",
		OrganizationID: "org1",
		Type:           domain.SyncerTypeWeCom,
		Username:       "ww-corp-id",
		Password:       "", // missing corpsecret
	}
	mockUOW.EXPECT().Syncers().Return(syncerRepo)
	syncerRepo.EXPECT().GetByIDForOrganization(gomock.Any(), "sync-wecom-1", "org1").Return(syncer, nil)

	err := svc.TestConnectionForOrganization(context.Background(), "org1", "sync-wecom-1")
	require.Error(t, err)
	appErr := apperrors.FromError(err)
	require.NotNil(t, appErr)
	assert.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
	assert.Equal(t, weComMissingCredentialsMessage, appErr.Message)

	testCalls, userCalls, groupCalls := engine.snapshot()
	assert.Zero(t, testCalls, "engine TestConnection must not be called")
	assert.Zero(t, userCalls)
	assert.Zero(t, groupCalls)
}

func TestService_RunSyncer_WeComMissingCredentialsDoNotCallEngine(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUOW := appuowmock.NewAuditUnitOfWork(ctrl)
	syncerRepo := syncersmock.NewMockRepository(ctrl)
	engine := &recordingWeComEngine{}

	svc := Service{
		Clock:   clock.SystemClock{},
		UOW:     mockUOW,
		Factory: &mockSyncEngineFactoryUOW{engine: engine},
		mu:      &sync.Mutex{},
		running: make(map[string]struct{}),
	}

	syncer := &domain.Syncer{
		ID:             "sync-wecom-2",
		OrganizationID: "org1",
		Type:           domain.SyncerTypeWeCom,
		IsEnabled:      true,
		Username:       "", // missing corpid
		Password:       "corp-secret-value",
	}
	mockUOW.EXPECT().Syncers().Return(syncerRepo)
	syncerRepo.EXPECT().GetByIDForOrganization(gomock.Any(), "sync-wecom-2", "org1").Return(syncer, nil)

	result, err := svc.RunSyncerForOrganization(context.Background(), "org1", "sync-wecom-2")
	require.Error(t, err)
	assert.Nil(t, result)
	appErr := apperrors.FromError(err)
	require.NotNil(t, appErr)
	assert.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
	assert.Equal(t, weComMissingCredentialsMessage, appErr.Message)

	testCalls, userCalls, groupCalls := engine.snapshot()
	assert.Zero(t, testCalls)
	assert.Zero(t, userCalls, "engine SyncUsers must not be called")
	assert.Zero(t, groupCalls, "engine SyncGroups must not be called")

	// The running guard must be released even on the fail-fast path.
	assert.False(t, svc.isSyncerRunning("sync-wecom-2"))
}

// When both bridge fields exist the engine receives ClientID/ClientSecret.
func TestService_TestConnection_WeComBridgeReachesEngine(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUOW := appuowmock.NewAuditUnitOfWork(ctrl)
	syncerRepo := syncersmock.NewMockRepository(ctrl)
	engine := &recordingWeComEngine{}

	svc := Service{
		Clock:   clock.SystemClock{},
		UOW:     mockUOW,
		Factory: &mockSyncEngineFactoryUOW{engine: engine},
		mu:      &sync.Mutex{},
		running: make(map[string]struct{}),
	}

	syncer := &domain.Syncer{
		ID:             "sync-wecom-3",
		OrganizationID: "org1",
		Type:           domain.SyncerTypeWeCom,
		Username:       "ww-corp-id",
		Password:       "corp-secret-value",
	}
	mockUOW.EXPECT().Syncers().Return(syncerRepo)
	syncerRepo.EXPECT().GetByIDForOrganization(gomock.Any(), "sync-wecom-3", "org1").Return(syncer, nil)

	require.NoError(t, svc.TestConnectionForOrganization(context.Background(), "org1", "sync-wecom-3"))

	testCalls, _, _ := engine.snapshot()
	assert.Equal(t, 1, testCalls)
	require.NotNil(t, engine.testConfig)
	assert.Equal(t, "ww-corp-id", engine.testConfig.ClientID)
	assert.Equal(t, "corp-secret-value", engine.testConfig.ClientSecret)
}

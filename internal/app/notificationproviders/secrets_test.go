package notificationproviders

import (
	"context"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appuowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	domain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	notificationprovidersmock "github.com/guliangiam/guliangiam/internal/domain/notificationproviders/mock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// 创建：config 在应用层分区——参数留在 Config，凭据进 Secrets，
// 落库的 config 不再含敏感键。
func TestCreateNotificationProvider_PartitionsConfigSecrets(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := appuowmock.NewAuditUnitOfWork(ctrl)
	repo := notificationprovidersmock.NewMockRepository(ctrl)
	svc := Service{Clock: fakeClock{fixedTime: time.Now()}, UUID: fakeUUIDGenerator{fixedID: "np-1"}, UOW: uow}

	uow.EXPECT().NotificationProviders().Return(repo).AnyTimes()
	uow.EXPECT().WithinTransaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
			return fn(ctx, uow)
		},
	)

	var created *domain.NotificationProvider
	repo.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, provider *domain.NotificationProvider) error {
			created = provider
			return nil
		},
	)

	nested := map[string]any{"apiKey": "nested-secret", "region": "cn"}
	err := svc.CreateNotificationProvider(context.Background(), CreateNotificationProviderCommand{
		OrganizationID: "org-1", Name: "smtp", ProviderType: "email",
		Config: map[string]any{
			"host":       "smtp.example.com",
			"port":       587,
			"password":   "smtp-secret",
			"app_secret": "wechat-secret",
			"nested":     nested,
		},
	})
	require.NoError(t, err)
	require.NotNil(t, created)

	assert.Equal(t, map[string]any{
		"host":   "smtp.example.com",
		"port":   587,
		"nested": nested,
	}, created.Config, "敏感键不得进入落库 config")
	assert.Equal(t, map[string]string{
		"password":   "smtp-secret",
		"app_secret": "wechat-secret",
	}, created.Secrets)
}

// 创建：无凭据时 Secrets 为 nil（写路径不动子表）。
func TestCreateNotificationProvider_NoSecrets(t *testing.T) {
	svc := Service{Clock: fakeClock{fixedTime: time.Now()}, UUID: fakeUUIDGenerator{fixedID: "np-1"}}
	provider, err := svc.NewNotificationProvider(CreateNotificationProviderCommand{
		OrganizationID: "org-1", Name: "smtp", ProviderType: "email",
		Config: map[string]any{"host": "smtp.example.com"},
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"host": "smtp.example.com"}, provider.Config)
	assert.Nil(t, provider.Secrets)
}

// 更新：patch 只合并本次提交的键；显式空串删除密钥；掩码回显保留原值；
// 落库 config 不含敏感键。
func TestPatchNotificationProvider_AppliesSecretPatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := appuowmock.NewAuditUnitOfWork(ctrl)
	repo := notificationprovidersmock.NewMockRepository(ctrl)
	svc := Service{Clock: fakeClock{fixedTime: time.Now()}, UOW: uow}

	stored := &domain.NotificationProvider{
		ID: "np-1", OrganizationID: "org-1", Revision: 1,
		Config: map[string]any{
			"host":         "smtp.example.com",
			"password":     "stored-password",
			"clientSecret": "client-secret-value",
			"apiKey":       "stored-api-key",
		},
		Secrets: map[string]string{
			"password":     "stored-password",
			"clientSecret": "client-secret-value",
			"apiKey":       "stored-api-key",
		},
	}

	uow.EXPECT().NotificationProviders().Return(repo).AnyTimes()
	uow.EXPECT().WithinTransaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
			return fn(ctx, uow)
		},
	)
	repo.EXPECT().GetByIDForOrganization(gomock.Any(), "np-1", "org-1").Return(stored, nil)

	var updated *domain.NotificationProvider
	repo.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, provider *domain.NotificationProvider) error {
			updated = provider
			return nil
		},
	)

	err := svc.PatchNotificationProvider(context.Background(), PatchNotificationProviderCommand{
		ID: "np-1", OrganizationID: "org-1",
		Config: map[string]any{
			"host":         "smtp2.example.com",
			"password":     "",                                // 显式清空 = 删除
			"clientSecret": maskSecret("client-secret-value"), // 掩码回显 = 保留
			"apiKey":       "rotated-api-key",                 // 轮换
		},
	})
	require.NoError(t, err)
	require.NotNil(t, updated)

	assert.Equal(t, map[string]any{"host": "smtp2.example.com"}, updated.Config,
		"落库 config 只保留非敏感参数")
	assert.Equal(t, map[string]string{
		"clientSecret": "client-secret-value",
		"apiKey":       "rotated-api-key",
	}, updated.Secrets)
}

// 更新：未提交 config 时仍要保证 config 不把既有明文密钥写回库，
// 同时不丢失凭据（折算进 Secrets）。
func TestPatchNotificationProvider_SettlesLegacyPlaintextSecrets(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := appuowmock.NewAuditUnitOfWork(ctrl)
	repo := notificationprovidersmock.NewMockRepository(ctrl)
	svc := Service{Clock: fakeClock{fixedTime: time.Now()}, UOW: uow}

	stored := &domain.NotificationProvider{
		ID: "np-1", OrganizationID: "org-1", Revision: 1,
		// S1 回填前的形态：config 里仍有明文密钥，子表还没有行。
		Config: map[string]any{"host": "smtp.example.com", "password": "legacy-plaintext"},
	}
	uow.EXPECT().NotificationProviders().Return(repo).AnyTimes()
	uow.EXPECT().WithinTransaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
			return fn(ctx, uow)
		},
	)
	repo.EXPECT().GetByIDForOrganization(gomock.Any(), "np-1", "org-1").Return(stored, nil)

	var updated *domain.NotificationProvider
	repo.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, provider *domain.NotificationProvider) error {
			updated = provider
			return nil
		},
	)

	name := "renamed"
	err := svc.PatchNotificationProvider(context.Background(), PatchNotificationProviderCommand{
		ID: "np-1", OrganizationID: "org-1", Name: &name,
	})
	require.NoError(t, err)
	assert.Equal(t, "renamed", updated.Name)
	assert.Equal(t, map[string]any{"host": "smtp.example.com"}, updated.Config)
	assert.Equal(t, map[string]string{"password": "legacy-plaintext"}, updated.Secrets)
}

func TestPatchProviderSecrets(t *testing.T) {
	t.Run("masked echo keeps stored value", func(t *testing.T) {
		current := map[string]string{"password": "stored-password"}
		got := patchProviderSecrets(current, map[string]string{"password": maskSecret("stored-password")})
		assert.Equal(t, current, got)
	})

	t.Run("explicit empty removes", func(t *testing.T) {
		got := patchProviderSecrets(map[string]string{"password": "p"}, map[string]string{"password": ""})
		assert.Empty(t, got)
	})

	t.Run("no patch keeps stored set", func(t *testing.T) {
		current := map[string]string{"password": "p"}
		assert.Equal(t, current, patchProviderSecrets(current, nil))
	})
}

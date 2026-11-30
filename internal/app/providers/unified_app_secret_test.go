package providers

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	domainpayment "github.com/guliangiam/guliangiam/internal/domain/payments"
	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnifiedCreateRejectsMultipleTrackedSecrets(t *testing.T) {
	svc, repo, _, _ := newUnifiedTestService(time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC))
	command := createIdentityCommand("client-secret")
	command.AppSecret = "app-secret"
	_, err := svc.CreateProvider(context.Background(), command)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
	assert.Equal(t, "clientSecret", appErr.Meta["field"])
	assert.Equal(t, []string{"appSecret"}, appErr.Meta["conflictsWith"])
	assert.Empty(t, repo.providers)
}

func TestUnifiedCreateAppSecretPersistsMaskedProjectionAndVersion(t *testing.T) {
	now := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	svc, repo, records, outbox := newUnifiedTestService(now)
	command := createIdentityCommand("")
	command.Category = "Notification"
	command.ProviderType = "WeChatOfficial"
	command.AppId = "wx-app"
	command.AppSecret = "initial-app-secret"

	_, err := svc.CreateProvider(context.Background(), command)
	require.NoError(t, err)
	require.Len(t, repo.providers, 1)
	assert.Equal(t, "initial-app-secret", repo.providers[0].AppSecret)
	require.Len(t, repo.secretStatus, 1)
	assert.Equal(t, secretTypeAppSecret, repo.secretStatus[0].SecretType)
	assert.Equal(t, int64(1), repo.secretStatus[0].Version)

	detail, err := svc.GetProvider(context.Background(), "provider-1", "org-1")
	require.NoError(t, err)
	assert.True(t, detail.AppSecretSet)
	assert.NotContains(t, detail.AppSecretMasked, "initial-app-secret")

	auditJSON, err := json.Marshal(records.items[0].Metadata)
	require.NoError(t, err)
	assert.NotContains(t, string(auditJSON), "initial-app-secret")
	assert.NotContains(t, string(outbox.items[0].Payload), "initial-app-secret")
	metadataJSON, err := json.Marshal(repo.configs[0].Config)
	require.NoError(t, err)
	assert.NotContains(t, string(metadataJSON), "initial-app-secret")
}

func TestUnifiedPatchAppSecretRotatesWithoutPlaintextProjection(t *testing.T) {
	now := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	svc, repo, records, outbox := newUnifiedTestService(now)
	command := createIdentityCommand("")
	command.Category = "Notification"
	command.ProviderType = "WeChatOfficial"
	command.AppSecret = "initial-app-secret"
	_, err := svc.CreateProvider(context.Background(), command)
	require.NoError(t, err)

	rotated := "rotated-app-secret"
	require.NoError(t, svc.PatchProvider(context.Background(), PatchProviderCommand{
		ID: "provider-1", OrganizationID: "org-1", AppSecret: &rotated, Revision: 1,
	}))
	assert.Equal(t, rotated, repo.providers[0].AppSecret)
	require.Len(t, repo.secretStatus, 2)
	assert.Equal(t, secretTypeAppSecret, repo.secretStatus[1].SecretType)
	assert.Equal(t, int64(2), repo.secretStatus[1].Version)
	require.Len(t, records.items, 3)
	require.Len(t, outbox.items, 3)
	assert.Equal(t, "provider.identity.secret.rotated", records.items[2].Action)
	assert.Equal(t, "provider.identity.secret.rotated", outbox.items[2].EventType)
	assert.NotContains(t, string(outbox.items[2].Payload), rotated)

	detail, err := svc.GetProvider(context.Background(), "provider-1", "org-1")
	require.NoError(t, err)
	assert.True(t, detail.AppSecretSet)
	assert.NotContains(t, detail.AppSecretMasked, rotated)
}

func TestUnifiedPatchAppSecretRejectsExplicitEmptyValue(t *testing.T) {
	now := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	svc, repo, records, outbox := newUnifiedTestService(now)
	command := createIdentityCommand("")
	command.Category = "Notification"
	command.ProviderType = "WeChatOfficial"
	command.AppSecret = "initial-app-secret"
	_, err := svc.CreateProvider(context.Background(), command)
	require.NoError(t, err)

	empty := "  "
	err = svc.PatchProvider(context.Background(), PatchProviderCommand{
		ID: "provider-1", OrganizationID: "org-1", AppSecret: &empty, Revision: 1,
	})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
	assert.Equal(t, "initial-app-secret", repo.providers[0].AppSecret)
	assert.Len(t, repo.secretStatus, 1)
	assert.Len(t, records.items, 1)
	assert.Len(t, outbox.items, 1)
}

func TestUnifiedPatchAppSecretRejectsNonIdentityProvider(t *testing.T) {
	now := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	svc, repo, records, outbox := newUnifiedTestService(now)
	repo.providers = []*domain.Provider{{
		ID: "payment-1", OrganizationID: "org-1", Name: "alipay", DisplayName: "Alipay",
		Revision: 1,
	}}
	repo.configs = []*domain.ProviderConfig{{
		ProviderID: "payment-1", ConfigType: registryConfigType,
		Config: map[string]any{"family": "payment", "kind": "alipay", "status": "draft", "detailId": "payment-1"},
	}}
	channel := &domainpayment.PayChannelConfig{ID: "payment-1", OrganizationID: "org-1"}
	channelRepo := &mockPaymentChannelConfigRepo{}
	uow := &paymentRotationUnitOfWork{testUnitOfWork: svc.UOW.(*testUnitOfWork), channelConfigs: channelRepo}
	channelRepo.created = []*domainpayment.PayChannelConfig{channel}
	svc.UOW = uow

	secret := "replacement-secret"
	err := svc.PatchProvider(context.Background(), PatchProviderCommand{
		ID: "payment-1", Family: "payment", OrganizationID: "org-1", AppSecret: &secret, Revision: 1,
	})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
	assert.Empty(t, channelRepo.updated)
	assert.Len(t, records.items, 0)
	assert.Len(t, outbox.items, 0)
}

func TestUnifiedPatchExplicitSecretTakesPrecedenceOverAppSecret(t *testing.T) {
	now := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	svc, repo, _, _ := newUnifiedTestService(now)
	command := createIdentityCommand("initial-client-secret")
	_, err := svc.CreateProvider(context.Background(), command)
	require.NoError(t, err)

	explicit := "explicit-client-secret"
	compatibility := "ignored-app-secret"
	require.NoError(t, svc.PatchProvider(context.Background(), PatchProviderCommand{
		ID: "provider-1", OrganizationID: "org-1", Revision: 1,
		Secret:    &RotateProviderSecretCommand{SecretType: secretTypeClientSecret, Plaintext: explicit},
		AppSecret: &compatibility,
	}))
	assert.Equal(t, explicit, repo.providers[0].ClientSecret)
	assert.Empty(t, repo.providers[0].AppSecret)
	assert.Equal(t, secretTypeClientSecret, repo.secretStatus[1].SecretType)
}

func TestUnifiedPatchAppSecretRevisionConflictDoesNotWrite(t *testing.T) {
	now := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	svc, repo, records, outbox := newUnifiedTestService(now)
	command := createIdentityCommand("")
	command.AppSecret = "initial-app-secret"
	_, err := svc.CreateProvider(context.Background(), command)
	require.NoError(t, err)

	secret := "rotated-app-secret"
	err = svc.PatchProvider(context.Background(), PatchProviderCommand{
		ID: "provider-1", OrganizationID: "org-1", AppSecret: &secret, Revision: 99,
	})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeConflict, appErr.Code)
	assert.Equal(t, "initial-app-secret", repo.providers[0].AppSecret)
	assert.Len(t, repo.secretStatus, 1)
	assert.Len(t, records.items, 1)
	assert.Len(t, outbox.items, 1)
}

func TestUnifiedPatchOmittedAppSecretKeepsStoredValue(t *testing.T) {
	now := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	svc, repo, _, _ := newUnifiedTestService(now)
	command := createIdentityCommand("")
	command.AppSecret = "initial-app-secret"
	_, err := svc.CreateProvider(context.Background(), command)
	require.NoError(t, err)

	displayName := "Renamed"
	err = svc.PatchProvider(context.Background(), PatchProviderCommand{
		ID: "provider-1", OrganizationID: "org-1", DisplayName: &displayName, Revision: 1,
	})
	require.NoError(t, err)
	assert.Equal(t, "initial-app-secret", repo.providers[0].AppSecret)
	assert.Len(t, repo.secretStatus, 1)
}

func TestUnifiedPatchAppSecretRejectsDelegatedProvider(t *testing.T) {
	now := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	svc, repo, _, _ := newUnifiedTestService(now)
	repo.providers = []*domain.Provider{{
		ID: "captcha-1", OrganizationID: "org-1", Name: "recaptcha", DisplayName: "reCAPTCHA",
		Family: domain.FamilyIdentity, Kind: domain.Kind("recaptcha"), Category: domain.CategoryCaptcha,
		ProviderType: domain.ProviderType("reCAPTCHA"), AppSecret: "stored-secret", Revision: 1,
	}}
	repo.configs = []*domain.ProviderConfig{{
		ProviderID: "captcha-1", ConfigType: registryConfigType,
		Config: map[string]any{"family": "identity", "kind": "recaptcha", "status": "draft", "detailId": "captcha-1"},
	}}
	secret := "replacement-secret"
	err := svc.PatchProvider(context.Background(), PatchProviderCommand{
		ID: "captcha-1", OrganizationID: "org-1", AppSecret: &secret, Revision: 1,
	})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
	assert.Equal(t, "stored-secret", repo.providers[0].AppSecret)
}

package aigateway

import (
	"context"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainai "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	domainproviders "github.com/guliangiam/guliangiam/internal/domain/providers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type portFakeProvidersRepo struct {
	byID    *domainai.LlmProvider
	created *domainai.LlmProvider
	updated *domainai.LlmProvider
}

func (r *portFakeProvidersRepo) GetByID(context.Context, string) (*domainai.LlmProvider, error) {
	return r.byID, nil
}
func (r *portFakeProvidersRepo) List(context.Context, string) ([]*domainai.LlmProvider, error) {
	return nil, nil
}
func (r *portFakeProvidersRepo) Create(_ context.Context, p *domainai.LlmProvider) error {
	r.created = p
	return nil
}
func (r *portFakeProvidersRepo) Update(_ context.Context, p *domainai.LlmProvider) error {
	r.updated = p
	return nil
}
func (r *portFakeProvidersRepo) Delete(context.Context, string) error { return nil }
func (r *portFakeProvidersRepo) GetByName(context.Context, string, string) (*domainai.LlmProvider, error) {
	return nil, nil
}

type portTestSource struct {
	appuow.UnitOfWork
	repo domainai.ProvidersRepo
}

func (s portTestSource) AIProviders() domainai.ProvidersRepo { return s.repo }

func validPortDetail(t *testing.T) *domainai.LlmProvider {
	t.Helper()
	now := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	detail, err := ProviderPort{}.BuildDetail(domainproviders.AIProviderDetailInput{
		ID: "provider-1", OrganizationID: "org-1", Name: "openai", DisplayName: "OpenAI",
		ProviderType: "openai", BaseURL: "https://api.openai.com/v1",
		APIKeySealed: "sealed-key", APIKeyFingerprint: "fingerprint",
		SupportedProtocols: []string{"openai"}, PreferredProtocol: "openai",
		RequestTimeoutMs: 9000, Now: now,
	})
	require.NoError(t, err)
	return detail.(*domainai.LlmProvider)
}

func TestProviderPortBuildDetailAnchorsRegistration(t *testing.T) {
	detail := validPortDetail(t)
	assert.Equal(t, "provider-1", detail.ID)
	assert.Equal(t, "provider-1", detail.ProviderID)
	assert.Equal(t, domainai.ProviderStatusTesting, detail.Status)
	assert.Equal(t, int64(1), detail.Revision)
	assert.Equal(t, "sealed-key", detail.APIKeySealed)
	assert.Equal(t, []string{"openai"}, detail.SupportedProtocols)
}

func TestProviderPortValidateDetail(t *testing.T) {
	port := ProviderPort{}
	detail := validPortDetail(t)
	require.NoError(t, port.ValidateDetail(detail))

	detail.APIKeySealed = ""
	err := port.ValidateDetail(detail)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "apiKey is required")
}

func TestProviderPortPatchDetail(t *testing.T) {
	port := ProviderPort{}
	detail := validPortDetail(t)
	registration := &domainproviders.Registration{Name: "renamed", DisplayName: "Renamed", Kind: "openai"}
	timeout := 12000
	baseURL := "https://example.com/v1"
	err := port.PatchDetail(detail, &domainproviders.AIProviderPatch{
		ProviderType:     strPtr("anthropic"),
		BaseURL:          &baseURL,
		RequestTimeoutMs: &timeout,
	}, registration)
	require.NoError(t, err)
	assert.Equal(t, "anthropic", detail.ProviderType)
	assert.Equal(t, baseURL, detail.BaseURL)
	assert.Equal(t, timeout, detail.RequestTimeoutMs)
	assert.Equal(t, "renamed", detail.Name)
	assert.Equal(t, domainproviders.Kind("anthropic"), registration.Kind)
	assert.Equal(t, "anthropic", detail.ProviderType)
}

func TestProviderPortSyncStatusAndSecret(t *testing.T) {
	port := ProviderPort{}
	detail := validPortDetail(t)

	require.NoError(t, port.SyncStatus(detail, domainproviders.StatusDraft))
	assert.Equal(t, domainai.ProviderStatusTesting, detail.Status)
	require.NoError(t, port.SyncStatus(detail, domainproviders.StatusActive))
	assert.Equal(t, string(domainproviders.StatusActive), detail.Status)

	require.NoError(t, port.SetSecret(detail, "new-sealed", "new-fingerprint"))
	assert.Equal(t, "new-sealed", detail.APIKeySealed)
	assert.Equal(t, "new-fingerprint", detail.APIKeyFingerprint)
}

func TestProviderPortProbeTargetAndView(t *testing.T) {
	port := ProviderPort{}
	detail := validPortDetail(t)
	url, timeout, err := port.ProbeTarget(detail)
	require.NoError(t, err)
	assert.Equal(t, "https://api.openai.com/v1", url)
	assert.Equal(t, 9000*time.Millisecond, timeout)

	detail.RequestTimeoutMs = 0
	_, timeout, err = port.ProbeTarget(detail)
	require.NoError(t, err)
	assert.Equal(t, 3*time.Second, timeout)

	view, err := port.View(detail)
	require.NoError(t, err)
	assert.Equal(t, "openai", view.ProviderType)
	assert.True(t, view.APIKeySealed != "")
	assert.Equal(t, "fingerprint", view.APIKeyFingerprint)
}

func TestProviderPortDetailLifecycle(t *testing.T) {
	port := ProviderPort{}
	repo := &portFakeProvidersRepo{byID: validPortDetail(t)}
	source := portTestSource{repo: repo}
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)

	loaded, err := port.LoadDetail(context.Background(), source, "provider-1")
	require.NoError(t, err)
	assert.Equal(t, repo.byID, loaded)

	detail := validPortDetail(t)
	require.NoError(t, port.CreateDetail(context.Background(), source, detail))
	assert.Equal(t, detail, repo.created)

	detail.Revision = 1
	require.NoError(t, port.UpdateDetail(context.Background(), source, detail, now))
	assert.Equal(t, detail, repo.updated)
	assert.Equal(t, now, detail.UpdatedAt)
	assert.Equal(t, int64(2), detail.Revision)

	repo.updated = nil
	require.NoError(t, port.DeleteDetail(context.Background(), source, detail, now))
	require.NotNil(t, repo.updated)
	assert.Equal(t, domainai.ProviderStatusDisabled, detail.Status)
	require.NotNil(t, detail.DeletedAt)
	assert.Equal(t, now, *detail.DeletedAt)
}

func TestProviderPortRejectsForeignDetail(t *testing.T) {
	err := ProviderPort{}.ValidateDetail(&struct{}{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "detail type mismatch")
}

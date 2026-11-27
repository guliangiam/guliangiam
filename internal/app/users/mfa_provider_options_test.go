package users

import (
	"context"
	"testing"

	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/stretchr/testify/require"
)

type radiusProviderListRepository struct {
	providerdomain.Repository
	query providerdomain.ListQuery
	items []*providerdomain.Provider
}

func (r *radiusProviderListRepository) List(_ context.Context, query providerdomain.ListQuery) ([]*providerdomain.Provider, int64, error) {
	r.query = query
	return r.items, int64(len(r.items)), nil
}

func TestService_ListSelfRadiusProviders_ReturnsSafeEnabledOptions(t *testing.T) {
	repository := &radiusProviderListRepository{items: []*providerdomain.Provider{
		{ID: "radius-1", OrganizationID: "org-1", Name: "primary", DisplayName: "Primary RADIUS", Category: providerdomain.CategoryMFA, ProviderType: "radius", Enabled: true, ClientSecret: "must-not-leak"},
		{ID: "radius-2", OrganizationID: "org-1", Name: "disabled", Category: providerdomain.CategoryMFA, ProviderType: "radius", Enabled: false},
		{ID: "radius-3", OrganizationID: "org-foreign", Name: "foreign", Category: providerdomain.CategoryMFA, ProviderType: "radius", Enabled: true},
		{ID: "radius-4", OrganizationID: "org-1", Name: "oauth", Category: providerdomain.CategoryOAuth, ProviderType: "radius", Enabled: true},
	}}
	service := Service{UOW: &svcTestUnitOfWork{
		users: &svcMockUserRepo{getByIDForOrganizationFn: func(_ context.Context, id, organizationID string) (*userdomain.User, error) {
			require.Equal(t, "user-1", id)
			require.Equal(t, "org-1", organizationID)
			return &userdomain.User{ID: id, OrganizationID: organizationID}, nil
		}},
		providers: repository,
	}}

	options, err := service.ListSelfRadiusProviders(context.Background(), "org-1", "user-1")
	require.NoError(t, err)
	require.Equal(t, []RadiusProviderOption{{ID: "radius-1", DisplayName: "Primary RADIUS"}}, options)
	require.Equal(t, providerdomain.ListQuery{
		Page: 1, PageSize: 100, OrganizationID: "org-1", Category: string(providerdomain.CategoryMFA), ProviderType: "radius",
	}, repository.query)
}

func TestService_ListSelfRadiusProviders_RejectsForeignUser(t *testing.T) {
	service := Service{UOW: &svcTestUnitOfWork{
		users: &svcMockUserRepo{getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			return nil, nil
		}},
	}}
	_, err := service.ListSelfRadiusProviders(context.Background(), "org-1", "user-1")
	require.Error(t, err)
}

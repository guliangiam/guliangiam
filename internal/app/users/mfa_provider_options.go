package users

import (
	"context"
	"strings"

	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/pagination"
)

type RadiusProviderOption struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

func (s *Service) ListSelfRadiusProviders(ctx context.Context, organizationID, userID string) ([]RadiusProviderOption, error) {
	if err := requireOrganizationID(organizationID); err != nil {
		return nil, err
	}
	user, err := s.UOW.Users().GetByIDForOrganization(ctx, userID, organizationID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, apperrors.NewNotFound("user not found")
	}
	repository, err := s.providerRepository()
	if err != nil {
		return nil, err
	}
	providers, err := pagination.CollectAll(func(page, pageSize int) ([]*providerdomain.Provider, int64, error) {
		return repository.List(ctx, providerdomain.ListQuery{
			Page:           page,
			PageSize:       pageSize,
			OrganizationID: organizationID,
			Category:       string(providerdomain.CategoryMFA),
			ProviderType:   "radius",
		})
	})
	if err != nil {
		return nil, err
	}
	options := make([]RadiusProviderOption, 0, len(providers))
	for _, provider := range providers {
		if provider == nil || !provider.Enabled || provider.OrganizationID != organizationID ||
			provider.Category != providerdomain.CategoryMFA || !strings.EqualFold(string(provider.ProviderType), "radius") {
			continue
		}
		displayName := strings.TrimSpace(provider.DisplayName)
		if displayName == "" {
			displayName = strings.TrimSpace(provider.Name)
		}
		if displayName == "" {
			displayName = provider.ID
		}
		options = append(options, RadiusProviderOption{ID: provider.ID, DisplayName: displayName})
	}
	return options, nil
}

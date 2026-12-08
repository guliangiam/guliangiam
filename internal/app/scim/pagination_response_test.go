package scim

import (
	"context"
	"testing"

	domaingroups "github.com/guliangiam/guliangiam/internal/domain/groups"
	groupmock "github.com/guliangiam/guliangiam/internal/domain/groups/mock"
	domainusers "github.com/guliangiam/guliangiam/internal/domain/users"
	usermock "github.com/guliangiam/guliangiam/internal/domain/users/mock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_ListUsers_ItemsPerPageMatchesReturnedResources(t *testing.T) {
	ctrl, uowMock, svc := setupScimServiceTest(t)
	defer ctrl.Finish()

	userRepo := usermock.NewMockRepository(ctrl)
	uowMock.EXPECT().Users().Return(userRepo)
	userRepo.EXPECT().List(gomock.Any(), gomock.Any()).Return(
		[]*domainusers.User{{ID: scimTestUserID, OrganizationID: "org-1"}}, int64(12), nil)

	resp, err := svc.ListUsers(context.Background(), "org-1", ScimListQuery{StartIndex: 11, Count: 10})
	require.NoError(t, err)
	assert.Equal(t, 12, resp.TotalResults)
	assert.Len(t, resp.Resources, 1)
	assert.Equal(t, len(resp.Resources), resp.ItemsPerPage)
}

func TestService_ListGroups_ItemsPerPageMatchesReturnedResources(t *testing.T) {
	ctrl, uowMock, svc := setupScimServiceTest(t)
	defer ctrl.Finish()

	groupRepo := groupmock.NewMockRepository(ctrl)
	uowMock.EXPECT().Groups().Return(groupRepo)
	groupRepo.EXPECT().List(gomock.Any(), gomock.Any()).Return(
		[]*domaingroups.Group{{ID: "group-1", OrganizationID: "org-1"}}, int64(12), nil)

	resp, err := svc.ListGroups(context.Background(), "org-1", ScimListQuery{StartIndex: 11, Count: 10})
	require.NoError(t, err)
	assert.Equal(t, 12, resp.TotalResults)
	assert.Len(t, resp.Resources, 1)
	assert.Equal(t, len(resp.Resources), resp.ItemsPerPage)
}

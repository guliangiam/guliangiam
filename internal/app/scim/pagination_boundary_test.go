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

// TestListUsers_PaginationWindowTable pins the SCIM 2.0 row-offset window
// (RFC 7644 §3.4.2.4): startIndex is 1-based and count is the page size.
func TestListUsers_PaginationWindowTable(t *testing.T) {
	cases := []struct {
		name        string
		query       ScimListQuery
		wantOffset  int
		wantSize    int
		wantStart   int
		wantPerPage int
	}{
		{
			name:        "omitted params use 1-based start and default size",
			query:       ScimListQuery{},
			wantOffset:  0,
			wantSize:    scimMaxCount,
			wantStart:   1,
			wantPerPage: 1,
		},
		{
			name:        "first explicit page",
			query:       ScimListQuery{StartIndex: 1, Count: 25, CountSpecified: true},
			wantOffset:  0,
			wantSize:    25,
			wantStart:   1,
			wantPerPage: 1,
		},
		{
			name:        "startIndex is a row offset not a page number",
			query:       ScimListQuery{StartIndex: 26, Count: 25, CountSpecified: true},
			wantOffset:  25,
			wantSize:    25,
			wantStart:   26,
			wantPerPage: 1,
		},
		{
			name:        "deep window keeps exact row offset",
			query:       ScimListQuery{StartIndex: 101, Count: 100, CountSpecified: true},
			wantOffset:  100,
			wantSize:    100,
			wantStart:   101,
			wantPerPage: 1,
		},
		{
			name:        "startIndex zero normalizes to first row",
			query:       ScimListQuery{StartIndex: 0, Count: 10, CountSpecified: true},
			wantOffset:  0,
			wantSize:    10,
			wantStart:   1,
			wantPerPage: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl, uowMock, svc := setupScimServiceTest(t)
			defer ctrl.Finish()

			userRepo := usermock.NewMockRepository(ctrl)
			uowMock.EXPECT().Users().Return(userRepo)
			userRepo.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, q domainusers.ListQuery) ([]*domainusers.User, int64, error) {
					assert.Equal(t, tc.wantOffset, q.Offset)
					assert.Equal(t, tc.wantSize, q.PageSize)
					return []*domainusers.User{{ID: "u-1", Username: "alice"}}, int64(1), nil
				})

			resp, err := svc.ListUsers(context.Background(), "org-1", tc.query)
			require.NoError(t, err)
			assert.Equal(t, int64(1), int64(resp.TotalResults))
			assert.Equal(t, tc.wantStart, resp.StartIndex)
			assert.Len(t, resp.Resources, tc.wantPerPage)
			assert.Equal(t, tc.wantPerPage, resp.ItemsPerPage)
		})
	}
}

// TestListUsers_ExplicitCountZeroIsZeroResourceProjection: RFC 7644
// count=0 asks for no resources while totalResults still reports the filtered
// match count. The repository still evaluates COUNT (paired with a minimal
// window) and the app discards the returned rows.
func TestListUsers_ExplicitCountZeroIsZeroResourceProjection(t *testing.T) {
	ctrl, uowMock, svc := setupScimServiceTest(t)
	defer ctrl.Finish()

	userRepo := usermock.NewMockRepository(ctrl)
	uowMock.EXPECT().Users().Return(userRepo)
	userRepo.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, q domainusers.ListQuery) ([]*domainusers.User, int64, error) {
			assert.Equal(t, 1, q.PageSize, "zero-page uses the smallest valid repository window")
			assert.Equal(t, 40, q.Offset, "startIndex=41 still maps to offset 40")
			return []*domainusers.User{
				{ID: "u-41", Username: "row-41"},
				{ID: "u-42", Username: "row-42"},
			}, int64(137), nil
		})

	resp, err := svc.ListUsers(context.Background(), "org-1", ScimListQuery{
		StartIndex: 41, Count: 0, CountSpecified: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 137, resp.TotalResults)
	assert.Equal(t, 41, resp.StartIndex)
	assert.Equal(t, 0, resp.ItemsPerPage)
	assert.NotNil(t, resp.Resources)
	assert.Empty(t, resp.Resources)
}

// TestListUsers_StartIndexBeyondTotalReturnsEmptyPage: an out-of-range
// startIndex is not an error; totalResults stays the filtered total and the
// page is empty while the requested startIndex is echoed.
func TestListUsers_StartIndexBeyondTotalReturnsEmptyPage(t *testing.T) {
	ctrl, uowMock, svc := setupScimServiceTest(t)
	defer ctrl.Finish()

	userRepo := usermock.NewMockRepository(ctrl)
	uowMock.EXPECT().Users().Return(userRepo)
	userRepo.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, q domainusers.ListQuery) ([]*domainusers.User, int64, error) {
			assert.Equal(t, 9999, q.Offset)
			return []*domainusers.User{}, int64(3), nil
		})

	resp, err := svc.ListUsers(context.Background(), "org-1", ScimListQuery{
		StartIndex: 10000, Count: 100, CountSpecified: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 3, resp.TotalResults)
	assert.Equal(t, 10000, resp.StartIndex)
	assert.Equal(t, 0, resp.ItemsPerPage)
	assert.Empty(t, resp.Resources)
}

// TestListGroups_PaginationBoundaries mirrors the user-facing contract for
// groups: explicit count=0 projection and out-of-range startIndex.
func TestListGroups_PaginationBoundaries(t *testing.T) {
	t.Run("explicit count zero", func(t *testing.T) {
		ctrl, uowMock, svc := setupScimServiceTest(t)
		defer ctrl.Finish()

		groupRepo := groupmock.NewMockRepository(ctrl)
		uowMock.EXPECT().Groups().Return(groupRepo)
		groupRepo.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, q domaingroups.ListQuery) ([]*domaingroups.Group, int64, error) {
				assert.Equal(t, 1, q.PageSize)
				return []*domaingroups.Group{{ID: "g-1", DisplayName: "admins"}}, int64(9), nil
			})

		resp, err := svc.ListGroups(context.Background(), "org-1", ScimListQuery{Count: 0, CountSpecified: true})
		require.NoError(t, err)
		assert.Equal(t, 9, resp.TotalResults)
		assert.Equal(t, 1, resp.StartIndex)
		assert.Equal(t, 0, resp.ItemsPerPage)
		assert.Empty(t, resp.Resources)
	})

	t.Run("startIndex beyond total", func(t *testing.T) {
		ctrl, uowMock, svc := setupScimServiceTest(t)
		defer ctrl.Finish()

		groupRepo := groupmock.NewMockRepository(ctrl)
		uowMock.EXPECT().Groups().Return(groupRepo)
		groupRepo.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, q domaingroups.ListQuery) ([]*domaingroups.Group, int64, error) {
				assert.Equal(t, 500, q.Offset)
				return []*domaingroups.Group{}, int64(2), nil
			})

		resp, err := svc.ListGroups(context.Background(), "org-1", ScimListQuery{
			StartIndex: 501, Count: 25, CountSpecified: true,
		})
		require.NoError(t, err)
		assert.Equal(t, 2, resp.TotalResults)
		assert.Equal(t, 501, resp.StartIndex)
		assert.Empty(t, resp.Resources)
	})
}

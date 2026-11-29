package scim

import (
	"context"
	"errors"
	"testing"

	domaingroups "github.com/guliangiam/guliangiam/internal/domain/groups"
	groupmock "github.com/guliangiam/guliangiam/internal/domain/groups/mock"
	domainquery "github.com/guliangiam/guliangiam/internal/domain/query"
	domainusers "github.com/guliangiam/guliangiam/internal/domain/users"
	usermock "github.com/guliangiam/guliangiam/internal/domain/users/mock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestListUsers_PassesCompleteFilterExpressionToRepository(t *testing.T) {
	for _, tt := range []struct {
		filter string
		op     domainquery.Operator
	}{
		{`userName eq "alice"`, domainquery.Eq},
		{`userName ne "alice"`, domainquery.Ne},
		{`userName sw "ali"`, domainquery.Sw},
		{`userName ew "ice"`, domainquery.Ew},
		{`userName co "lic"`, domainquery.Co},
		{`userName pr`, domainquery.Pr},
		{`meta.created gt "2026-01-01T00:00:00Z"`, domainquery.Gt},
		{`meta.created lt "2026-01-01T00:00:00Z"`, domainquery.Lt},
		{`meta.created ge "2026-01-01T00:00:00Z"`, domainquery.Ge},
		{`meta.created le "2026-01-01T00:00:00Z"`, domainquery.Le},
	} {
		t.Run(tt.filter, func(t *testing.T) {
			ctrl, uow, svc := setupScimServiceTest(t)
			repo := usermock.NewMockRepository(ctrl)
			uow.EXPECT().Users().Return(repo)
			repo.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, got domainusers.ListQuery) ([]*domainusers.User, int64, error) {
					require.NotNil(t, got.Filter)
					assert.Equal(t, tt.op, got.Filter.Operator)
					assert.Empty(t, got.Keyword, "SCIM filters must not broaden into unrelated keyword search")
					return nil, 0, nil
				})
			_, err := svc.ListUsers(context.Background(), "org-1", ScimListQuery{Filter: tt.filter})
			require.NoError(t, err)
		})
	}
}

func TestListGroups_PassesCompleteFilterExpressionToRepository(t *testing.T) {
	ctrl, uow, svc := setupScimServiceTest(t)
	repo := groupmock.NewMockRepository(ctrl)
	uow.EXPECT().Groups().Return(repo)
	repo.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, got domaingroups.ListQuery) ([]*domaingroups.Group, int64, error) {
			require.NotNil(t, got.Filter)
			assert.Equal(t, domainquery.Or, got.Filter.Operator)
			assert.Equal(t, domainquery.Not, got.Filter.Right.Operator)
			assert.Equal(t, "members.value", got.Filter.Right.Left.Attribute)
			return nil, 0, nil
		})
	_, err := svc.ListGroups(context.Background(), "org-1", ScimListQuery{
		Filter: `displayName co "Eng" or not members.value pr`,
	})
	require.NoError(t, err)
}

func TestListFilters_RejectInvalidFilterBeforeRepositoryAccess(t *testing.T) {
	tests := []struct {
		name     string
		resource string
		filter   string
	}{
		{"user unknown attribute", "users", `password eq "secret"`},
		{"user unknown nested attribute", "users", `name.middleName eq "A"`},
		{"user attribute injection", "users", `userName; DROP TABLE users eq "x"`},
		{"user invalid boolean", "users", `active eq "yes"`},
		{"user boolean ordering", "users", `active gt "false"`},
		{"user invalid timestamp", "users", `meta.created gt "not-a-time"`},
		{"user timestamp pattern", "users", `meta.created sw "2026"`},
		{"group unknown attribute", "groups", `name eq "engineering"`},
		{"group member typo", "groups", `members.id eq "user-1"`},
		{"group malformed", "groups", `displayName eq`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := Service{} // A rejected filter must not touch the repository.
			var err error
			require.NotPanics(t, func() {
				if tt.resource == "users" {
					_, err = svc.ListUsers(context.Background(), "org-1", ScimListQuery{Filter: tt.filter})
				} else {
					_, err = svc.ListGroups(context.Background(), "org-1", ScimListQuery{Filter: tt.filter})
				}
			})
			require.Error(t, err)
			var appErr *apperrors.Error
			require.True(t, errors.As(err, &appErr))
			assert.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
			assert.Equal(t, "invalidFilter", appErr.Meta["scimType"])
		})
	}
}

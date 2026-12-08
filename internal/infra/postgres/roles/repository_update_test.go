package roles

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/roles"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestUpdate_QueryRowError(t *testing.T) {
	ctx := context.Background()
	role := &domain.Role{OrganizationID: "org-1"}
	mockDB := &shared.MockDBTX{
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			assert.Equal(t, "org-1", args[len(args)-1], "update must carry the entity organization")
			return shared.NewMockRow(nil, fmt.Errorf("db error"))
		},
	}
	repo := NewRepository(mockDB)
	err := repo.Update(ctx, role)
	assert.Error(t, err)
}

func TestUpdate_ZeroRowsWithCurrentRevisionIsPreconditionFailed(t *testing.T) {
	ctx := context.Background()
	role := &domain.Role{ID: "role-1", OrganizationID: "org-1", Revision: 3}
	queryCalls := 0
	mockDB := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			if sql == queryUpdateRole {
				assert.Equal(t, int64(2), args[8], "CAS uses Revision-1")
				return shared.NewMockRow(nil, pgx.ErrNoRows)
			}
			assert.Equal(t, querySelectRoleRevision, sql)
			assert.Equal(t, []any{"role-1", "org-1"}, args)
			return shared.NewMockRow([]any{int64(9)}, nil)
		},
	}

	err := NewRepository(mockDB).Update(ctx, role)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.Equal(t, 412, appErr.HTTPStatus())
	assert.Equal(t, int64(9), appErr.Meta["revision"])
	assert.Equal(t, 2, queryCalls, "UPDATE miss + exactly one classification probe")
}

func TestUpdate_ZeroRowsMissingOrForeignIsNotFound(t *testing.T) {
	ctx := context.Background()
	role := &domain.Role{ID: "role-1", OrganizationID: "org-1", Revision: 3}
	queryCalls := 0
	mockDB := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			if sql == queryUpdateRole {
				return shared.NewMockRow(nil, pgx.ErrNoRows)
			}
			assert.Equal(t, querySelectRoleRevision, sql)
			assert.Equal(t, []any{"role-1", "org-1"}, args)
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		},
	}

	err := NewRepository(mockDB).Update(ctx, role)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
	assert.Equal(t, 2, queryCalls)
}

func TestUpdate_ZeroRowsSameRevisionReadsBackAndSucceeds(t *testing.T) {
	ctx := context.Background()
	role := &domain.Role{ID: "role-1", OrganizationID: "org-1", Revision: 3}
	queryCalls := 0
	mockDB := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			if sql == queryUpdateRole {
				return shared.NewMockRow(nil, pgx.ErrNoRows)
			}
			return shared.NewMockRow([]any{int64(2)}, nil)
		},
	}

	err := NewRepository(mockDB).Update(ctx, role)
	require.NoError(t, err)
	assert.Equal(t, int64(2), role.Revision)
	assert.Equal(t, 3, queryCalls, "classification must not return a revision; readback is a separate query")
}

func TestUpdate_Success(t *testing.T) {
	ctx := context.Background()
	role := &domain.Role{OrganizationID: "org-1", Revision: 2}
	queryCalls := 0
	mockDB := &shared.MockDBTX{
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			assert.Equal(t, queryUpdateRole, sql)
			assert.Equal(t, "org-1", args[len(args)-1])
			return shared.NewMockRow([]any{int64(2)}, nil)
		},
	}
	repo := NewRepository(mockDB)
	err := repo.Update(ctx, role)
	assert.NoError(t, err)
	assert.Equal(t, int64(2), role.Revision)
	assert.Equal(t, 1, queryCalls, "successful RETURNING update needs no probe/readback")
}

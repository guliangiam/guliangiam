package syncers

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/syncers"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestUpdate_QueryRowError(t *testing.T) {
	ctx := context.Background()
	syncer := &domain.Syncer{}
	mockDB := &shared.MockDBTX{
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			return shared.NewMockRow(nil, fmt.Errorf("db error"))
		},
	}
	repo := NewRepository(mockDB)
	err := repo.Update(ctx, syncer)
	assert.Error(t, err)
}

func TestUpdate_RevisionConflict(t *testing.T) {
	ctx := context.Background()
	syncer := &domain.Syncer{ID: "syncer-1", OrganizationID: "org-1", Revision: 3}
	queryCalls := 0
	mockDB := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			if sql == queryUpdateSyncer {
				return shared.NewMockRow(nil, pgx.ErrNoRows)
			}
			assert.Equal(t, querySelectSyncerRevision, sql)
			assert.Equal(t, []any{"syncer-1", "org-1"}, args)
			return shared.NewMockRow([]any{int64(9)}, nil)
		},
	}
	err := NewRepository(mockDB).Update(ctx, syncer)
	var appErr *apperrors.Error
	assert.ErrorAs(t, err, &appErr)
	if appErr != nil {
		assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
		assert.Equal(t, 412, appErr.HTTPStatus())
		assert.Equal(t, int64(9), appErr.Meta["revision"])
	}
	assert.Equal(t, 2, queryCalls)
}

func TestUpdate_Success(t *testing.T) {
	ctx := context.Background()
	syncer := &domain.Syncer{ID: "syncer-1", OrganizationID: "org-1"}
	var gotSQL string
	var gotArgs []any
	mockDB := &shared.MockDBTX{
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			gotSQL = sql
			gotArgs = args
			return shared.NewMockRow([]any{int64(2)}, nil)
		},
	}
	repo := NewRepository(mockDB)
	err := repo.Update(ctx, syncer)
	assert.NoError(t, err)
	assert.Equal(t, int64(2), syncer.Revision)
	require.Contains(t, gotSQL, "organization_id = guliangiam.resolve_org_id($29)")
	require.Len(t, gotArgs, 29)
	require.Equal(t, "syncer-1", gotArgs[27])
	require.Equal(t, "org-1", gotArgs[28], "update must carry the entity organization predicate")
}

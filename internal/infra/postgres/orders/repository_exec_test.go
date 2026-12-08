package orders

import (
	"context"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/orders"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOrders_NewRepository(t *testing.T) {
	db := &shared.MockDBTX{}
	repo := NewRepository(db)
	assert.NotNil(t, repo)
}

func TestOrders_Create(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.Order{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "INSERT")
}

func TestOrders_Create_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Order{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	assert.Error(t, err)
}

func TestOrders_Update(t *testing.T) {
	var capturedSQL string
	var capturedArgs []any
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			capturedArgs = args
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
		QueryRowFn: func(context.Context, string, ...any) pgx.Row {
			t.Fatal("successful UPDATE must not trigger a revision probe")
			return nil
		},
	}
	repo := NewRepository(db)

	item := &domain.Order{ID: "order-1", OrganizationID: "org-1", Revision: 3}
	err := repo.Update(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "UPDATE")
	assert.Contains(t, capturedSQL, "organization_id=$17::uuid AND revision=$18")
	require.Len(t, capturedArgs, 18)
	assert.Equal(t, "org-1", capturedArgs[16], "update must carry the entity organization predicate")
	assert.Equal(t, int64(2), capturedArgs[17], "CAS must use the revision read before app increment")
}

func TestOrders_Update_ZeroRowsWithCurrentRevisionIsPreconditionFailed(t *testing.T) {
	queryCalls := 0
	db := &shared.MockDBTX{
		ExecFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			assert.Equal(t, QueryUpdate, sql)
			assert.Equal(t, int64(2), args[17])
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			assert.Equal(t, querySelectOrderRevision, sql)
			assert.Equal(t, []any{"order-1", "org-1"}, args)
			return shared.NewMockRow([]any{int64(9)}, nil)
		},
	}

	err := NewRepository(db).Update(t.Context(), &domain.Order{
		ID: "order-1", OrganizationID: "org-1", Revision: 3,
	})

	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.Equal(t, 412, appErr.HTTPStatus())
	assert.Equal(t, int64(9), appErr.Meta["revision"])
	assert.Equal(t, 1, queryCalls, "zero-row UPDATE must perform exactly one classification read")
}

func TestOrders_Update_ZeroRowsMissingOrForeignIsNotFound(t *testing.T) {
	queryCalls := 0
	db := &shared.MockDBTX{
		ExecFn: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			assert.Equal(t, querySelectOrderRevision, sql)
			assert.Equal(t, []any{"order-1", "org-1"}, args)
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		},
	}

	err := NewRepository(db).Update(t.Context(), &domain.Order{
		ID: "order-1", OrganizationID: "org-1", Revision: 3,
	})

	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
	assert.Equal(t, 1, queryCalls)
}

func TestOrders_Update_ZeroRowsSameRevisionReadsBack(t *testing.T) {
	queryCalls := 0
	db := &shared.MockDBTX{
		ExecFn: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(context.Context, string, ...any) pgx.Row {
			queryCalls++
			return shared.NewMockRow([]any{int64(2)}, nil)
		},
	}
	order := &domain.Order{ID: "order-1", OrganizationID: "org-1", Revision: 3}

	err := NewRepository(db).Update(t.Context(), order)
	require.NoError(t, err)
	assert.Equal(t, int64(2), order.Revision)
	assert.Equal(t, 2, queryCalls, "classification plus explicit revision readback")
}

func TestOrders_Update_ZeroRowsProbeErrorPropagates(t *testing.T) {
	probeErr := assert.AnError
	db := &shared.MockDBTX{
		ExecFn: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(context.Context, string, ...any) pgx.Row {
			return shared.NewMockRow(nil, probeErr)
		},
	}

	err := NewRepository(db).Update(t.Context(), &domain.Order{
		ID: "order-1", OrganizationID: "org-1", Revision: 3,
	})
	require.ErrorIs(t, err, probeErr)
}

func TestOrders_Update_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Order{ID: "test-1"}
	err := repo.Update(t.Context(), item)
	assert.Error(t, err)
}

func TestOrders_Delete(t *testing.T) {
	var capturedSQL string
	var capturedArgs []any
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			capturedArgs = args
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "order-1", "org-1")
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
	assert.Contains(t, capturedSQL, "organization_id = guliangiam.resolve_org_id($2)")
	require.Equal(t, []any{"order-1", "org-1"}, capturedArgs)
}

func TestOrders_Delete_ForeignOrganizationIsNotFound(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("DELETE 0"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "order-1", "org-1")
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestOrders_Delete_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "order-1", "org-1")
	assert.Error(t, err)
}

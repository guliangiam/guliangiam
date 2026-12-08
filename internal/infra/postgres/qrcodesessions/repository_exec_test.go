package qrcodesessions

import (
	"context"
	"fmt"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/qrcodesessions"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQrcodesessions_NewRepository(t *testing.T) {
	db := &shared.MockDBTX{}
	repo := NewRepository(db)
	assert.NotNil(t, repo)
}

func TestQrcodesessions_Create(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.Session{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "INSERT")
}

func TestQrcodesessions_Create_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Session{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	assert.Error(t, err)
}

func TestQrcodesessions_UpdateStatus(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.Session{ID: "test-1"}
	err := repo.UpdateStatus(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "UPDATE")
}

func TestQrcodesessions_UpdateStatus_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Session{ID: "test-1"}
	err := repo.UpdateStatus(t.Context(), item)
	assert.Error(t, err)
}

func TestQrcodesessions_DeleteByCodeID(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.DeleteByCodeID(t.Context(), "test-1")
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
}

func TestQrcodesessions_DeleteByCodeID_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	err := repo.DeleteByCodeID(t.Context(), "test-1")
	assert.Error(t, err)
}

func TestQrcodesessions_DeleteConfirmed(t *testing.T) {
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name     string
		affected int64
		want     int64
	}{
		{name: "consumed", affected: 1, want: 1},
		{name: "state revision or expiry changed", affected: 0, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &shared.MockDBTX{ExecFn: func(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
				assert.Contains(t, query, "status = 'confirmed'")
				assert.Contains(t, query, "revision = $2")
				assert.Contains(t, query, "expires_at >= $3")
				assert.Equal(t, []any{"test-1", int64(3), now}, args)
				return pgconn.NewCommandTag(fmt.Sprintf("DELETE %d", tc.affected)), nil
			}}
			repo := NewRepository(db)
			affected, err := repo.DeleteConfirmed(t.Context(), "test-1", 3, now)
			require.NoError(t, err)
			assert.Equal(t, tc.want, affected)
		})
	}
}

func TestQrcodesessions_DeleteConfirmed_Error(t *testing.T) {
	db := &shared.MockDBTX{ExecFn: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
		return pgconn.CommandTag{}, assert.AnError
	}}
	repo := NewRepository(db)
	affected, err := repo.DeleteConfirmed(t.Context(), "test-1", 3, time.Now())
	assert.ErrorIs(t, err, assert.AnError)
	assert.Zero(t, affected)
}

func TestQrcodesessions_DeleteExpired(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}
	repo := NewRepository(db)

	_, err := repo.DeleteExpired(t.Context())
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
}

func TestQrcodesessions_DeleteExpired_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	_, err := repo.DeleteExpired(t.Context())
	assert.Error(t, err)
}

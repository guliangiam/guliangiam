package uow

import (
	"context"
	"os"
	"testing"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	pgtenant "github.com/guliangiam/guliangiam/internal/infra/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestNestedTransactionQueryFailurePreservesOuterTransaction(t *testing.T) {
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is required for the nested transaction integration test")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	ctx := pgtenant.WithTenantScope(context.Background(), "", "", pgtenant.TenantFilterSystem)
	uow := New(pool, pool)
	require.NoError(t, uow.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		queryErr := tx.WithinTransaction(ctx, func(ctx context.Context, nested appuow.UnitOfWork) error {
			_, err := nested.Users().GetPasswordHistory(ctx, "not-a-uuid", 5)
			return err
		})
		require.Error(t, queryErr, "invalid UUID must fail inside the nested transaction")

		entries, err := tx.Users().GetPasswordHistory(ctx, "00000000-0000-0000-0000-000000000000", 5)
		require.NoError(t, err, "outer transaction must remain usable after nested rollback")
		require.Empty(t, entries)
		return nil
	}))
}

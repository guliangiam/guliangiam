package orders

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/orders"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// TestOrderRevisionCASPostgres is an opt-in real database probe. Point
// GIAM_TEST_PG_DSN at an already-migrated disposable database owned by a role
// that bypasses FORCE RLS. It creates and removes only its own organization
// and order rows.
func TestOrderRevisionCASPostgres(t *testing.T) {
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is required for real PostgreSQL order CAS test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, pool.Ping(ctx))

	orgID := uuid.NewString()
	orderID := uuid.NewString()
	slug := "order-cas-" + strings.ReplaceAll(orgID, "-", "")
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1::uuid, $2, $3)`,
		orgID, slug, "order CAS disposable")
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.orders WHERE organization_id=$1::uuid`, orgID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.organizations WHERE id=$1::uuid`, orgID)
	})

	now := time.Now().UTC()
	repo := NewRepository(pool)
	order := &domain.Order{
		ID: orderID, OrganizationID: orgID, Name: "cas-order", DisplayName: "initial",
		State: "created", Currency: "CNY", CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	require.NoError(t, repo.Create(ctx, order))

	base, err := repo.GetByIDForOrganization(ctx, orderID, orgID)
	require.NoError(t, err)

	const writers = 2
	start := make(chan struct{})
	errs := make([]error, writers)
	var wg sync.WaitGroup
	for i := range writers {
		writer := *base
		writer.DisplayName = "concurrent-" + string(rune('a'+i))
		writer.UpdatedAt = now.Add(time.Duration(i+1) * time.Second)
		writer.Revision = base.Revision + 1
		wg.Add(1)
		go func(index int, candidate domain.Order) {
			defer wg.Done()
			<-start
			errs[index] = repo.Update(ctx, &candidate)
		}(i, writer)
	}
	close(start)
	wg.Wait()

	successes, preconditions := 0, 0
	for _, updateErr := range errs {
		if updateErr == nil {
			successes++
			continue
		}
		var appErr *apperrors.Error
		require.True(t, errors.As(updateErr, &appErr))
		assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
		assert.Equal(t, 412, appErr.HTTPStatus())
		assert.Equal(t, int64(2), appErr.Meta["revision"])
		preconditions++
	}
	assert.Equal(t, 1, successes)
	assert.Equal(t, 1, preconditions)

	after, err := repo.GetByIDForOrganization(ctx, orderID, orgID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), after.Revision)
	assert.Contains(t, []string{"concurrent-a", "concurrent-b"}, after.DisplayName)

	missing := *base
	missing.ID = uuid.NewString()
	missing.Revision = base.Revision + 1
	err = repo.Update(ctx, &missing)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

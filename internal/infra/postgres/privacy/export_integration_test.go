package privacy

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// TestCollectSubjectDataPostgres verifies the cross-table subject aggregation on
// the real runtime schema. It provisions its own throwaway organization/user so
// the result does not depend on the seeded admin surviving earlier serial
// packages' TRUNCATE in the shared canary database (G3 C-group).
func TestCollectSubjectDataPostgres(t *testing.T) {
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	organizationID := uuid.NewString()
	userID := uuid.NewString()
	_, err = pool.Exec(ctx,
		`INSERT INTO guliangiam.organizations (id, slug, display_name, status)
		 VALUES ($1::uuid, $2, $3, 'active')`,
		organizationID, "privacy-it-"+organizationID, "Privacy Isolation "+organizationID[:8])
	require.NoError(t, err)
	_, err = pool.Exec(ctx,
		`INSERT INTO guliangiam.users (id, organization_id, username, user_type, status)
		 VALUES ($1::uuid, $2::uuid, $3, 'user', 'active')`,
		userID, organizationID, "privacy-user-"+userID)
	require.NoError(t, err)
	t.Cleanup(func() {
		// users.organization_id is ON DELETE RESTRICT; delete the subject first,
		// then the tenant. Fail loudly instead of silently leaving UUID fixtures.
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		_, userErr := pool.Exec(cleanupCtx, `DELETE FROM guliangiam.users WHERE id = $1::uuid`, userID)
		_, orgErr := pool.Exec(cleanupCtx, `DELETE FROM guliangiam.organizations WHERE id = $1::uuid`, organizationID)
		require.NoError(t, userErr)
		require.NoError(t, orgErr)
	})

	records, region, err := NewRepository(pool).CollectSubjectData(ctx, organizationID, "user", userID)
	require.NoError(t, err)
	require.NotEmpty(t, records)
	require.NotEmpty(t, region)
	for _, record := range records {
		require.Equal(t, userID, record.SubjectID)
		require.NotEmpty(t, record.Category)
	}
}

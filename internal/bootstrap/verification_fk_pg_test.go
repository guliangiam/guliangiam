package bootstrap

import (
	"context"
	"os"
	"testing"
	"time"

	postgresapplications "github.com/guliangiam/guliangiam/internal/infra/postgres/applications"
	postgresverifications "github.com/guliangiam/guliangiam/internal/infra/postgres/verifications"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestVerificationContextForeignKeysPostgres(t *testing.T) {
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is required for verification foreign-key tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	t.Run("context deletion cascades short-lived codes", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback(context.Background()) }()

		var organizationID, applicationID, providerID string
		require.NoError(t, tx.QueryRow(ctx, `SELECT id::text FROM guliangiam.organizations WHERE slug = 'built-in'`).Scan(&organizationID))
		require.NoError(t, tx.QueryRow(ctx, `
			INSERT INTO guliangiam.applications (id, organization_id, slug, display_name)
			VALUES (gen_random_uuid(), $1, 'fk-review-' || gen_random_uuid()::text, 'FK Review App')
			RETURNING id::text`, organizationID).Scan(&applicationID))
		require.NoError(t, tx.QueryRow(ctx, `
			INSERT INTO guliangiam.providers (id, organization_id, display_name, category, provider_type, client_secret, client_secret2, app_secret, password)
			VALUES (gen_random_uuid(), $1, 'FK Review Provider', 'notification', 'smtp', '', '', '', '')
			RETURNING id::text`, organizationID).Scan(&providerID))

		var verificationID string
		require.NoError(t, tx.QueryRow(ctx, `
			INSERT INTO guliangiam.verifications (id, organization_id, type, recipient, code, expires_at, application_id, provider_id)
			VALUES (gen_random_uuid(), $1, 'email', 'fk-review@example.invalid', 'not-a-real-code', now() + interval '10 minutes', $2, $3)
			RETURNING id::text`, organizationID, applicationID, providerID).Scan(&verificationID))
		_, err = tx.Exec(ctx, `DELETE FROM guliangiam.providers WHERE id = $1`, providerID)
		require.NoError(t, err)
		var remaining int
		require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM guliangiam.verifications WHERE id = $1`, verificationID).Scan(&remaining))
		require.Zero(t, remaining, "provider deletion must invalidate the verification code")

		require.NoError(t, tx.QueryRow(ctx, `
			INSERT INTO guliangiam.verifications (id, organization_id, type, recipient, code, expires_at, application_id)
			VALUES (gen_random_uuid(), $1, 'email', 'fk-review@example.invalid', 'not-a-real-code', now() + interval '10 minutes', $2)
			RETURNING id::text`, organizationID, applicationID).Scan(&verificationID))
		_, err = tx.Exec(ctx, `DELETE FROM guliangiam.applications WHERE id = $1`, applicationID)
		require.NoError(t, err)
		require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM guliangiam.verifications WHERE id = $1`, verificationID).Scan(&remaining))
		require.Zero(t, remaining, "application deletion must invalidate the verification code")

		require.NoError(t, tx.QueryRow(ctx, `
			INSERT INTO guliangiam.applications (id, organization_id, slug, display_name)
			VALUES (gen_random_uuid(), $1, 'fk-review-' || gen_random_uuid()::text, 'FK Review App')
			RETURNING id::text`, organizationID).Scan(&applicationID))
		require.NoError(t, tx.QueryRow(ctx, `
			INSERT INTO guliangiam.providers (id, organization_id, display_name, category, provider_type, client_secret, client_secret2, app_secret, password)
			VALUES (gen_random_uuid(), $1, 'FK Review Provider', 'notification', 'smtp', '', '', '', '')
			RETURNING id::text`, organizationID).Scan(&providerID))
		repository := postgresverifications.NewRepository(tx)
		for _, column := range []string{"application_id", "provider_id"} {
			var contextID string
			if column == "application_id" {
				contextID = applicationID
			} else {
				contextID = providerID
			}
			recipient := "soft-delete-" + column + "@example.invalid"
			require.NoError(t, tx.QueryRow(ctx, `
				INSERT INTO guliangiam.verifications (id, organization_id, type, recipient, code, expires_at, application_id, provider_id)
				VALUES (gen_random_uuid(), $1, 'email', $2, 'not-a-real-code', now() + interval '10 minutes', $3, $4)
				RETURNING id::text`, organizationID, recipient, applicationID, providerID).Scan(&verificationID))
			_, err = tx.Exec(ctx, `UPDATE guliangiam.`+map[string]string{"application_id": "applications", "provider_id": "providers"}[column]+` SET deleted_at = now() WHERE id = $1`, contextID)
			require.NoError(t, err)
			_, err = repository.GetActiveByRecipient(ctx, recipient, "email")
			require.Error(t, err, "soft-deleted %s must invalidate the verification code", column)
			_, err = tx.Exec(ctx, `UPDATE guliangiam.`+map[string]string{"application_id": "applications", "provider_id": "providers"}[column]+` SET deleted_at = NULL WHERE id = $1`, contextID)
			require.NoError(t, err)
		}
	})

	t.Run("public application owner lookup bypasses RLS without exposing configuration", func(t *testing.T) {
		appDSN := os.Getenv("GIAM_TEST_PG_APP_DSN")
		if appDSN == "" {
			t.Skip("GIAM_TEST_PG_APP_DSN is required for the restricted-role RLS check")
		}
		appPool, err := pgxpool.New(ctx, appDSN)
		require.NoError(t, err)
		t.Cleanup(appPool.Close)
		var applicationID, organizationID string
		require.NoError(t, pool.QueryRow(ctx, `SELECT id::text, organization_id::text FROM guliangiam.applications WHERE deleted_at IS NULL LIMIT 1`).Scan(&applicationID, &organizationID))
		var visible int
		require.NoError(t, appPool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.applications WHERE id = $1::uuid`, applicationID).Scan(&visible))
		require.Zero(t, visible, "anonymous role must not see tenant rows without the scoped public lookup")
		repository := postgresapplications.NewRepository(appPool, pool)
		owner, err := repository.GetOrganizationIDByIDPublic(ctx, applicationID)
		require.NoError(t, err)
		require.Equal(t, organizationID, owner)
	})

	for _, column := range []string{"application_id", "provider_id"} {
		t.Run("dangling "+column+" rejected", func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback(context.Background()) }()
			_, err = tx.Exec(ctx, `
				INSERT INTO guliangiam.verifications (id, organization_id, type, recipient, code, expires_at, `+column+`)
				SELECT gen_random_uuid(), id, 'email', 'fk-review@example.invalid', 'not-a-real-code', now() + interval '10 minutes', gen_random_uuid()
				FROM guliangiam.organizations WHERE slug = 'built-in'`)
			var pgErr *pgconn.PgError
			require.ErrorAs(t, err, &pgErr)
			require.Equal(t, "23503", pgErr.Code)
		})
	}
}

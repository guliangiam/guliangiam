package applications

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver for idempotent canonical-seed replay
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/applications"
)

// realSchemaOwnerDSN resolves the owner/migration DSN for the real-schema list
// probe. The canary test step overrides POSTGRES_DSN/DATABASE_URL/DB_DSN to the
// restricted app role, whose FORCE RLS session without a tenant GUC hides all
// applications; the probe must see the real catalog, so it reads owner-only
// variables and does not fall back to the app-overridden DSNs (G3 B-group).
func realSchemaOwnerDSN(t *testing.T) string {
	t.Helper()
	for _, env := range []string{"POSTGRES_TEST_DSN", "GIAM_TEST_PG_DSN"} {
		if v := os.Getenv(env); v != "" {
			return v
		}
	}
	t.Skip("POSTGRES_TEST_DSN / GIAM_TEST_PG_DSN not set — real schema integration test skipped")
	return ""
}

// ensureCanonicalSeedFixture replays the idempotent db/seeds V1 fixture. The
// serial shared canary database may have been TRUNCATEd by an earlier package,
// so the seeded application with client_id/redirect URIs is restored before
// this projection assertion. On a seeded database the replay is a no-op.
func ensureCanonicalSeedFixture(t *testing.T, dsn string) {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	var seedPath string
	for {
		candidate := filepath.Join(dir, "db", "seeds", "V1__guliangiam_seed_init.sql")
		if st, statErr := os.Stat(candidate); statErr == nil && !st.IsDir() {
			seedPath = candidate
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Skip("db/seeds/V1__guliangiam_seed_init.sql not found from test working directory")
		}
		dir = parent
	}
	seedSQL, err := os.ReadFile(seedPath)
	require.NoError(t, err)
	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	defer db.Close()
	require.NoError(t, db.PingContext(context.Background()))
	_, err = db.ExecContext(context.Background(), string(seedSQL))
	require.NoError(t, err)
}

// 真实库门控用例：列表页的客户端 ID 与重定向 URI 只能来自这一条查询，
// mock 测钉住 SQL 形状却证明不了 text[] 与 LEFT JOIN 在真实目录上可执行。
func TestList_AgainstRealSchema(t *testing.T) {
	dsn := realSchemaOwnerDSN(t)
	ensureCanonicalSeedFixture(t, dsn)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(ctx))

	repo := NewRepository(pool)
	items, _, err := repo.List(ctx, domain.ListQuery{Page: 1, PageSize: 50})
	require.NoError(t, err)

	var keyed int
	for _, item := range items {
		if item.ClientID == "" && len(item.RedirectURIs) == 0 {
			continue
		}
		keyed++
		var clientID string
		var redirectURIs []string
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT COALESCE(client_id, ''), COALESCE(oauth.redirect_uris, ARRAY[]::text[])
			   FROM guliangiam.applications apps
			   LEFT JOIN guliangiam.app_oauth_config oauth ON oauth.application_id = apps.id
			  WHERE apps.id = $1`, item.ID).Scan(&clientID, &redirectURIs))
		require.Equal(t, clientID, item.ClientID)
		require.Equal(t, redirectURIs, item.RedirectURIs)
	}
	require.Greater(t, keyed, 0, "库里已有带 client_id/redirect_uris 的应用，列表却一条都没投影出来")
}

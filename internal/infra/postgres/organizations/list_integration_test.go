package organizations

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver for idempotent canonical-seed replay
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/domain/organizations"
)

// realSchemaOwnerDSN resolves the owner/migration DSN for the real-schema
// organization list probe. The canary test step overrides POSTGRES_DSN /
// DATABASE_URL / DB_DSN to the restricted application role, whose FORCE RLS
// session without a tenant GUC hides every organization; the probe must read
// the real directory, so it uses the owner-only variables and never falls back
// to the app-overridden DSNs (G3 B-group).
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
// serial shared canary database may have been TRUNCATEd by an earlier package
// (organizations.list then returns total=0); replaying the seed restores the
// built-in organization before the assertion. On a seeded DB this is a no-op.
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

// 真实库门控用例：List 是控制台登录后第一个读（组织切换器），曾因扫描/映射缺陷
// 在真实库上返回 500。单测用 mock 覆盖不到这条链路，必须用真实 schema 盯住。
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
	items, total, err := repo.List(ctx, organizations.ListQuery{Page: 1, PageSize: 20, Status: "active"})
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(1))
	require.NotEmpty(t, items)
	require.NotEmpty(t, items[0].ID)
	require.NotEmpty(t, items[0].Slug)

	// default_application_id 必须在同一条 SQL 里联出应用名：列表页只读这一列，
	// 一旦投影退化成 UUID，控制台就把主键当名称显示（FE-B-18）。
	for _, item := range items {
		if item.Settings.DefaultApplicationID == "" {
			continue
		}
		var want string
		err := pool.QueryRow(ctx,
			`SELECT COALESCE(NULLIF(display_name, ''), slug, '') FROM guliangiam.applications
			  WHERE id::text = $1 AND deleted_at IS NULL`, item.Settings.DefaultApplicationID).Scan(&want)
		if errors.Is(err, pgx.ErrNoRows) {
			want = "" // 悬空引用：LEFT JOIN 不命中，投影为空串
		} else {
			require.NoError(t, err)
		}
		require.Equal(t, want, item.DefaultApplicationName)
		require.NotEqual(t, item.Settings.DefaultApplicationID, item.DefaultApplicationName)
	}
}

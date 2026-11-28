package applications

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/applications"
)

// 真实库门控用例：列表页的客户端 ID 与重定向 URI 只能来自这一条查询，
// mock 测钉住 SQL 形状却证明不了 text[] 与 LEFT JOIN 在真实目录上可执行。
func TestList_AgainstRealSchema(t *testing.T) {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_DSN not set — real schema integration test skipped")
	}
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

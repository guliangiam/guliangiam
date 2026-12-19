package users

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
)

func TestRepository_List_QueryError(t *testing.T) {
	mockDB := &shared.MockDBTX{
		QueryFn: func(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
			return nil, fmt.Errorf("db error")
		},
	}
	repo := NewRepository(mockDB)
	_, _, err := repo.List(context.Background(), domain.ListQuery{Page: 1, PageSize: 10})
	require.Error(t, err)
}

func TestRepository_List_CountError(t *testing.T) {
	mockDB := &shared.MockDBTX{
		QueryFn: func(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
			return shared.NewMockRows(nil), nil
		},
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			return shared.NewMockRow(nil, fmt.Errorf("count error"))
		},
	}
	repo := NewRepository(mockDB)
	_, _, err := repo.List(context.Background(), domain.ListQuery{Page: 1, PageSize: 10})
	require.Error(t, err)
}

// 回归 DBP-02：LIMIT/OFFSET 走 querykit 参数绑定；SCIM 的 startIndex（Offset）
// 覆盖页号推导值，且 pageSize 在仓储侧 clamp 到上限。
func TestRepository_List_BindsPageWindowAndHonoursExplicitOffset(t *testing.T) {
	var listSQL string
	var listArgs []any
	db := &shared.MockDBTX{
		QueryFn: func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
			listSQL, listArgs = sql, args
			return shared.NewMockRows(nil), nil
		},
		QueryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return shared.NewMockRow([]any{int64(0)}, nil)
		},
	}
	_, _, err := NewRepository(db).List(context.Background(), domain.ListQuery{
		OrganizationID: "org-1", Page: 3, PageSize: 5000, Offset: 41,
	})
	require.NoError(t, err)

	require.Contains(t, listSQL, "LIMIT $6 OFFSET $7")
	require.NotContains(t, listSQL, "LIMIT 100")
	require.Equal(t, []any{"org-1", "", "", "", nil, 100, 41}, listArgs)
}

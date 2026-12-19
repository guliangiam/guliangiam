package iga

import (
	"context"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/iga"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

// captureList 记录 querykit.List 发出的 SELECT 与 COUNT 语句（SELECT 在前）。
func captureList() (*shared.MockDBTX, *string, *[]any, *string, *[]any) {
	var listSQL, countSQL string
	var listArgs, countArgs []any
	db := &shared.MockDBTX{
		QueryFn: func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
			listSQL = sql
			listArgs = args
			return shared.NewMockRows(nil), nil
		},
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			countSQL = sql
			countArgs = args
			return shared.NewMockRow([]any{int64(0)}, nil)
		},
	}
	return db, &listSQL, &listArgs, &countSQL, &countArgs
}

// 回归 DBP-01/DBP-02：状态过滤在 SELECT 与 COUNT 上同源，分页绑定为参数而不是字面量。
func TestListCampaigns_FiltersAndBindsPageWindow(t *testing.T) {
	status := domain.CampaignActive
	db, listSQL, listArgs, countSQL, countArgs := captureList()

	_, _, err := NewRepository(db).ListCampaigns(context.Background(), domain.ListCampaignsQuery{
		OrganizationID: "org-1", Status: &status, Page: 2, PageSize: 20,
	})
	require.NoError(t, err)

	require.Contains(t, *listSQL, "WHERE organization_id = $1 AND status = $2")
	require.Contains(t, *listSQL, "ORDER BY updated_at DESC, id ASC")
	require.Contains(t, *listSQL, "LIMIT $3 OFFSET $4")
	require.NotContains(t, *listSQL, "LIMIT 20")

	require.Equal(t, "SELECT count(*) FROM guliangiam.access_campaigns WHERE organization_id = $1 AND status = $2", *countSQL)
	require.Equal(t, []any{"org-1", string(status), 20, 20}, *listArgs)
	require.Equal(t, []any{"org-1", string(status)}, *countArgs)
}

// 回归 DBP-08：仓储侧对越界 pageSize 做 clamp，与 HTTP 中间件的上限一致。
func TestListCampaigns_ClampsOversizedPageSize(t *testing.T) {
	db, _, listArgs, _, _ := captureList()

	_, _, err := NewRepository(db).ListCampaigns(context.Background(), domain.ListCampaignsQuery{
		OrganizationID: "org-1", Page: 1, PageSize: 5000,
	})
	require.NoError(t, err)
	require.Equal(t, []any{"org-1", 100, 0}, *listArgs)
}

func TestListLifecycle_FiltersAndBindsPageWindow(t *testing.T) {
	userID, roleID := "user-1", "role-1"
	status := domain.LifecycleActive
	db, listSQL, listArgs, countSQL, countArgs := captureList()

	_, _, err := NewRepository(db).ListLifecycle(context.Background(), domain.ListLifecycleQuery{
		OrganizationID: "org-1", UserID: &userID, RoleID: &roleID, Status: &status, Page: 1, PageSize: 10,
	})
	require.NoError(t, err)

	require.Contains(t, *listSQL,
		"WHERE organization_id = $1 AND user_id = $2 AND role_id = $3 AND status = $4")
	require.Contains(t, *listSQL, "ORDER BY expires_at DESC, id ASC")
	require.Contains(t, *listSQL, "LIMIT $5 OFFSET $6")
	require.Equal(t, "SELECT count(*) FROM guliangiam.access_lifecycle WHERE organization_id = $1 AND user_id = $2 AND role_id = $3 AND status = $4", *countSQL)
	require.Equal(t, []any{"org-1", userID, roleID, string(status), 10, 0}, *listArgs)
	require.Equal(t, []any{"org-1", userID, roleID, string(status)}, *countArgs)
}

// 回归 DBP-02：SOD 列表的 LIMIT/OFFSET 从字面量改为参数，SQL 文本不再被拼接。
func TestListSODRules_PageWindowIsBound(t *testing.T) {
	db, listSQL, listArgs, countSQL, countArgs := captureList()

	_, _, err := NewRepository(db).ListSODRules(context.Background(), domain.ListSODRulesQuery{
		OrganizationID: "org-1", Page: 1, PageSize: 20,
	})
	require.NoError(t, err)

	require.Contains(t, *listSQL, "ORDER BY name DESC, id ASC LIMIT $2 OFFSET $3")
	require.NotContains(t, *listSQL, "LIMIT 20")
	require.Equal(t, "SELECT count(*) FROM guliangiam.sod_rules WHERE organization_id = $1", *countSQL)
	require.Equal(t, []any{"org-1", 20, 0}, *listArgs)
	require.Equal(t, []any{"org-1"}, *countArgs)
}

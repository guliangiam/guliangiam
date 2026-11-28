package applications

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/applications"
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

func TestScanApplicationListRow_FetchesClientIDAndRedirectURIs(t *testing.T) {
	names := shared.ProjectionColumnNames(queryListApplications)
	require.NotEmpty(t, names)
	require.Equal(t, "client_id", names[10], "client_id must stay in the slim list projection")
	require.Contains(t, names, "redirect_uris", "redirect_uris must be projected for the list page")

	values := make([]any, len(names))
	for i, name := range names {
		switch name {
		case "client_id":
			values[i] = "built-in-client"
		case "redirect_uris":
			values[i] = []string{"http://127.0.0.1:7101/callback"}
		}
	}

	row, err := scanApplicationListRow(&shared.ProjectionScanner{Values: values})
	require.NoError(t, err)
	require.NotNil(t, row.ClientID)
	require.Equal(t, "built-in-client", *row.ClientID)
	require.Equal(t, []string{"http://127.0.0.1:7101/callback"}, row.RedirectURIs)
}

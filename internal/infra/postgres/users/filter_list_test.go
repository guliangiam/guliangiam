package users

import (
	"context"
	"strings"
	"testing"
	"time"

	domainquery "github.com/guliangiam/guliangiam/internal/domain/query"
	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func normalizeSQL(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func TestRepository_List_FilterRunsBeforePaginationInListAndCount(t *testing.T) {
	tests := []struct {
		name       string
		expression *domainquery.Expression
		wantSQL    string
		wantArgs   []any
	}{
		{
			name: "or preserves right branch and not",
			expression: &domainquery.Expression{Operator: domainquery.Or,
				Left: &domainquery.Expression{Operator: domainquery.Eq, Attribute: "username", Value: "alice"},
				Right: &domainquery.Expression{Operator: domainquery.And,
					Left:  &domainquery.Expression{Operator: domainquery.Co, Attribute: "displayname", Value: "team"},
					Right: &domainquery.Expression{Operator: domainquery.Not, Left: &domainquery.Expression{Operator: domainquery.Eq, Attribute: "active", Value: "true"}},
				}},
			wantSQL:  `AND ((u.username IS NOT NULL AND LOWER(u.username) = LOWER($6)) OR ((p.display_name IS NOT NULL AND LOWER(p.display_name) LIKE LOWER($7) ESCAPE '!') AND NOT ((NOT u.is_forbidden) = $8))) ORDER BY created_at ASC, id ASC LIMIT $9 OFFSET $10`,
			wantArgs: []any{"alice", "%team%", true, 2, 1},
		},
		{
			name:       "ends with escaped literal wildcards",
			expression: &domainquery.Expression{Operator: domainquery.Ew, Attribute: "username", Value: `a_%!`},
			wantSQL:    `AND (u.username IS NOT NULL AND LOWER(u.username) LIKE LOWER($6) ESCAPE '!') ORDER BY created_at ASC, id ASC LIMIT $7 OFFSET $8`,
			wantArgs:   []any{`%a!_!%!!`, 2, 1},
		},
		{
			name:       "present excludes null and empty",
			expression: &domainquery.Expression{Operator: domainquery.Pr, Attribute: "emails.value"},
			wantSQL:    `AND (p.email IS NOT NULL AND p.email <> '') ORDER BY created_at ASC, id ASC LIMIT $6 OFFSET $7`,
			wantArgs:   []any{2, 1},
		},
		{
			name:       "not equal remains attribute scoped",
			expression: &domainquery.Expression{Operator: domainquery.Ne, Attribute: "externalid", Value: "ext-1"},
			wantSQL:    `AND (u.external_id IS NOT NULL AND LOWER(u.external_id) <> LOWER($6)) ORDER BY created_at ASC, id ASC LIMIT $7 OFFSET $8`,
			wantArgs:   []any{"ext-1", 2, 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var listSQL, countSQL string
			var listArgs, countArgs []any
			db := &shared.MockDBTX{
				QueryFn: func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
					listSQL, listArgs = sql, args
					return shared.NewMockRows(nil), nil
				},
				QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
					countSQL, countArgs = sql, args
					return shared.NewMockRow([]any{int64(1)}, nil)
				},
			}
			_, total, err := NewRepository(db).List(context.Background(), domain.ListQuery{
				OrganizationID: "org-1", Page: 1, PageSize: 2, Offset: 1, Filter: tt.expression,
			})
			require.NoError(t, err)
			assert.Equal(t, int64(1), total)
			assert.Contains(t, normalizeSQL(listSQL), normalizeSQL(tt.wantSQL))
			assert.Contains(t, normalizeSQL(countSQL), normalizeSQL(strings.SplitN(tt.wantSQL, " ORDER BY ", 2)[0]))
			assert.Equal(t, append([]any{"org-1", "", "", "", nil}, tt.wantArgs...), listArgs)
			assert.Equal(t, append([]any{"org-1", "", "", "", nil}, tt.wantArgs[:len(tt.wantArgs)-2]...), countArgs)
		})
	}
}

func TestRepository_List_FilterComparisons(t *testing.T) {
	for _, tt := range []struct {
		op      domainquery.Operator
		wantSQL string
		wantArg any
	}{
		{domainquery.Gt, `u.updated_at > $6`, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		{domainquery.Lt, `u.updated_at < $6`, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		{domainquery.Ge, `u.updated_at >= $6`, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		{domainquery.Le, `u.updated_at <= $6`, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
	} {
		t.Run(string(tt.op), func(t *testing.T) {
			var gotArgs []any
			db := &shared.MockDBTX{
				QueryFn: func(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
					gotArgs = args
					return shared.NewMockRows(nil), nil
				},
				QueryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
					return shared.NewMockRow([]any{int64(0)}, nil)
				},
			}
			_, _, err := NewRepository(db).List(context.Background(), domain.ListQuery{Filter: &domainquery.Expression{
				Operator: tt.op, Attribute: "meta.lastmodified", Value: "2026-01-02T03:04:05Z",
			}})
			require.NoError(t, err)
			assert.Equal(t, tt.wantArg, gotArgs[5])
		})
	}
}

func TestRepository_List_RejectsUnknownFilterBeforeQuery(t *testing.T) {
	repo := NewRepository(&shared.MockDBTX{})
	_, _, err := repo.List(context.Background(), domain.ListQuery{Filter: &domainquery.Expression{
		Operator: domainquery.Eq, Attribute: "password", Value: "x",
	}})
	require.Error(t, err)
}

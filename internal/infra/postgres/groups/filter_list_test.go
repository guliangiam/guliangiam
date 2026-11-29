package groups

import (
	"context"
	"strings"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/groups"
	domainquery "github.com/guliangiam/guliangiam/internal/domain/query"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func normalizeSQL(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func TestRepository_List_GroupFilterRunsBeforePaginationInListAndCount(t *testing.T) {
	tests := []struct {
		name       string
		expression *domainquery.Expression
		wantClause string
		wantArgs   []any
	}{
		{
			name: "display name or member",
			expression: &domainquery.Expression{Operator: domainquery.Or,
				Left:  &domainquery.Expression{Operator: domainquery.Ew, Attribute: "displayname", Value: "Team"},
				Right: &domainquery.Expression{Operator: domainquery.Eq, Attribute: "members.value", Value: "user-1"}},
			wantClause: `AND ((display_name IS NOT NULL AND LOWER(display_name) LIKE LOWER($5) ESCAPE '!') OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(COALESCE(users, '[]'::jsonb)) AS member(value) WHERE (member.value IS NOT NULL AND LOWER(member.value) = LOWER($6)))) ORDER BY created_at DESC, id ASC LIMIT $7 OFFSET $8`,
			wantArgs:   []any{"%Team", "user-1", 2, 1},
		},
		{
			name:       "member present",
			expression: &domainquery.Expression{Operator: domainquery.Pr, Attribute: "members.value"},
			wantClause: `AND (jsonb_array_length(COALESCE(users, '[]'::jsonb)) > 0) ORDER BY created_at DESC, id ASC LIMIT $5 OFFSET $6`,
			wantArgs:   []any{2, 1},
		},
		{
			name:       "not display name",
			expression: &domainquery.Expression{Operator: domainquery.Not, Left: &domainquery.Expression{Operator: domainquery.Co, Attribute: "displayname", Value: "Eng"}},
			wantClause: `AND NOT ((display_name IS NOT NULL AND LOWER(display_name) LIKE LOWER($5) ESCAPE '!')) ORDER BY created_at DESC, id ASC LIMIT $6 OFFSET $7`,
			wantArgs:   []any{"%Eng%", 2, 1},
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
			assert.Contains(t, normalizeSQL(listSQL), normalizeSQL(tt.wantClause))
			assert.Contains(t, normalizeSQL(countSQL), normalizeSQL(strings.SplitN(tt.wantClause, " ORDER BY ", 2)[0]))
			assert.Equal(t, append([]any{"org-1", "", "", ""}, tt.wantArgs...), listArgs)
			assert.Equal(t, append([]any{"org-1", "", "", ""}, tt.wantArgs[:len(tt.wantArgs)-2]...), countArgs)
		})
	}
}

func TestRepository_List_RejectsUnknownGroupFilterBeforeQuery(t *testing.T) {
	repo := NewRepository(&shared.MockDBTX{})
	_, _, err := repo.List(context.Background(), domain.ListQuery{Filter: &domainquery.Expression{
		Operator: domainquery.Eq, Attribute: "name", Value: "engineering",
	}})
	require.Error(t, err)
}

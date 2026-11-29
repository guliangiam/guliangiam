package groups

import (
	"context"
	"database/sql/driver"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	domain "github.com/guliangiam/guliangiam/internal/domain/groups"
	domainquery "github.com/guliangiam/guliangiam/internal/domain/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepository_List_GroupFilterRunsBeforePaginationInListAndCount(t *testing.T) {
	tests := []struct {
		name       string
		expression *domainquery.Expression
		wantClause string
		filterArgs []driver.Value
	}{
		{
			name: "display name or member",
			expression: &domainquery.Expression{Operator: domainquery.Or,
				Left:  &domainquery.Expression{Operator: domainquery.Ew, Attribute: "displayname", Value: "Team"},
				Right: &domainquery.Expression{Operator: domainquery.Eq, Attribute: "members.value", Value: "user-1"}},
			wantClause: `AND ((display_name IS NOT NULL AND LOWER(display_name) LIKE LOWER(?) ESCAPE '!') OR EXISTS (SELECT 1 FROM JSON_TABLE(COALESCE(users, '[]'), '$[*]' COLUMNS (value TEXT PATH '$')) AS member WHERE (member.value IS NOT NULL AND LOWER(member.value) = LOWER(?))))`,
			filterArgs: []driver.Value{"%Team", "user-1"},
		},
		{
			name:       "member present",
			expression: &domainquery.Expression{Operator: domainquery.Pr, Attribute: "members.value"},
			wantClause: `AND (JSON_LENGTH(COALESCE(users, '[]')) > 0)`,
		},
		{
			name:       "not display name",
			expression: &domainquery.Expression{Operator: domainquery.Not, Left: &domainquery.Expression{Operator: domainquery.Co, Attribute: "displayname", Value: "Eng"}},
			wantClause: `AND NOT ((display_name IS NOT NULL AND LOWER(display_name) LIKE LOWER(?) ESCAPE '!'))`,
			filterArgs: []driver.Value{"%Eng%"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newMockDB(t)
			defer db.Close()
			baseArgs := []driver.Value{"org-1", "org-1", "", "", "", "", "", "", ""}
			countArgs := append(append([]driver.Value{}, baseArgs...), tt.filterArgs...)
			mock.ExpectQuery(regexp.QuoteMeta(tt.wantClause)).WithArgs(countArgs...).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))
			listArgs := append(append([]driver.Value{}, countArgs...), 2, 0)
			mock.ExpectQuery(regexp.QuoteMeta(tt.wantClause)).WithArgs(listArgs...).
				WillReturnRows(sqlmock.NewRows(groupCols()))

			_, total, err := NewRepository(db).List(context.Background(), domain.ListQuery{
				OrganizationID: "org-1", Page: 1, PageSize: 2, Filter: tt.expression,
			})
			require.NoError(t, err)
			assert.Equal(t, int64(1), total)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestRepository_List_SCIMOffsetOverridesPageOffset(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	baseArgs := []driver.Value{"org-1", "org-1", "", "", "", "", "", "", ""}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)")).WithArgs(baseArgs...).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(3)))
	mock.ExpectQuery(regexp.QuoteMeta("LIMIT ? OFFSET ?")).
		WithArgs(append(append([]driver.Value{}, baseArgs...), 2, 1)...).
		WillReturnRows(sqlmock.NewRows(groupCols()))

	_, total, err := NewRepository(db).List(context.Background(), domain.ListQuery{
		OrganizationID: "org-1", Page: 1, PageSize: 2, Offset: 1,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_List_RejectsUnknownGroupFilterBeforeQuery(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()
	_, _, err := NewRepository(db).List(context.Background(), domain.ListQuery{Filter: &domainquery.Expression{
		Operator: domainquery.Eq, Attribute: "name", Value: "engineering",
	}})
	require.Error(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

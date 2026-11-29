package users

import (
	"context"
	"database/sql/driver"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	domainquery "github.com/guliangiam/guliangiam/internal/domain/query"
	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepository_List_FilterRunsBeforePaginationInListAndCount(t *testing.T) {
	tests := []struct {
		name       string
		expression *domainquery.Expression
		wantClause string
		filterArgs []driver.Value
	}{
		{
			name: "or preserves right branch and not",
			expression: &domainquery.Expression{Operator: domainquery.Or,
				Left: &domainquery.Expression{Operator: domainquery.Eq, Attribute: "username", Value: "alice"},
				Right: &domainquery.Expression{Operator: domainquery.And,
					Left:  &domainquery.Expression{Operator: domainquery.Co, Attribute: "displayname", Value: "team"},
					Right: &domainquery.Expression{Operator: domainquery.Not, Left: &domainquery.Expression{Operator: domainquery.Eq, Attribute: "active", Value: "true"}},
				}},
			wantClause: `AND ((u.username IS NOT NULL AND LOWER(u.username) = LOWER(?)) OR ((p.display_name IS NOT NULL AND LOWER(p.display_name) LIKE LOWER(?) ESCAPE '!') AND NOT ((NOT u.is_forbidden) = ?)))`,
			filterArgs: []driver.Value{"alice", "%team%", true},
		},
		{
			name:       "starts with escaped literal wildcards",
			expression: &domainquery.Expression{Operator: domainquery.Sw, Attribute: "username", Value: `a_%!`},
			wantClause: `AND (u.username IS NOT NULL AND LOWER(u.username) LIKE LOWER(?) ESCAPE '!')`,
			filterArgs: []driver.Value{`a!_!%!!%`},
		},
		{
			name:       "present excludes null and empty",
			expression: &domainquery.Expression{Operator: domainquery.Pr, Attribute: "emails.value"},
			wantClause: `AND (p.email IS NOT NULL AND p.email <> '')`,
		},
		{
			name:       "not equal remains attribute scoped",
			expression: &domainquery.Expression{Operator: domainquery.Ne, Attribute: "externalid", Value: "ext-1"},
			wantClause: `AND (u.external_id IS NOT NULL AND LOWER(u.external_id) <> LOWER(?))`,
			filterArgs: []driver.Value{"ext-1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newMockDB(t)
			defer db.Close()
			baseArgs := []driver.Value{"org-1", "org-1", "", "", "", "", "", "", "", nil, nil}
			listArgs := append(append([]driver.Value{}, baseArgs...), tt.filterArgs...)
			listArgs = append(listArgs, 2, 1)
			mock.ExpectQuery(regexp.QuoteMeta(tt.wantClause)).WithArgs(listArgs...).
				WillReturnRows(sqlmock.NewRows(userCols))
			mock.ExpectQuery(regexp.QuoteMeta(tt.wantClause)).
				WithArgs(append(append([]driver.Value{}, baseArgs...), tt.filterArgs...)...).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))

			_, total, err := NewRepository(db).List(context.Background(), domain.ListQuery{
				OrganizationID: "org-1", Page: 1, PageSize: 2, Offset: 1, Filter: tt.expression,
			})
			require.NoError(t, err)
			assert.Equal(t, int64(1), total)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestRepository_List_RejectsUnknownFilterBeforeQuery(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()
	_, _, err := NewRepository(db).List(context.Background(), domain.ListQuery{Filter: &domainquery.Expression{
		Operator: domainquery.Eq, Attribute: "password", Value: "x",
	}})
	require.Error(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

package querykit

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestExprProjectionRendersControlledTemplates covers the DBP-11 projection
// templates: a COALESCE over a cast column and a plain qualified column.
func TestExprProjectionRendersControlledTemplates(t *testing.T) {
	query := Query{
		Table: MustTable("guliangiam", "users"),
		Alias: "u",
		Select: []SelectItem{
			MustRef("u", "id"),
			Text(MustRef("u", "created_ip")).Coalesce(EmptyString),
			Coalesce(Text(MustRef("u", "score")), Zero),
			Lower(MustRef("u", "username")),
			Coalesce(MustRef("u", "tag"), LitText("n/a")),
		},
		Filter: NewFilter().Eq("u.id", "id-1"),
	}
	sqlText, args, err := query.SelectSQL()
	require.NoError(t, err)
	require.Equal(t,
		"SELECT u.id, COALESCE(u.created_ip::text, ''), COALESCE(u.score::text, 0), lower(u.username), COALESCE(u.tag, 'n/a')"+
			" FROM guliangiam.users u WHERE u.id = $1",
		sqlText)
	require.Equal(t, []any{"id-1"}, args)
}

// TestExprLiteralsAreQuoted checks the only place a caller-provided string can
// reach the statement text: a literal, always quoted and escaped.
func TestExprLiteralsAreQuoted(t *testing.T) {
	require.Equal(t, "'it''s'", LitText("it's").selectSQL())
	require.Equal(t, "''", EmptyString.selectSQL())
	require.Equal(t, "0", Zero.selectSQL())
	require.Equal(t, "'{}'::text[]", EmptyTextArray.selectSQL())
	require.Equal(t, "'[]'::jsonb", EmptyJSONArray.selectSQL())
	require.Equal(t, "TRUE", LitBool(true).selectSQL())
	// A NUL byte cannot be stored by PostgreSQL, so the literal is rejected.
	require.True(t, LitText("a\x00b").itemIsZero())
}

// TestExprRejectsZeroParts stops a half-built projection from reaching the
// statement: a zero column in Coalesce yields a zero expression, which the
// query validation reports instead of silently rendering `COALESCE(, '')`.
func TestExprRejectsZeroParts(t *testing.T) {
	require.True(t, Text(Column{}).itemIsZero())
	require.True(t, Coalesce(Column{}, EmptyString).itemIsZero())
	require.True(t, Coalesce(EmptyString, Literal{}).itemIsZero())
	require.True(t, Ref("u;--", "id").IsZero())

	query := Query{
		Table:  MustTable("guliangiam", "users"),
		Select: []SelectItem{Text(Column{})},
	}
	require.Error(t, query.Validate())
}

// TestQueryJoinsRenderAndValidate covers the join clause: a LEFT JOIN with an
// alias and two equality terms, and the rejection of a join without a condition.
func TestQueryJoinsRenderAndValidate(t *testing.T) {
	query := Query{
		Table:  MustTable("guliangiam", "users"),
		Alias:  "u",
		Select: []SelectItem{MustRef("u", "id"), MustRef("st", "user_id")},
		Joins: []Join{{
			Left:  true,
			Table: MustTable("guliangiam", "user_signin_tracking"),
			Alias: "st",
			On:    []ColumnPair{Pair(MustRef("st", "user_id"), MustRef("u", "id"))},
		}},
		Filter: NewFilter().Eq("u.organization_id", "org-1"),
	}
	sqlText, args, err := query.SelectSQL()
	require.NoError(t, err)
	require.Equal(t,
		"SELECT u.id, st.user_id FROM guliangiam.users u LEFT JOIN guliangiam.user_signin_tracking st ON st.user_id = u.id"+
			" WHERE u.organization_id = $1",
		sqlText)
	require.Equal(t, []any{"org-1"}, args)

	countSQL, countArgs, err := query.CountSQL()
	require.NoError(t, err)
	require.Equal(t,
		"SELECT count(*) FROM guliangiam.users u LEFT JOIN guliangiam.user_signin_tracking st ON st.user_id = u.id"+
			" WHERE u.organization_id = $1",
		countSQL)
	require.Equal(t, []any{"org-1"}, countArgs)

	invalid := Query{
		Table:  MustTable("guliangiam", "users"),
		Select: []SelectItem{MustRef("u", "id")},
		Joins:  []Join{{Table: MustTable("guliangiam", "user_profiles"), Alias: "p"}},
	}
	require.Error(t, invalid.Validate())
}

// TestQueryRejectsColumnsAndSelectTogether keeps the two projection fields from
// drifting: a query declares its projection exactly one way.
func TestQueryRejectsColumnsAndSelectTogether(t *testing.T) {
	query := Query{
		Table:   MustTable("guliangiam", "users"),
		Columns: MustCols("id"),
		Select:  []SelectItem{Text(MustCol("id"))},
	}
	require.Error(t, query.Validate())

	query.Select = nil
	require.NoError(t, query.Validate())
}

// TestQueryWindowAndPageAreExclusive keeps two different paging contracts from
// being applied to one statement.
func TestQueryWindowAndPageAreExclusive(t *testing.T) {
	page := NewPage(1, 20)
	window := NewWindow().WithLimit(20)
	query := Query{
		Table:   MustTable("guliangiam", "users"),
		Columns: MustCols("id"),
		Page:    &page,
		Window:  &window,
	}
	require.Error(t, query.Validate())
}

package querykit

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestStmtOwnsOrdinals pins the property the type exists for: the ordinal in the
// text and the argument slice are produced by the same call, so a statement
// cannot bind $3 while passing two values.
func TestStmtOwnsOrdinals(t *testing.T) {
	stmt := NewStmt(Postgres)
	stmt.Write("SELECT id FROM t WHERE a = ").Bind("a")
	stmt.Write(" AND b = ").Bind("b")
	stmt.Write(" AND a = ").Ref(1)

	require.NoError(t, stmt.Err())
	sqlText, args := stmt.SQL()
	require.Equal(t, "SELECT id FROM t WHERE a = $1 AND b = $2 AND a = $1", sqlText)
	require.Equal(t, []any{"a", "b"}, args)
}

// TestStmtRejectsUnknownReference guards the other half: re-using an ordinal
// that was never bound must fail instead of emitting a placeholder the driver
// cannot resolve.
func TestStmtRejectsUnknownReference(t *testing.T) {
	stmt := NewStmt(Postgres)
	stmt.Write("WHERE a = ").Bind("a")
	stmt.Write(" AND b = ").Ref(2)

	require.Error(t, stmt.Err())
	sqlText, args := stmt.SQL()
	require.Empty(t, sqlText)
	require.Nil(t, args)
}

// TestStmtAtStartsAtCallerOrdinal covers the fragment case: a cursor page
// appended after the repository's own $1..$k prefix.
func TestStmtAtStartsAtCallerOrdinal(t *testing.T) {
	stmt := NewStmtAt(Postgres, 4)
	stmt.Write(" AND id > ").Bind("cursor")
	stmt.Write(" AND name = ").Bind("name")

	require.NoError(t, stmt.Err())
	sqlText, args := stmt.SQL()
	require.Equal(t, " AND id > $4 AND name = $5", sqlText)
	require.Equal(t, []any{"cursor", "name"}, args)
}

// TestStmtValidatesIdentifiers ensures the identifier slot cannot carry SQL.
func TestStmtValidatesIdentifiers(t *testing.T) {
	stmt := NewStmt(Postgres)
	stmt.Write("SELECT ").Ident("users; DROP TABLE users")

	require.Error(t, stmt.Err())
}

func TestStmtBindAsUsesCastAllowlist(t *testing.T) {
	stmt := NewStmt(Postgres)
	stmt.Write("WHERE id IN (").BindAs("id-1", "uuid").Write(")")

	require.NoError(t, stmt.Err())
	sqlText, args := stmt.SQL()
	require.Equal(t, "WHERE id IN ($1::uuid)", sqlText)
	require.Equal(t, []any{"id-1"}, args)

	rejected := NewStmt(Postgres)
	rejected.Write("WHERE id = ").BindAs("id-1", "uuid; DROP TABLE users")
	require.Error(t, rejected.Err())
}

// TestStmtMySQLUsesPositionalQuestionMarks pins the dialect independence: the
// same builder produces MySQL placeholders, and ordinal references are refused
// because MySQL cannot name a parameter.
func TestStmtMySQLUsesPositionalQuestionMarks(t *testing.T) {
	stmt := NewStmt(MySQL)
	stmt.Write("SELECT id FROM t WHERE a = ").Bind("a")
	stmt.Write(" AND b = ").BindAs("b", "uuid")

	require.NoError(t, stmt.Err())
	sqlText, args := stmt.SQL()
	require.Equal(t, "SELECT id FROM t WHERE a = ? AND b = ?", sqlText)
	require.Equal(t, []any{"a", "b"}, args)

	refused := NewStmt(MySQL)
	refused.Write("WHERE a = ").Bind("a").Write(" OR a = ").Ref(1)
	require.Error(t, refused.Err())
}

func TestInListRendersDialectPlaceholders(t *testing.T) {
	pgList, pgArgs, next, err := InList(Postgres, 2, []string{"a", "b"}, "uuid")
	require.NoError(t, err)
	require.Equal(t, "$2::uuid, $3::uuid", pgList)
	require.Equal(t, []any{"a", "b"}, pgArgs)
	require.Equal(t, 4, next)

	myList, myArgs, myNext, err := InList(MySQL, 2, []string{"a", "b"}, "")
	require.NoError(t, err)
	require.Equal(t, "?, ?", myList)
	require.Equal(t, []any{"a", "b"}, myArgs)
	require.Equal(t, 4, myNext)

	empty, emptyArgs, emptyNext, err := InList(Postgres, 1, []string(nil), "")
	require.NoError(t, err)
	require.Empty(t, empty)
	require.Nil(t, emptyArgs)
	require.Equal(t, 1, emptyNext)

	_, _, _, err = InList(Postgres, 1, []string{"a"}, "uuid) --")
	require.Error(t, err)
}

// TestFilterSQLWithMySQL keeps the predicate definition shared between both
// storage engines: the same Filter renders `?` for the mirror.
func TestFilterSQLWithMySQL(t *testing.T) {
	filter := NewFilter().Eq("organization_id", "org-1").In("status", "active", "disabled")

	sqlText, args, next := filter.SQLWith(MySQL, 1)
	require.Equal(t, "organization_id = ? AND status IN (?, ?)", sqlText)
	require.Equal(t, []any{"org-1", "active", "disabled"}, args)
	require.Equal(t, 4, next)
}

// TestWindowIsOptionalOnBothBounds covers the SCIM shape: no count means no
// LIMIT, and OFFSET 0 is still emitted when the caller sets an offset.
func TestWindowIsOptionalOnBothBounds(t *testing.T) {
	empty := NewWindow()
	clause, args, next := empty.SQL(3)
	require.Empty(t, clause)
	require.Nil(t, args)
	require.Equal(t, 3, next)

	limitOnly := NewWindow().WithLimit(10)
	clause, args, next = limitOnly.SQL(1)
	require.Equal(t, " LIMIT $1", clause)
	require.Equal(t, []any{10}, args)
	require.Equal(t, 2, next)

	both := NewWindow().WithLimit(10).WithOffset(0)
	clause, args, _ = both.SQL(1)
	require.Equal(t, " LIMIT $1 OFFSET $2", clause)
	require.Equal(t, []any{10, 0}, args)

	offsetOnly := NewWindow().WithOffset(40)
	clause, args, _ = offsetOnly.SQL(1)
	require.Equal(t, " OFFSET $1", clause)
	require.Equal(t, []any{40}, args)

	// A non-positive limit means "the caller did not ask for a page size".
	require.True(t, NewWindow().WithLimit(0).IsZero())
}

// TestColumnAllowsOneQualifier pins the widening that join predicates need and
// the limit of it: one qualifier, no punctuation.
func TestColumnAllowsOneQualifier(t *testing.T) {
	qualified, err := Col("u.username")
	require.NoError(t, err)
	require.Equal(t, "u.username", qualified.String())

	for _, unsafe := range []string{"u.username OR 1=1", "a.b.c", "u.", "U.name", "u.name;--"} {
		_, err := Col(unsafe)
		require.Error(t, err, unsafe)
	}
}

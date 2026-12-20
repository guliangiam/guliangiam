package querykit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func mustTable(t *testing.T, name string) querykit.Table {
	t.Helper()
	table, err := querykit.NewTable("guliangiam", name)
	require.NoError(t, err)
	return table
}

func TestQuerySelectAndCountShareTheSamePredicate(t *testing.T) {
	subject := "user-1"
	page := querykit.NewPage(2, 25)
	q := querykit.Query{
		Table:   mustTable(t, "metering_events"),
		Columns: querykit.MustCols("id", "organization_id", "subject"),
		Filter:  querykit.NewFilter().Eq("organization_id", "org-1").EqPtr("subject", &subject),
		OrderBy: "ORDER BY occurred_at DESC, id ASC",
		Page:    &page,
	}

	selectSQL, selectArgs, err := q.SelectSQL()
	require.NoError(t, err)
	require.Equal(t, "SELECT id, organization_id, subject FROM guliangiam.metering_events"+
		" WHERE organization_id = $1 AND subject = $2 ORDER BY occurred_at DESC, id ASC LIMIT $3 OFFSET $4", selectSQL)
	require.Equal(t, []any{"org-1", "user-1", 25, 25}, selectArgs)

	countSQL, countArgs, err := q.CountSQL()
	require.NoError(t, err)
	require.Equal(t, "SELECT count(*) FROM guliangiam.metering_events WHERE organization_id = $1 AND subject = $2", countSQL)
	require.Equal(t, selectArgs[:len(countArgs)], countArgs, "count args must be the select predicate args")
}

func TestQueryPageBoundsAreClamped(t *testing.T) {
	cases := []struct {
		page     int
		size     int
		wantSQL  string
		wantArgs []any
	}{
		{0, 0, " LIMIT $1 OFFSET $2", []any{20, 0}},
		{1, 5, " LIMIT $1 OFFSET $2", []any{5, 0}},
		{3, 999, " LIMIT $1 OFFSET $2", []any{100, 200}},
		{2, 20, " LIMIT $1 OFFSET $2", []any{20, 20}},
	}
	for _, tc := range cases {
		page := querykit.NewPage(tc.page, tc.size)
		clause, args, next := page.SQL(1)
		require.Equal(t, tc.wantSQL, clause)
		require.Equal(t, tc.wantArgs, args)
		require.Equal(t, 3, next)
	}
}

func TestQueryExplicitOffsetOverridesPageNumber(t *testing.T) {
	// SCIM startIndex 是 1-based 行偏移而非页号：显式偏移必须原样成为 OFFSET，
	// LIMIT 仍取 clamp 后的页大小；负数按 0 处理。
	cases := []struct {
		offset   int
		wantArgs []any
	}{
		{0, []any{20, 0}},
		{41, []any{20, 41}},
		{-5, []any{20, 0}},
	}
	for _, tc := range cases {
		page := querykit.NewPage(1, 20).WithOffset(tc.offset)
		clause, args, next := page.SQL(5)
		require.Equal(t, " LIMIT $5 OFFSET $6", clause)
		require.Equal(t, tc.wantArgs, args)
		require.Equal(t, 7, next)
	}
}

func TestQueryRejectsIncompleteOrUnsafeSpecs(t *testing.T) {
	table := mustTable(t, "users")
	columns := querykit.MustCols("id")

	_, _, err := querykit.Query{Table: table, Columns: columns, OrderBy: "ORDER BY id; DROP TABLE users"}.SelectSQL()
	require.Error(t, err, "order clause must be re-validated")

	_, _, err = querykit.Query{Table: table}.SelectSQL()
	require.Error(t, err, "explicit columns are required")

	_, _, err = querykit.Query{Columns: columns}.SelectSQL()
	require.Error(t, err, "table is required")

	_, _, err = querykit.Query{Table: table, Columns: columns, Filter: querykit.NewFilter().Eq("bad column", 1)}.SelectSQL()
	require.Error(t, err, "filter error must surface")
}

func TestListReturnsItemsAndTotal(t *testing.T) {
	db := &fakeDB{
		rows:     newMockRows([][]any{{"id-1"}, {"id-2"}}),
		countRow: newMockRow([]any{int64(7)}),
	}
	page := querykit.NewPage(1, 2)
	result, err := querykit.List(context.Background(), db, querykit.Query{
		Table:   mustTable(t, "users"),
		Columns: querykit.MustCols("id"),
		Page:    &page,
	}, func(rows pgx.Rows) (string, error) {
		var id string
		return id, rows.Scan(&id)
	})
	require.NoError(t, err)
	require.Equal(t, []string{"id-1", "id-2"}, result.Items)
	require.Equal(t, int64(7), result.Total)
	require.Equal(t, "SELECT id FROM guliangiam.users LIMIT $1 OFFSET $2", db.querySQL)
	require.Equal(t, "SELECT count(*) FROM guliangiam.users", db.countSQL)
}

func TestListPropagatesQueryCountAndRowsErrors(t *testing.T) {
	q := querykit.Query{Table: mustTable(t, "users"), Columns: querykit.MustCols("id")}
	scan := func(rows pgx.Rows) (string, error) {
		var id string
		return id, rows.Scan(&id)
	}

	_, err := querykit.List(context.Background(), &fakeDB{queryErr: errors.New("boom")}, q, scan)
	require.Error(t, err)

	_, err = querykit.List(context.Background(), &fakeDB{rows: newMockRows(nil), countErr: errors.New("boom")}, q, scan)
	require.Error(t, err)

	rowsWithErr := newMockRows(nil)
	rowsWithErr.err = errors.New("connection lost")
	_, err = querykit.List(context.Background(), &fakeDB{rows: rowsWithErr, countRow: newMockRow([]any{int64(0)})}, q, scan)
	require.ErrorContains(t, err, "connection lost", "a stream error must not look like a short result")
}

func TestGetMapsNoRowsToNotFound(t *testing.T) {
	q := querykit.Query{Table: mustTable(t, "users"), Columns: querykit.MustCols("id")}
	_, err := querykit.Get(context.Background(), &fakeDB{row: newMockRowErr(pgx.ErrNoRows)}, q, func(row pgx.Row) (string, error) {
		var id string
		return id, row.Scan(&id)
	})
	require.Error(t, err)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestMapReadErrorKeepsDriverConstraints(t *testing.T) {
	q := querykit.Query{Table: mustTable(t, "users"), Columns: querykit.MustCols("id")}
	unique := &pgconn.PgError{Code: "23505", ConstraintName: "uq_users_username"}
	_, err := querykit.Get(context.Background(), &fakeDB{row: newMockRowErr(unique)}, q, func(row pgx.Row) (string, error) {
		var id string
		return id, row.Scan(&id)
	})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeConflict, appErr.Code)
}

// ── test doubles ────────────────────────────────────────────────────────────

type fakeDB struct {
	querySQL string
	queryArg []any
	queryErr error

	countSQL string
	countArg []any
	countRow pgx.Row
	countErr error

	row pgx.Row

	rows pgx.Rows
}

func (f *fakeDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	f.querySQL, f.queryArg = sql, args
	if f.queryErr != nil {
		return nil, f.queryErr
	}
	if f.rows == nil {
		return newMockRows(nil), nil
	}
	return f.rows, nil
}

func (f *fakeDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if f.querySQL == "" {
		f.querySQL, f.queryArg = sql, args
		return f.row
	}
	f.countSQL, f.countArg = sql, args
	if f.countErr != nil {
		return newMockRowErr(f.countErr)
	}
	if f.countRow == nil {
		return newMockRow([]any{int64(0)})
	}
	return f.countRow
}

func (f *fakeDB) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

type mockRows struct {
	rows [][]any
	idx  int
	err  error
}

func newMockRows(rows [][]any) *mockRows { return &mockRows{rows: rows} }

func (r *mockRows) Close()                                       {}
func (r *mockRows) Err() error                                   { return r.err }
func (r *mockRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *mockRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *mockRows) TypeMap() *pgtype.Map                         { return nil }
func (r *mockRows) Values() ([]any, error)                       { return r.rows[r.idx-1], nil }
func (r *mockRows) RawValues() [][]byte                          { return nil }
func (r *mockRows) Conn() *pgx.Conn                              { return nil }

func (r *mockRows) Next() bool {
	if r.idx < len(r.rows) {
		r.idx++
		return true
	}
	return false
}

func (r *mockRows) Scan(dest ...any) error {
	if r.idx == 0 || r.idx > len(r.rows) {
		return errors.New("no row to scan")
	}
	row := r.rows[r.idx-1]
	for i, d := range dest {
		if i >= len(row) {
			return errors.New("not enough values")
		}
		if row[i] == nil {
			continue
		}
		switch v := row[i].(type) {
		case string:
			*d.(*string) = v
		case int64:
			*d.(*int64) = v
		}
	}
	return nil
}

type mockRow struct {
	values []any
	err    error
}

func newMockRow(values []any) *mockRow { return &mockRow{values: values} }
func newMockRowErr(err error) *mockRow { return &mockRow{err: err} }

func (r *mockRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) > len(r.values) {
		return errors.New("not enough values")
	}
	for i, d := range dest {
		switch v := r.values[i].(type) {
		case string:
			*d.(*string) = v
		case int64:
			*d.(*int64) = v
		}
	}
	return nil
}

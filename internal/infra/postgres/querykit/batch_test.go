package querykit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func bulkTable(t *testing.T) querykit.Table {
	t.Helper()
	return mustTable(t, "outbox")
}

func TestBulkInsertRendersMultiRowValues(t *testing.T) {
	spec := querykit.BulkSpec{
		Table:   bulkTable(t),
		Columns: querykit.MustCols("id", "payload", "attempts"),
	}
	db := &fakeExecer{tags: []pgconn.CommandTag{pgconn.NewCommandTag("INSERT 0 2")}}
	affected, err := querykit.BulkInsert(context.Background(), db, spec, [][]any{
		{"id-1", []byte("{}"), 0},
		{"id-2", []byte("{}"), 1},
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), affected)
	require.Len(t, db.sqls, 1)
	require.Equal(t,
		"INSERT INTO guliangiam.outbox (id, payload, attempts) VALUES ($1, $2, $3), ($4, $5, $6)",
		db.sqls[0])
	require.Equal(t, []any{"id-1", []byte("{}"), 0, "id-2", []byte("{}"), 1}, db.args[0])
}

func TestBulkInsertConflictStrategies(t *testing.T) {
	doNothing := querykit.BulkSpec{
		Table:           bulkTable(t),
		Columns:         querykit.MustCols("id", "payload"),
		Conflict:        querykit.ConflictDoNothing,
		ConflictColumns: querykit.MustCols("id"),
	}
	db := &fakeExecer{}
	_, err := querykit.BulkInsert(context.Background(), db, doNothing, [][]any{{"a", []byte("{}")}})
	require.NoError(t, err)
	require.Contains(t, db.sqls[0], "ON CONFLICT (id) DO NOTHING")

	doUpdate := querykit.BulkSpec{
		Table:           bulkTable(t),
		Columns:         querykit.MustCols("id", "payload"),
		Conflict:        querykit.ConflictDoUpdate,
		ConflictColumns: querykit.MustCols("id"),
		UpdateColumns:   querykit.MustCols("payload"),
	}
	db = &fakeExecer{}
	_, err = querykit.BulkInsert(context.Background(), db, doUpdate, [][]any{{"a", []byte("{}")}})
	require.NoError(t, err)
	require.Contains(t, db.sqls[0], "ON CONFLICT (id) DO UPDATE SET payload = EXCLUDED.payload")
}

func TestBulkInsertChunksRows(t *testing.T) {
	spec := querykit.BulkSpec{
		Table:     bulkTable(t),
		Columns:   querykit.MustCols("id"),
		ChunkSize: 2,
	}
	db := &fakeExecer{tags: []pgconn.CommandTag{
		pgconn.NewCommandTag("INSERT 0 2"),
		pgconn.NewCommandTag("INSERT 0 1"),
	}}
	affected, err := querykit.BulkInsert(context.Background(), db, spec,
		[][]any{{"a"}, {"b"}, {"c"}})
	require.NoError(t, err)
	require.Equal(t, int64(3), affected)
	require.Len(t, db.sqls, 2)
	require.Equal(t, "INSERT INTO guliangiam.outbox (id) VALUES ($1), ($2)", db.sqls[0])
	require.Equal(t, "INSERT INTO guliangiam.outbox (id) VALUES ($1)", db.sqls[1])
}

func TestBulkInsertValidatesRowsAndSpec(t *testing.T) {
	table := bulkTable(t)
	columns := querykit.MustCols("id", "payload")

	affected, err := querykit.BulkInsert(context.Background(), &fakeExecer{}, querykit.BulkSpec{
		Table: table, Columns: columns,
	}, nil)
	require.NoError(t, err)
	require.Zero(t, affected, "no rows is a no-op, not an error")

	_, err = querykit.BulkInsert(context.Background(), &fakeExecer{}, querykit.BulkSpec{
		Table: table, Columns: columns,
	}, [][]any{{"only-one-value"}})
	require.Error(t, err)

	_, err = querykit.BulkInsert(context.Background(), &fakeExecer{}, querykit.BulkSpec{
		Table:    table,
		Columns:  columns,
		Conflict: querykit.ConflictDoUpdate,
	}, [][]any{{"a", "b"}})
	require.Error(t, err, "upsert needs conflict and update columns")

	_, err = querykit.BulkInsert(context.Background(), &fakeExecer{}, querykit.BulkSpec{
		Table:           table,
		Columns:         columns,
		Conflict:        querykit.ConflictDoUpdate,
		ConflictColumns: querykit.MustCols("id"),
		UpdateColumns:   querykit.MustCols("not_inserted"),
	}, [][]any{{"a", "b"}})
	require.Error(t, err, "update column must be part of the insert list")
}

func TestBulkInsertMapsWriteErrors(t *testing.T) {
	spec := querykit.BulkSpec{Table: bulkTable(t), Columns: querykit.MustCols("id")}
	db := &fakeExecer{errs: []error{&pgconn.PgError{Code: "23505"}}}
	_, err := querykit.BulkInsert(context.Background(), db, spec, [][]any{{"a"}})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeConflict, appErr.Code)
}

func TestBulkInsertStopsAtFailedChunk(t *testing.T) {
	spec := querykit.BulkSpec{Table: bulkTable(t), Columns: querykit.MustCols("id"), ChunkSize: 1}
	db := &fakeExecer{
		tags: []pgconn.CommandTag{pgconn.NewCommandTag("INSERT 0 1"), pgconn.NewCommandTag("INSERT 0 1")},
		errs: []error{nil, errors.New("boom")},
	}
	affected, err := querykit.BulkInsert(context.Background(), db, spec, [][]any{{"a"}, {"b"}})
	require.Error(t, err)
	require.Equal(t, int64(1), affected)
	require.Len(t, db.sqls, 2)
}

// ── test double ─────────────────────────────────────────────────────────────

type fakeExecer struct {
	sqls []string
	args [][]any
	tags []pgconn.CommandTag
	errs []error
}

func (f *fakeExecer) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	index := len(f.sqls)
	f.sqls = append(f.sqls, sql)
	f.args = append(f.args, args)
	var tag pgconn.CommandTag
	if index < len(f.tags) {
		tag = f.tags[index]
	}
	if index < len(f.errs) && f.errs[index] != nil {
		return tag, f.errs[index]
	}
	return tag, nil
}

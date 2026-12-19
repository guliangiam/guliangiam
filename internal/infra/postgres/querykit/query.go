package querykit

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guliangiam/guliangiam/internal/infra/postgres/pgerror"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/sqlguard"
)

// Querier is the read surface a repository has: a pool, a transaction, or the
// test double both satisfy it structurally.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Execer is the write surface.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// DB is the full surface. shared.DBTX satisfies it.
type DB interface {
	Querier
	Execer
}

// Query describes one list read: explicit columns, one table, one predicate,
// optional order and optional page window.
//
// Columns is a required, explicit list: SELECT * is not expressible, so adding
// a column to a table cannot silently change a response contract.
type Query struct {
	Table   Table
	Columns []Column
	Filter  *Filter
	// OrderBy is either an Order().SQL() clause or a platform/sorting Resolve
	// result. It is re-validated here, so a caller that skipped the whitelist
	// still cannot inject SQL.
	OrderBy string
	// Page bounds the result. Nil means "no LIMIT": only for single-row reads
	// and internal scans, never for an HTTP list.
	Page *Page
}

// Validate checks the structural parts of the query.
func (q Query) Validate() error {
	if q.Table.IsZero() {
		return apperrors.NewInternal("querykit: table is required")
	}
	if len(q.Columns) == 0 {
		return apperrors.NewInternal("querykit: explicit columns are required")
	}
	if err := q.Filter.Err(); err != nil {
		return err
	}
	if q.OrderBy != "" {
		if err := sqlguard.ValidOrderByClause(q.OrderBy); err != nil {
			return apperrors.NewInternal("sql guard violation: " + err.Error())
		}
	}
	for _, col := range q.Columns {
		if col.IsZero() {
			return apperrors.NewInternal("querykit: zero column in select list")
		}
	}
	return nil
}

// SelectSQL renders the list statement and its bind values.
func (q Query) SelectSQL() (string, []any, error) {
	if err := q.Validate(); err != nil {
		return "", nil, err
	}
	var sb strings.Builder
	sb.WriteString("SELECT ")
	parts := make([]string, 0, len(q.Columns))
	for _, col := range q.Columns {
		parts = append(parts, col.String())
	}
	sb.WriteString(strings.Join(parts, ", "))
	sb.WriteString(" FROM ")
	sb.WriteString(q.Table.String())

	where, args, ordinal := q.Filter.SQL(1)
	if where != "" {
		sb.WriteString(" WHERE ")
		sb.WriteString(where)
	}
	if q.OrderBy != "" {
		sb.WriteString(" ")
		sb.WriteString(q.OrderBy)
	}
	if q.Page != nil {
		limit, pageArgs, _ := q.Page.SQL(ordinal)
		sb.WriteString(limit)
		args = append(args, pageArgs...)
	}
	return sb.String(), args, nil
}

// CountSQL renders the COUNT statement that matches SelectSQL's predicate. It is
// built from the same Filter value, so the two statements cannot drift.
func (q Query) CountSQL() (string, []any, error) {
	if err := q.Validate(); err != nil {
		return "", nil, err
	}
	var sb strings.Builder
	sb.WriteString("SELECT count(*) FROM ")
	sb.WriteString(q.Table.String())
	where, args, _ := q.Filter.SQL(1)
	if where != "" {
		sb.WriteString(" WHERE ")
		sb.WriteString(where)
	}
	return sb.String(), args, nil
}

// Result is one list read: the page and the total the page was cut from.
type Result[T any] struct {
	Items []T
	Total int64
}

// List executes the page and then the matching count.
//
// The rows.Err() check after the loop is what separates "the query returned N
// rows" from "the query failed after N rows"; without it a dropped connection
// mid-stream is reported as a successful, short result.
func List[T any](ctx context.Context, db Querier, q Query, scan func(pgx.Rows) (T, error)) (Result[T], error) {
	var zero Result[T]
	statement, args, err := q.SelectSQL()
	if err != nil {
		return zero, err
	}
	rows, err := db.Query(ctx, statement, args...)
	if err != nil {
		return zero, mapReadError(err, q.Table)
	}
	defer rows.Close()

	items := make([]T, 0)
	for rows.Next() {
		item, scanErr := scan(rows)
		if scanErr != nil {
			return zero, mapReadError(scanErr, q.Table)
		}
		items = append(items, item)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return zero, mapReadError(rowsErr, q.Table)
	}

	countStatement, countArgs, err := q.CountSQL()
	if err != nil {
		return zero, err
	}
	var total int64
	if err := db.QueryRow(ctx, countStatement, countArgs...).Scan(&total); err != nil {
		return zero, mapReadError(err, q.Table)
	}
	return Result[T]{Items: items, Total: total}, nil
}

// Get executes a single-row read. pgx.ErrNoRows becomes the platform NotFound,
// so the transport layer answers 404 without every repository repeating the
// translation.
func Get[T any](ctx context.Context, db Querier, q Query, scan func(pgx.Row) (T, error)) (T, error) {
	var zero T
	withoutPage := q
	withoutPage.Page = nil
	statement, args, err := withoutPage.SelectSQL()
	if err != nil {
		return zero, err
	}
	item, err := scan(db.QueryRow(ctx, statement, args...))
	if err != nil {
		if err == pgx.ErrNoRows {
			return zero, apperrors.NewNotFoundf("%s not found", q.Table.String())
		}
		return zero, mapReadError(err, q.Table)
	}
	return item, nil
}

// mapReadError turns a driver-level constraint/cast error into its platform
// counterpart and keeps everything else as an internal error with the table in
// the message.
func mapReadError(err error, table Table) error {
	if err == nil {
		return nil
	}
	var appErr *apperrors.Error
	if errors.As(err, &appErr) {
		return err
	}
	if mapped := pgerror.Map(err); mapped != err {
		return mapped
	}
	return apperrors.WrapInternalf(err, "query %s", table.String())
}

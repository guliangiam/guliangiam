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

// Query describes one list read: explicit projection, one table, optional
// joins, one predicate, optional order and optional page window.
//
// Columns is a required, explicit list: SELECT * is not expressible, so adding
// a column to a table cannot silently change a response contract.
type Query struct {
	Table Table
	// Alias is the optional table alias. It is required when a join condition
	// refers to this table by name.
	Alias string
	// Columns is the simple projection: bare validated columns.
	Columns []Column
	// Select is the projection when it contains a controlled expression or a
	// qualified column. Exactly one of Columns and Select must be set; Select
	// keeps the DBP-11 read models (COALESCE/CAST projection) expressible
	// without falling back to a hand-written statement.
	Select []SelectItem
	// Joins are the validated join clauses, rendered in order.
	Joins []Join
	// Filter is the WHERE predicate. The same value is compiled into the SELECT
	// and the COUNT, so the total always describes the returned page.
	Filter *Filter
	// OrderBy is either an Order().SQL() clause or a platform/sorting Resolve
	// result. It is re-validated here, so a caller that skipped the whitelist
	// still cannot inject SQL.
	OrderBy string
	// Page bounds the result. Nil means "no LIMIT": only for single-row reads
	// and internal scans, never for an HTTP list.
	Page *Page
	// Window bounds the result for paging dialects whose bounds are optional
	// (SCIM count/startIndex). Page and Window are mutually exclusive.
	Window *Window
	// Formatter selects the placeholder dialect. Nil means PostgreSQL, which is
	// what every repository in internal/infra/postgres uses; the MySQL mirror
	// adapter sets MySQL so one statement model serves both storage engines.
	Formatter Formatter
}

// formatter returns the dialect to render with.
func (q Query) formatter() Formatter {
	if q.Formatter == nil {
		return Postgres
	}
	return q.Formatter
}

// Validate checks the structural parts of the query.
func (q Query) Validate() error {
	if q.Table.IsZero() {
		return apperrors.NewInternal("querykit: table is required")
	}
	if q.Alias != "" && !identPattern.MatchString(q.Alias) {
		return apperrors.NewInvalidArgumentf("unsafe SQL alias: %q", q.Alias)
	}
	if len(q.Columns) == 0 && len(q.Select) == 0 {
		return apperrors.NewInternal("querykit: explicit columns are required")
	}
	if len(q.Columns) > 0 && len(q.Select) > 0 {
		return apperrors.NewInternal("querykit: Columns and Select are mutually exclusive")
	}
	if q.Page != nil && q.Window != nil {
		return apperrors.NewInternal("querykit: Page and Window are mutually exclusive")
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
	for _, item := range q.Select {
		if item == nil || item.itemIsZero() {
			return apperrors.NewInternal("querykit: zero expression in select list")
		}
	}
	for _, join := range q.Joins {
		if _, err := join.render(); err != nil {
			return err
		}
	}
	return nil
}

// fromSQL renders FROM plus the join clauses. Both statements are built from it,
// so the COUNT cannot count a different row set than the SELECT returned.
func (q Query) fromSQL() (string, error) {
	var sb strings.Builder
	sb.WriteString(" FROM ")
	sb.WriteString(q.Table.String())
	if q.Alias != "" {
		sb.WriteString(" ")
		sb.WriteString(q.Alias)
	}
	for _, join := range q.Joins {
		clause, err := join.render()
		if err != nil {
			return "", err
		}
		sb.WriteString(clause)
	}
	return sb.String(), nil
}

// projectionSQL renders the select list.
func (q Query) projectionSQL() string {
	if len(q.Select) > 0 {
		parts := make([]string, 0, len(q.Select))
		for _, item := range q.Select {
			parts = append(parts, item.selectSQL())
		}
		return strings.Join(parts, ", ")
	}
	parts := make([]string, 0, len(q.Columns))
	for _, col := range q.Columns {
		parts = append(parts, col.String())
	}
	return strings.Join(parts, ", ")
}

// SelectSQL renders the list statement and its bind values.
func (q Query) SelectSQL() (string, []any, error) {
	if err := q.Validate(); err != nil {
		return "", nil, err
	}
	from, err := q.fromSQL()
	if err != nil {
		return "", nil, err
	}
	var sb strings.Builder
	sb.WriteString("SELECT ")
	sb.WriteString(q.projectionSQL())
	sb.WriteString(from)

	where, args, ordinal := q.Filter.SQLWith(q.formatter(), 1)
	if where != "" {
		sb.WriteString(" WHERE ")
		sb.WriteString(where)
	}
	if q.OrderBy != "" {
		sb.WriteString(" ")
		sb.WriteString(q.OrderBy)
	}
	if q.Page != nil {
		limit, pageArgs, _ := q.Page.SQLWith(q.formatter(), ordinal)
		sb.WriteString(limit)
		args = append(args, pageArgs...)
	}
	if q.Window != nil {
		window, windowArgs, _ := q.Window.SQLWith(q.formatter(), ordinal)
		sb.WriteString(window)
		args = append(args, windowArgs...)
	}
	return sb.String(), args, nil
}

// CountSQL renders the COUNT statement that matches SelectSQL's predicate. It is
// built from the same Filter value, so the two statements cannot drift.
func (q Query) CountSQL() (string, []any, error) {
	if err := q.Validate(); err != nil {
		return "", nil, err
	}
	from, err := q.fromSQL()
	if err != nil {
		return "", nil, err
	}
	var sb strings.Builder
	sb.WriteString("SELECT count(*)")
	sb.WriteString(from)
	where, args, _ := q.Filter.SQLWith(q.formatter(), 1)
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
	withoutPage.Window = nil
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

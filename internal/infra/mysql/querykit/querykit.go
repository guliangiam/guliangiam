// Package querykit is the MySQL execution adapter for the shared statement model
// (ADR-023: one persistence contract, two storage engines).
//
// The model — Filter, Query, Page, Window, Stmt — lives in
// internal/infra/postgres/querykit and is dialect-neutral; only the placeholder
// spelling and the driver differ. This package supplies both for the MySQL
// mirror: it renders with querykit.MySQL (`?` placeholders, LIKE instead of
// ILIKE, backtick-quoted native tables) and executes against database/sql.
//
// Why this exists: the mirror repositories had to hand-assemble list statements
// (`"SELECT " + cols + baseWhere + " ORDER BY ... LIMIT ? OFFSET ?"`) and repeat
// every placeholder sentinel (`(? = ” OR category = ?)`) in the argument slice.
// Both halves are exactly the code that drifts, and the mirror drifted before
// (the regions IN-list fix in the SQL injection registry). A mirror repository
// now declares one Query and gets the SELECT and the COUNT from the same value.
package querykit

import (
	"context"
	"database/sql"
	"errors"

	statement "github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// 模型类型直接别名自共享 querykit：镜像仓储只 import 本包，就能同时拿到
// 语句模型与 MySQL 执行器，避免两套定义漂移。
type (
	// Filter is the validated predicate builder.
	Filter = statement.Filter
	// Query is one list read.
	Query = statement.Query
	// Page is a clamped LIMIT/OFFSET window.
	Page = statement.Page
	// Window is a LIMIT/OFFSET window with optional bounds.
	Window = statement.Window
	// Table is a validated table reference.
	Table = statement.Table
	// Column is a validated column reference.
	Column = statement.Column
	// SelectItem is one projection entry.
	SelectItem = statement.SelectItem
	// Literal is a constant projection literal.
	Literal = statement.Literal
	// Expr is a controlled projection expression.
	Expr = statement.Expr
	// Result is a page plus its total.
	Result[T any] = statement.Result[T]
)

var (
	// NewFilter returns an empty predicate.
	NewFilter = statement.NewFilter
	// NewPage clamps a page/pageSize pair.
	NewPage = statement.NewPage
	// NewWindow returns an empty window.
	NewWindow = statement.NewWindow
	// MustCols validates package-level column constants.
	MustCols = statement.MustCols
	// MustCol validate a package-level column constant.
	MustCol = statement.MustCol
	// Col validates a column reference.
	Col = statement.Col
	// NewStmt returns a statement builder for the given dialect.
	NewStmt = statement.NewStmt
	// NewStmtAt returns a statement builder starting at a caller-owned ordinal.
	NewStmtAt = statement.NewStmtAt
	// NativeTable validates a dialect-native (unqualified) table name.
	NativeTable = statement.NativeTable
	// MustNativeTable is NativeTable for package-level constants.
	MustNativeTable = statement.MustNativeTable
	// Coalesce renders COALESCE(item, literal).
	Coalesce = statement.Coalesce
	// Text renders `column::text`-equivalent normalisation; MySQL relies on the
	// column type instead of a cast, so it renders the bare column.
	Text = statement.Text
	// EmptyString is the empty-string literal.
	EmptyString = statement.EmptyString
	// Zero is the numeric zero literal.
	Zero = statement.Zero
	// MySQL is the dialect formatter used by this adapter.
	MySQL = statement.MySQL
	// Postgres is re-exported for tests that compare dialects.
	Postgres = statement.Postgres
)

// InList renders an IN list of bound parameters for the MySQL dialect.
func InList[T any](startOrdinal int, values []T, cast string) (string, []any, int, error) {
	return statement.InList(MySQL, startOrdinal, values, cast)
}

// Querier is the read surface the mirror repositories have: *sql.DB or *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Prepared is one rendered statement for the MySQL driver.
type Prepared struct {
	Statement string
	Args      []any
}

// Render renders q for MySQL: the SELECT list statement, or the matching COUNT.
func Render(q statement.Query) (selectStmt, countStmt Prepared, err error) {
	q.Formatter = statement.MySQL
	selectSQL, selectArgs, err := q.SelectSQL()
	if err != nil {
		return Prepared{}, Prepared{}, err
	}
	countSQL, countArgs, err := q.CountSQL()
	if err != nil {
		return Prepared{}, Prepared{}, err
	}
	return Prepared{Statement: selectSQL, Args: selectArgs},
		Prepared{Statement: countSQL, Args: countArgs}, nil
}

// List executes the page and then the matching count.
func List[T any](ctx context.Context, db Querier, q statement.Query, scan func(*sql.Rows) (T, error)) (statement.Result[T], error) {
	var zero statement.Result[T]
	selectStmt, countStmt, err := Render(q)
	if err != nil {
		return zero, err
	}

	rows, err := db.QueryContext(ctx, selectStmt.Statement, selectStmt.Args...)
	if err != nil {
		return zero, apperrors.WrapInternalf(err, "query %s", q.Table.String())
	}
	defer rows.Close()

	items := make([]T, 0)
	for rows.Next() {
		item, scanErr := scan(rows)
		if scanErr != nil {
			return zero, apperrors.WrapInternalf(scanErr, "scan %s", q.Table.String())
		}
		items = append(items, item)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return zero, apperrors.WrapInternalf(rowsErr, "iterate %s", q.Table.String())
	}

	var total int64
	if err := db.QueryRowContext(ctx, countStmt.Statement, countStmt.Args...).Scan(&total); err != nil {
		return zero, apperrors.WrapInternalf(err, "count %s", q.Table.String())
	}
	return statement.Result[T]{Items: items, Total: total}, nil
}

// Get executes a single-row read and maps sql.ErrNoRows to the platform NotFound,
// so the mirror answers the same 404 the PostgreSQL path does.
func Get[T any](ctx context.Context, db Querier, q statement.Query, scan func(*sql.Row) (T, error)) (T, error) {
	var zero T
	q.Formatter = statement.MySQL
	q.Page = nil
	q.Window = nil
	statementSQL, args, err := q.SelectSQL()
	if err != nil {
		return zero, err
	}
	item, err := scan(db.QueryRowContext(ctx, statementSQL, args...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return zero, apperrors.NewNotFoundf("%s not found", q.Table.String())
		}
		return zero, apperrors.WrapInternalf(err, "query %s", q.Table.String())
	}
	return item, nil
}

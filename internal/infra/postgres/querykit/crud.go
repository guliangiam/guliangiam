package querykit

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guliangiam/guliangiam/internal/infra/postgres/pgerror"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// Assignment is one SET term of an UPDATE.
type Assignment struct {
	column Column
	value  any
}

// Assignments accumulates validated SET terms.
type Assignments struct {
	items []Assignment
	err   error
}

// NewAssignments returns an empty SET list.
func NewAssignments() *Assignments { return &Assignments{} }

// Set appends `column = $n`. The value is always a bind parameter.
func (a *Assignments) Set(column string, value any) *Assignments {
	if a == nil || a.err != nil {
		return a
	}
	col, err := Col(column)
	if err != nil {
		a.err = err
		return a
	}
	a.items = append(a.items, Assignment{column: col, value: value})
	return a
}

// Err returns the first construction error.
func (a *Assignments) Err() error {
	if a == nil {
		return nil
	}
	return a.err
}

// Len returns the number of SET terms.
func (a *Assignments) Len() int {
	if a == nil {
		return 0
	}
	return len(a.items)
}

// SQL renders the SET list using placeholders that start at startOrdinal.
func (a *Assignments) SQL(startOrdinal int) (string, []any, int) {
	if a == nil || len(a.items) == 0 {
		return "", nil, startOrdinal
	}
	parts := make([]string, 0, len(a.items))
	args := make([]any, 0, len(a.items))
	ordinal := startOrdinal
	for _, item := range a.items {
		parts = append(parts, item.column.String()+" = "+placeholder(ordinal))
		args = append(args, item.value)
		ordinal++
	}
	return strings.Join(parts, ", "), args, ordinal
}

// Insert writes one row with an explicit column list.
func Insert(ctx context.Context, db Execer, table Table, columns []Column, values []any) (pgconn.CommandTag, error) {
	if table.IsZero() {
		return pgconn.CommandTag{}, apperrors.NewInternal("querykit: table is required")
	}
	if len(columns) == 0 || len(columns) != len(values) {
		return pgconn.CommandTag{}, apperrors.NewInternal("querykit: insert columns and values must be non-empty and equal in length")
	}
	names := make([]string, 0, len(columns))
	placeholders := make([]string, 0, len(columns))
	for i, col := range columns {
		if col.IsZero() {
			return pgconn.CommandTag{}, apperrors.NewInternal("querykit: zero column in insert list")
		}
		names = append(names, col.String())
		placeholders = append(placeholders, placeholder(i+1))
	}
	statement := "INSERT INTO " + table.String() + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(placeholders, ", ") + ")"
	tag, err := db.Exec(ctx, statement, values...)
	if err != nil {
		return tag, mapWriteError(err, table)
	}
	return tag, nil
}

// Update writes the SET list to every row the predicate matches and returns the
// affected row count.
//
// An empty predicate is refused: an UPDATE without WHERE is a full-table write,
// which is never what a repository means to do.
func Update(ctx context.Context, db Execer, table Table, sets *Assignments, where *Filter) (int64, error) {
	statement, args, err := updateStatement(table, sets, where)
	if err != nil {
		return 0, err
	}
	tag, err := db.Exec(ctx, statement, args...)
	if err != nil {
		return 0, mapWriteError(err, table)
	}
	return tag.RowsAffected(), nil
}

// Delete removes every row the predicate matches and returns the affected row
// count. An empty predicate is refused for the same reason as Update.
func Delete(ctx context.Context, db Execer, table Table, where *Filter) (int64, error) {
	statement, args, err := deleteStatement(table, where)
	if err != nil {
		return 0, err
	}
	tag, err := db.Exec(ctx, statement, args...)
	if err != nil {
		return 0, mapWriteError(err, table)
	}
	return tag.RowsAffected(), nil
}

func updateStatement(table Table, sets *Assignments, where *Filter) (string, []any, error) {
	if table.IsZero() {
		return "", nil, apperrors.NewInternal("querykit: table is required")
	}
	if sets == nil || sets.Len() == 0 {
		return "", nil, apperrors.NewInternal("querykit: update requires at least one assignment")
	}
	if err := sets.Err(); err != nil {
		return "", nil, err
	}
	if where == nil || where.Len() == 0 {
		return "", nil, apperrors.NewInternal("querykit: update requires a non-empty predicate")
	}
	if err := where.Err(); err != nil {
		return "", nil, err
	}
	setClause, args, ordinal := sets.SQL(1)
	whereClause, whereArgs, _ := where.SQL(ordinal)
	var sb strings.Builder
	sb.WriteString("UPDATE ")
	sb.WriteString(table.String())
	sb.WriteString(" SET ")
	sb.WriteString(setClause)
	sb.WriteString(" WHERE ")
	sb.WriteString(whereClause)
	return sb.String(), append(args, whereArgs...), nil
}

func deleteStatement(table Table, where *Filter) (string, []any, error) {
	if table.IsZero() {
		return "", nil, apperrors.NewInternal("querykit: table is required")
	}
	if where == nil || where.Len() == 0 {
		return "", nil, apperrors.NewInternal("querykit: delete requires a non-empty predicate")
	}
	if err := where.Err(); err != nil {
		return "", nil, err
	}
	whereClause, args, _ := where.SQL(1)
	var sb strings.Builder
	sb.WriteString("DELETE FROM ")
	sb.WriteString(table.String())
	sb.WriteString(" WHERE ")
	sb.WriteString(whereClause)
	return sb.String(), args, nil
}

// mapWriteError maps a driver constraint error onto its platform counterpart so
// a unique/foreign-key/check violation answers 409/422 instead of 500.
func mapWriteError(err error, table Table) error {
	if err == nil {
		return nil
	}
	if mapped := pgerror.Map(err); mapped != err {
		return mapped
	}
	return apperrors.WrapInternalf(err, "write %s", table.String())
}

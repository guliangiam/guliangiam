package querykit

import (
	"context"
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// DefaultChunkSize is the row count per INSERT statement. 500 keeps the bind
// parameter count under PostgreSQL's 65535 limit for the widest rows this
// schema writes while still amortising round trips.
const DefaultChunkSize = 500

// Conflict selects the ON CONFLICT strategy of a bulk insert.
type Conflict int

const (
	// ConflictNone fails on a duplicate key, like a plain INSERT.
	ConflictNone Conflict = iota
	// ConflictDoNothing skips a row whose key already exists.
	ConflictDoNothing
	// ConflictDoUpdate updates the listed columns from EXCLUDED.
	ConflictDoUpdate
)

// BulkSpec describes one multi-row INSERT.
type BulkSpec struct {
	Table   Table
	Columns []Column
	// Conflict is the duplicate-key strategy. ConflictDoUpdate requires both
	// ConflictColumns and UpdateColumns.
	Conflict Conflict
	// ConflictColumns is the conflict target. It is required for DoUpdate and
	// optional for DoNothing (omitted means "any constraint").
	ConflictColumns []Column
	// UpdateColumns are the columns rewritten from EXCLUDED on conflict.
	UpdateColumns []Column
	// ChunkSize overrides DefaultChunkSize when positive.
	ChunkSize int
}

// Validate checks the structural parts of the spec.
func (s BulkSpec) Validate() error {
	if s.Table.IsZero() {
		return apperrors.NewInternal("querykit: bulk insert table is required")
	}
	if len(s.Columns) == 0 {
		return apperrors.NewInternal("querykit: bulk insert columns are required")
	}
	for _, col := range s.Columns {
		if col.IsZero() {
			return apperrors.NewInternal("querykit: zero column in bulk insert list")
		}
	}
	switch s.Conflict {
	case ConflictNone, ConflictDoNothing:
	case ConflictDoUpdate:
		if len(s.ConflictColumns) == 0 || len(s.UpdateColumns) == 0 {
			return apperrors.NewInternal("querykit: bulk upsert requires conflict and update columns")
		}
		for _, col := range s.UpdateColumns {
			if !s.hasColumn(col) {
				return apperrors.NewInternal("querykit: bulk upsert update column must appear in the insert list")
			}
		}
	default:
		return apperrors.NewInternal("querykit: unknown bulk conflict strategy")
	}
	return nil
}

func (s BulkSpec) hasColumn(target Column) bool {
	for _, col := range s.Columns {
		if col == target {
			return true
		}
	}
	return false
}

// chunkSize returns the effective chunk size.
func (s BulkSpec) chunkSize() int {
	if s.ChunkSize > 0 {
		return s.ChunkSize
	}
	return DefaultChunkSize
}

// statement renders one INSERT for rowCount rows, binding $1.. in column order.
func (s BulkSpec) statement(rowCount int) (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}
	if rowCount <= 0 {
		return "", apperrors.NewInternal("querykit: bulk insert row count must be positive")
	}
	names := make([]string, 0, len(s.Columns))
	for _, col := range s.Columns {
		names = append(names, col.String())
	}
	var sb strings.Builder
	sb.WriteString("INSERT INTO ")
	sb.WriteString(s.Table.String())
	sb.WriteString(" (")
	sb.WriteString(strings.Join(names, ", "))
	sb.WriteString(") VALUES ")
	ordinal := 1
	for row := 0; row < rowCount; row++ {
		if row > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString("(")
		for col := 0; col < len(s.Columns); col++ {
			if col > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(placeholder(ordinal))
			ordinal++
		}
		sb.WriteString(")")
	}
	switch s.Conflict {
	case ConflictDoNothing:
		sb.WriteString(" ON CONFLICT")
		if len(s.ConflictColumns) > 0 {
			sb.WriteString(" (")
			sb.WriteString(columnList(s.ConflictColumns))
			sb.WriteString(")")
		}
		sb.WriteString(" DO NOTHING")
	case ConflictDoUpdate:
		sb.WriteString(" ON CONFLICT (")
		sb.WriteString(columnList(s.ConflictColumns))
		sb.WriteString(") DO UPDATE SET ")
		assignments := make([]string, 0, len(s.UpdateColumns))
		for _, col := range s.UpdateColumns {
			assignments = append(assignments, col.String()+" = EXCLUDED."+col.String())
		}
		sb.WriteString(strings.Join(assignments, ", "))
	}
	return sb.String(), nil
}

func columnList(columns []Column) string {
	names := make([]string, 0, len(columns))
	for _, col := range columns {
		names = append(names, col.String())
	}
	return strings.Join(names, ", ")
}

// BulkInsert writes rows in chunks and returns the total affected row count.
//
// Every value is a bind parameter. The statement text contains identifiers from
// validated Columns only, so neither a row value nor a column name can carry
// SQL.
func BulkInsert(ctx context.Context, db Execer, spec BulkSpec, rows [][]any) (int64, error) {
	if err := spec.Validate(); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	width := len(spec.Columns)
	chunk := spec.chunkSize()
	var affected int64
	for offset := 0; offset < len(rows); offset += chunk {
		end := offset + chunk
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[offset:end]
		args := make([]any, 0, len(batch)*width)
		for i, row := range batch {
			if len(row) != width {
				return affected, apperrors.NewInternalf(
					"querykit: bulk insert row %d has %d values, want %d", offset+i, len(row), width)
			}
			args = append(args, row...)
		}
		statement, err := spec.statement(len(batch))
		if err != nil {
			return affected, err
		}
		tag, execErr := db.Exec(ctx, statement, args...)
		if execErr != nil {
			return affected, mapWriteError(execErr, spec.Table)
		}
		affected += tag.RowsAffected()
	}
	return affected, nil
}

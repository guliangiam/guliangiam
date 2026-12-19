// Package querykit is the single assembly point for list/count SELECT statements
// in the PostgreSQL repositories (DES-011 §2).
//
// The problem it removes: a list endpoint used to build its WHERE predicate once
// for the SELECT and again, by copy-paste, for the COUNT. The two drifted — one
// copy compared a uuid column against text, another forgot a filter — so the
// reported total did not describe the returned page. Here the predicate is a
// value compiled once and used by both statements.
//
// Rules this package enforces so a caller cannot bypass them:
//
//   - identifiers (table, column) are validated values (`Table`, `Column`), not
//     raw strings; a caller cannot interpolate a client-supplied column name.
//   - values always travel as bind parameters; no API accepts a value to inline.
//   - ORDER BY is either a validated `Order` or a clause checked by
//     platform/sqlguard before it reaches the statement text.
//   - LIMIT/OFFSET come from platform/pagination, so the repository-side clamp
//     cannot diverge from the HTTP middleware's bounds.
//
// Scope: PostgreSQL fragments only. The MySQL repositories keep their own SQL
// through internal/infra/dialect (ADR-023); the two paths do not share strings.
package querykit

import (
	"regexp"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// identPattern is the allowlist for every identifier this package interpolates.
// It is deliberately narrower than PostgreSQL's identifier syntax: no quoting,
// no uppercase, no schema-qualified dots in a single identifier. Anything wider
// would let a value carry SQL through the identifier slot.
var identPattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// qualifiedIdentPattern is a column reference that may carry one qualifier
// (`u.username`, `g.action`). List projections and join predicates need it; the
// qualifier is still restricted to the same single-identifier alphabet, so a
// reference cannot span schemas or carry punctuation.
var qualifiedIdentPattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}(\.[a-z_][a-z0-9_]{0,62})?$`)

// dynamicIdentPattern is the allowlist for the external-database syncer, whose
// table and column names come from connector configuration instead of the
// product schema. It keeps the historical syncer rule (letters, digits,
// underscores and dots) but bounds the length and rejects anything that could
// terminate a statement.
var dynamicIdentPattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_.]{0,127}$`)

// Ident validates a dynamic, possibly schema-qualified identifier.
//
// It exists for the few call sites that cannot use Table/Column because the
// object name is configuration (internal/infra/syncer). Product repositories
// must use Table and Col instead: this function is deliberately not part of the
// normal assembly path.
func Ident(raw string) (string, error) {
	if !dynamicIdentPattern.MatchString(raw) {
		return "", apperrors.NewInvalidArgumentf("unsafe SQL identifier: %q", raw)
	}
	return raw, nil
}

// Column is a validated SQL column identifier.
//
// It has no exported construction path other than Col/MustCol, so a repository
// cannot build one from request data without going through validation.
type Column struct {
	name string
}

// Col validates name and returns it as a Column. One optional table qualifier is
// accepted (`u.username`); everything else has to be a single identifier.
func Col(name string) (Column, error) {
	if !qualifiedIdentPattern.MatchString(name) {
		return Column{}, apperrors.NewInvalidArgumentf("unsafe SQL column identifier: %q", name)
	}
	return Column{name: name}, nil
}

// MustCol is Col for package-level constants, where an invalid name is a
// programming error rather than a request error. It panics at init time.
func MustCol(name string) Column {
	col, err := Col(name)
	if err != nil {
		panic(err)
	}
	return col
}

// String returns the validated identifier.
func (c Column) String() string { return c.name }

// IsZero reports whether the Column was never initialised.
func (c Column) IsZero() bool { return c.name == "" }

// Table is a validated, schema-qualified table reference (e.g. guliangiam.users).
type Table struct {
	qualified string
}

// Schema is the only schema a repository reads or writes. Keeping it a
// constant means a typo cannot silently target another schema on the search
// path.
const Schema = "guliangiam"

// NewTable validates both parts and returns the schema-qualified table.
func NewTable(schema, name string) (Table, error) {
	if schema != Schema {
		return Table{}, apperrors.NewInvalidArgumentf("unsupported SQL schema: %q", schema)
	}
	if !identPattern.MatchString(name) {
		return Table{}, apperrors.NewInvalidArgumentf("unsafe SQL table identifier: %q", name)
	}
	return Table{qualified: schema + "." + name}, nil
}

// MustTable is NewTable for package-level constants.
func MustTable(schema, name string) Table {
	table, err := NewTable(schema, name)
	if err != nil {
		panic(err)
	}
	return table
}

// nativeTablePattern is a dialect-native table reference: an unqualified name,
// optionally backtick-quoted (the MySQL mirror's convention, see its btXXX
// constants). No schema qualifier, no whitespace, no punctuation.
var nativeTablePattern = regexp.MustCompile("^`?[a-z_][a-z0-9_]{0,62}`?$")

// NativeTable returns a table reference in the dialect's own spelling.
//
// It exists for the MySQL mirror repositories (ADR-023), whose tables are
// unqualified and backtick-quoted: the statement model is shared, but the object
// name cannot be the PostgreSQL schema-qualified form. Only the name is
// accepted here — no schema, no alias, no join.
func NativeTable(raw string) (Table, error) {
	if !nativeTablePattern.MatchString(raw) {
		return Table{}, apperrors.NewInvalidArgumentf("unsafe SQL table identifier: %q", raw)
	}
	return Table{qualified: raw}, nil
}

// MustNativeTable is NativeTable for package-level constants.
func MustNativeTable(raw string) Table {
	table, err := NativeTable(raw)
	if err != nil {
		panic(err)
	}
	return table
}

// String returns the validated schema-qualified table name.
func (t Table) String() string { return t.qualified }

// IsZero reports whether the Table was never initialised.
func (t Table) IsZero() bool { return t.qualified == "" }

// Cols validates a list of column names.
func Cols(names ...string) ([]Column, error) {
	columns := make([]Column, 0, len(names))
	for _, name := range names {
		col, err := Col(name)
		if err != nil {
			return nil, err
		}
		columns = append(columns, col)
	}
	return columns, nil
}

// MustCols is Cols for package-level constants.
func MustCols(names ...string) []Column {
	columns, err := Cols(names...)
	if err != nil {
		panic(err)
	}
	return columns
}

package querykit

import (
	"regexp"
	"strconv"
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// castTypePattern is the allowlist of SQL types a bind parameter may be cast to.
// It is a closed set: the cast is SQL syntax, and the set of types this schema
// actually needs is small.
var castTypePattern = regexp.MustCompile(`^(uuid|text|jsonb|timestamptz|date|numeric|bigint|boolean|text\[\])$`)

// Formatter renders one bind parameter reference for a database dialect.
//
// The statement model in this package (Filter, Query, Page, Stmt) is
// dialect-neutral; only the placeholder spelling differs. PostgreSQL numbers
// its parameters, MySQL uses a bare `?` and relies on position, so the ordinal
// is part of the contract rather than an implementation detail: a `Stmt` passes
// the same value twice as two parameters on MySQL and as two references on
// PostgreSQL.
type Formatter interface {
	// Placeholder renders the reference to the n-th (1-based) bind parameter.
	Placeholder(n int) string
	// Label names the dialect in error messages.
	Label() string
}

type postgresFormatter struct{}

func (postgresFormatter) Placeholder(n int) string { return "$" + strconv.Itoa(n) }
func (postgresFormatter) Label() string            { return "postgres" }

type mysqlFormatter struct{}

func (mysqlFormatter) Placeholder(int) string { return "?" }
func (mysqlFormatter) Label() string          { return "mysql" }

// Postgres is the production formatter for internal/infra/postgres.
var Postgres Formatter = postgresFormatter{}

// MySQL is the formatter for the MySQL mirror repositories (ADR-023). It exists
// so the mirror can reuse the statement model instead of maintaining a second,
// hand-written copy of every list predicate.
var MySQL Formatter = mysqlFormatter{}

// PlaceholderList renders count comma-separated placeholders starting at
// startOrdinal, e.g. `$3, $4, $5`. It replaces the per-call-site loops that
// counted ordinals by hand (`fmt.Sprintf("$%d", idx+1)`) — the loop is where an
// IN list silently drifts out of step with its argument slice.
func PlaceholderList(f Formatter, startOrdinal, count int) (string, error) {
	if count < 0 {
		return "", apperrors.NewInternal("querykit: placeholder count must not be negative")
	}
	if count == 0 {
		return "", nil
	}
	if f == nil {
		f = Postgres
	}
	var sb strings.Builder
	for i := 0; i < count; i++ {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(f.Placeholder(startOrdinal + i))
	}
	return sb.String(), nil
}

// InList renders values as one IN list of bound parameters, e.g.
// `$2, $3, $4` (PostgreSQL) or `?, ?, ?` (MySQL). When cast is non-empty every
// placeholder carries it (`$2::uuid`); cast must come from the allowlist.
//
// It replaces the hand-written loop that built an IN list by counting ordinals
// and appending values in a second pass — the two passes are what makes an IN
// list drift out of step with its arguments.
func InList[T any](f Formatter, startOrdinal int, values []T, cast string) (string, []any, int, error) {
	if f == nil {
		f = Postgres
	}
	if cast != "" && !castTypePattern.MatchString(cast) {
		return "", nil, startOrdinal, apperrors.NewInternal("querykit: unsupported bind cast " + strconv.Quote(cast))
	}
	if len(values) == 0 {
		return "", nil, startOrdinal, nil
	}
	placeholders, err := PlaceholderList(f, startOrdinal, len(values))
	if err != nil {
		return "", nil, startOrdinal, err
	}
	args := make([]any, 0, len(values))
	for _, value := range values {
		args = append(args, value)
	}
	if cast != "" && f.Label() == Postgres.Label() {
		parts := strings.Split(placeholders, ", ")
		for i := range parts {
			parts[i] += "::" + cast
		}
		placeholders = strings.Join(parts, ", ")
	}
	return placeholders, args, startOrdinal + len(values), nil
}

// Stmt assembles a statement from constant SQL text, validated identifiers and
// bind parameters, and owns the ordinal counter while doing it.
//
// It exists for the statements the declarative types cannot express: a
// multi-row CTE that re-uses a prefix parameter in every row, a maintenance job
// whose table name comes from configuration, a cursor page that adds a WHERE
// term conditionally. Every such site used to count `$N` itself with
// fmt.Sprintf, which is exactly the construct that makes an argument/statement
// mismatch invisible until the first request.
//
// Rules the type enforces:
//   - literal text goes through Write, and it is the only way to emit SQL that
//     is not a validated identifier or a parameter;
//   - an identifier goes through Ident, which validates it against the dynamic
//     identifier allowlist;
//   - a value goes through Bind, which appends it to the argument slice and
//     emits the matching placeholder — the two cannot drift;
//   - Ref re-uses an already bound parameter (PostgreSQL only) and refuses an
//     ordinal that was never bound.
type Stmt struct {
	formatter Formatter
	buf       strings.Builder
	args      []any
	// base is the count of parameters the caller has already bound before this
	// fragment. It keeps the ordinals aligned for a statement appended to a
	// caller-owned prefix.
	base int
	err  error
}

// NewStmt returns a builder for the given dialect. A nil formatter means
// PostgreSQL.
func NewStmt(f Formatter) *Stmt {
	if f == nil {
		f = Postgres
	}
	return &Stmt{formatter: f}
}

// NewStmtAt returns a builder whose first placeholder is startOrdinal (1-based).
// It is the form used when a fragment is appended to a statement whose prefix
// parameters are owned by the caller — a cursor page after a base WHERE, for
// example.
func NewStmtAt(f Formatter, startOrdinal int) *Stmt {
	stmt := NewStmt(f)
	if startOrdinal > 1 {
		stmt.base = startOrdinal - 1
	}
	return stmt
}

// Write appends constant SQL text.
func (s *Stmt) Write(text string) *Stmt {
	if s == nil || s.err != nil {
		return s
	}
	s.buf.WriteString(text)
	return s
}

// Ident appends a validated, possibly schema-qualified identifier.
func (s *Stmt) Ident(raw string) *Stmt {
	if s == nil || s.err != nil {
		return s
	}
	name, err := Ident(raw)
	if err != nil {
		s.err = err
		return s
	}
	s.buf.WriteString(name)
	return s
}

// Bind appends value and its placeholder.
func (s *Stmt) Bind(value any) *Stmt {
	if s == nil || s.err != nil {
		return s
	}
	s.args = append(s.args, value)
	s.buf.WriteString(s.formatter.Placeholder(s.base + len(s.args)))
	return s
}

// BindAs appends value and its placeholder with an explicit cast
// (`$n::uuid`). The type name comes from a closed allowlist: it is SQL syntax,
// not data, so it must never be assembled from a caller's string.
func (s *Stmt) BindAs(value any, sqlType string) *Stmt {
	if s == nil || s.err != nil {
		return s
	}
	if !castTypePattern.MatchString(sqlType) {
		s.err = apperrors.NewInternal("querykit: unsupported bind cast " + strconv.Quote(sqlType))
		return s
	}
	if s.formatter.Label() != Postgres.Label() {
		// MySQL has no `?::type`; the column type coerces the parameter.
		return s.Bind(value)
	}
	s.args = append(s.args, value)
	s.buf.WriteString(s.formatter.Placeholder(s.base + len(s.args)))
	s.buf.WriteString("::")
	s.buf.WriteString(sqlType)
	return s
}

// Ref appends a reference to an already bound parameter. The ordinal is 1-based
// and must already exist. PostgreSQL only: MySQL has no way to name a parameter,
// so a repeated value has to be bound again there.
func (s *Stmt) Ref(ordinal int) *Stmt {
	if s == nil || s.err != nil {
		return s
	}
	if s.formatter.Label() != Postgres.Label() {
		s.err = apperrors.NewInternal("querykit: dialect " + s.formatter.Label() + " cannot reference a parameter by ordinal")
		return s
	}
	if ordinal < 1 || ordinal > s.base+len(s.args) {
		s.err = apperrors.NewInternal("querykit: parameter reference out of range")
		return s
	}
	s.buf.WriteString(s.formatter.Placeholder(ordinal))
	return s
}

// Err returns the first construction error.
func (s *Stmt) Err() error {
	if s == nil {
		return nil
	}
	return s.err
}

// ArgCount returns how many parameters have been bound.
func (s *Stmt) ArgCount() int {
	if s == nil {
		return 0
	}
	return len(s.args)
}

// SQL returns the rendered statement and its arguments. A failed builder yields
// no statement, so a caller cannot execute half a statement by ignoring Err.
func (s *Stmt) SQL() (string, []any) {
	if s == nil || s.err != nil {
		return "", nil
	}
	return s.buf.String(), s.args
}

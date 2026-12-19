package querykit

import (
	"strconv"
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// SelectItem is one entry of a SELECT list: either a bare validated column or a
// controlled expression built from validated columns and constant literals.
//
// The interface is closed on purpose — the only implementations are Column,
// Expr and Literal, and Expr is only constructible through the fixed function
// templates below. A projection therefore cannot carry SQL text supplied by a
// caller, which is what DBP-11 needed: the COALESCE/CAST projections were the
// last reason a repository had to keep a hand-written statement instead of
// describing it to the query layer.
type SelectItem interface {
	selectSQL() string
	itemIsZero() bool
}

// selectSQL renders the item. Column is a bare identifier.
func (c Column) selectSQL() string { return c.name }

func (c Column) itemIsZero() bool { return c.name == "" }

// Ref returns a qualified column reference `alias.column`. Both parts are
// validated separately, so a join alias cannot smuggle SQL into the projection.
func Ref(alias, column string) Column {
	if !identPattern.MatchString(alias) || !identPattern.MatchString(column) {
		return Column{}
	}
	return Column{name: alias + "." + column}
}

// MustRef is Ref for package-level constants: an invalid alias or column is a
// programming error, not a request error.
func MustRef(alias, column string) Column {
	ref := Ref(alias, column)
	if ref.IsZero() {
		panic(apperrors.NewInvalidArgumentf("unsafe SQL column reference: %q.%q", alias, column))
	}
	return ref
}

// Expr is a controlled projection expression: one of the fixed templates below
// applied to validated columns and constant literals.
//
// There is no constructor that accepts raw SQL, and the template set is closed
// (COALESCE, ::text, lower()). Adding a template is a deliberate change here,
// not something a repository can do on its own — that is the difference between
// "the query layer knows how to normalise a nullable column" and "the repository
// builds a statement out of strings".
type Expr struct {
	sql string
}

// Text renders `column::text`. It is the normalisation the read models apply to
// uuid columns so a nullable identifier can be scanned into a string.
func Text(column Column) Expr {
	if column.IsZero() {
		return Expr{}
	}
	return Expr{sql: column.String() + "::text"}
}

// Lower renders `lower(column)`.
func Lower(column Column) Expr {
	if column.IsZero() {
		return Expr{}
	}
	return Expr{sql: "lower(" + column.String() + ")"}
}

// Coalesce renders `COALESCE(item, literal)`. The fallback is a constant
// literal, never a bind parameter: the point of the expression is that the row
// comes back with a usable value instead of NULL.
func Coalesce(item SelectItem, fallback Literal) Expr {
	if item == nil || item.itemIsZero() || fallback.sql == "" {
		return Expr{}
	}
	return Expr{sql: "COALESCE(" + item.selectSQL() + ", " + fallback.sql + ")"}
}

// Coalesce renders `COALESCE(<this expression>, literal)`.
func (e Expr) Coalesce(fallback Literal) Expr {
	if e.sql == "" || fallback.sql == "" {
		return Expr{}
	}
	return Expr{sql: "COALESCE(" + e.sql + ", " + fallback.sql + ")"}
}

// selectSQL renders the expression.
func (e Expr) selectSQL() string { return e.sql }

func (e Expr) itemIsZero() bool { return e.sql == "" }

// Literal is a constant SQL literal in a projection. It is a closed set of
// constructors; a caller cannot pass arbitrary text.
type Literal struct {
	sql string
}

// Common fallbacks, named so a projection reads as intent rather than as
// punctuation.
var (
	// EmptyString is `''`.
	EmptyString = Literal{sql: "''"}
	// EmptyTextArray is `'{}'::text[]`.
	EmptyTextArray = Literal{sql: "'{}'::text[]"}
	// EmptyJSONArray is `'[]'::jsonb`.
	EmptyJSONArray = Literal{sql: "'[]'::jsonb"}
	// Zero is `0`.
	Zero = Literal{sql: "0"}
)

// LitText renders a quoted text literal, doubling embedded single quotes. NUL is
// rejected: PostgreSQL cannot store it, so a statement containing one is always
// a programming error.
func LitText(value string) Literal {
	if strings.ContainsRune(value, 0) {
		return Literal{}
	}
	return Literal{sql: "'" + strings.ReplaceAll(value, "'", "''") + "'"}
}

// LitInt renders an integer literal.
func LitInt(value int64) Literal { return Literal{sql: strconv.FormatInt(value, 10)} }

// LitBool renders TRUE or FALSE.
func LitBool(value bool) Literal {
	if value {
		return Literal{sql: "TRUE"}
	}
	return Literal{sql: "FALSE"}
}

func (l Literal) selectSQL() string { return l.sql }

func (l Literal) itemIsZero() bool { return l.sql == "" }

// ColumnPair is one equality of a join condition.
type ColumnPair struct {
	Left  Column
	Right Column
}

// Pair returns the join equality `left = right`.
func Pair(left, right Column) ColumnPair { return ColumnPair{Left: left, Right: right} }

// Join is one validated join clause.
//
// Only INNER and LEFT joins are expressible, and every condition term is a
// column equality: the read models that need a join need exactly that shape, and
// anything wider would put SQL structure back under repository control.
type Join struct {
	// Left selects LEFT JOIN instead of INNER JOIN.
	Left bool
	// Table is the joined table.
	Table Table
	// Alias is the optional table alias. It must be a single identifier, because
	// it is emitted unquoted.
	Alias string
	// On lists the equality terms, joined with AND.
	On []ColumnPair
}

// render returns the join clause and validates every part of it.
func (j Join) render() (string, error) {
	if j.Table.IsZero() {
		return "", apperrors.NewInternal("querykit: join table is required")
	}
	if len(j.On) == 0 {
		return "", apperrors.NewInternal("querykit: join requires at least one equality")
	}
	if j.Alias != "" && !identPattern.MatchString(j.Alias) {
		return "", apperrors.NewInvalidArgumentf("unsafe SQL alias: %q", j.Alias)
	}
	var sb strings.Builder
	if j.Left {
		sb.WriteString(" LEFT JOIN ")
	} else {
		sb.WriteString(" JOIN ")
	}
	sb.WriteString(j.Table.String())
	if j.Alias != "" {
		sb.WriteString(" ")
		sb.WriteString(j.Alias)
	}
	sb.WriteString(" ON ")
	for i, pair := range j.On {
		if i > 0 {
			sb.WriteString(" AND ")
		}
		if pair.Left.IsZero() || pair.Right.IsZero() {
			return "", apperrors.NewInternal("querykit: join condition has a zero column")
		}
		sb.WriteString(pair.Left.String())
		sb.WriteString(" = ")
		sb.WriteString(pair.Right.String())
	}
	return sb.String(), nil
}

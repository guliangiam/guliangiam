package querykit

import (
	"strconv"
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// Op is a supported comparison operator. The set is closed on purpose: an
// operator is a piece of SQL syntax, not a value, so it can never come from a
// request.
type Op int

const (
	OpEq Op = iota
	OpNe
	OpGt
	OpGte
	OpLt
	OpLte
	OpIn
	OpNotIn
	OpLike
	OpILike
	OpIsNull
	OpIsNotNull

	// internal renderings, not part of the public operator set
	opILikeContains
	opAlwaysFalse
	opAlwaysTrue
)

// Condition is one validated predicate term.
type Condition struct {
	column Column
	op     Op
	values []any
}

// Filter accumulates conditions and compiles them once into one SQL fragment.
//
// The fluent methods record the first error instead of returning one per call,
// because a repository builds a predicate from several optional request fields
// and the error belongs to the request, not to each field. Call Err after
// building; Compile on a failed Filter yields no clause and no args.
type Filter struct {
	conds []Condition
	err   error
}

// NewFilter returns an empty filter.
func NewFilter() *Filter { return &Filter{} }

// Add appends one condition. Values are bound as parameters, never inlined.
func (f *Filter) Add(column string, op Op, values ...any) *Filter {
	if f == nil || f.err != nil {
		return f
	}
	col, err := Col(column)
	if err != nil {
		f.err = err
		return f
	}
	switch op {
	case OpIsNull, OpIsNotNull:
		if len(values) != 0 {
			f.err = apperrors.NewInvalidArgumentf("operator %d on %q takes no value", op, column)
			return f
		}
	case OpIn, OpNotIn:
		if len(values) == 0 {
			// An empty IN list is not valid SQL; fold it to a constant so the
			// caller's "no matching value" intent is preserved.
			if op == OpIn {
				f.conds = append(f.conds, Condition{op: opAlwaysFalse})
			} else {
				f.conds = append(f.conds, Condition{op: opAlwaysTrue})
			}
			return f
		}
	default:
		if len(values) != 1 {
			f.err = apperrors.NewInvalidArgumentf("operator %d on %q requires exactly one value", op, column)
			return f
		}
	}
	f.conds = append(f.conds, Condition{column: col, op: op, values: append([]any(nil), values...)})
	return f
}

// Eq adds `column = $n`.
func (f *Filter) Eq(column string, value any) *Filter { return f.Add(column, OpEq, value) }

// EqIf adds `column = $n` only when ok is true.
func (f *Filter) EqIf(ok bool, column string, value any) *Filter {
	if !ok {
		return f
	}
	return f.Eq(column, value)
}

// EqNonEmpty adds `column = $n` only when value is not the empty string. It is
// the common shape for optional query-string filters: an absent filter arrives
// as "" and must mean "no restriction", not "match the empty string".
func (f *Filter) EqNonEmpty(column, value string) *Filter {
	if value == "" {
		return f
	}
	return f.Eq(column, value)
}

// EqPtr adds `column = $n` only when the pointer is non-nil and non-empty.
func (f *Filter) EqPtr(column string, value *string) *Filter {
	if value == nil || *value == "" {
		return f
	}
	return f.Eq(column, *value)
}

// Ne adds `column <> $n`.
func (f *Filter) Ne(column string, value any) *Filter { return f.Add(column, OpNe, value) }

// Gt adds `column > $n`.
func (f *Filter) Gt(column string, value any) *Filter { return f.Add(column, OpGt, value) }

// Gte adds `column >= $n`.
func (f *Filter) Gte(column string, value any) *Filter { return f.Add(column, OpGte, value) }

// Lt adds `column < $n`.
func (f *Filter) Lt(column string, value any) *Filter { return f.Add(column, OpLt, value) }

// Lte adds `column <= $n`.
func (f *Filter) Lte(column string, value any) *Filter { return f.Add(column, OpLte, value) }

// In adds `column IN ($n, ...)`.
func (f *Filter) In(column string, values ...any) *Filter { return f.Add(column, OpIn, values...) }

// NotIn adds `column NOT IN ($n, ...)`.
func (f *Filter) NotIn(column string, values ...any) *Filter {
	return f.Add(column, OpNotIn, values...)
}

// Like adds `column LIKE $n`. The caller supplies the pattern (including %).
func (f *Filter) Like(column, pattern string) *Filter { return f.Add(column, OpLike, pattern) }

// ILike adds `column ILIKE $n`. The caller supplies the pattern.
func (f *Filter) ILike(column, pattern string) *Filter { return f.Add(column, OpILike, pattern) }

// ILikeContains adds `column ILIKE '%' || $n || '%'`: the value stays a bind
// parameter, the wildcards stay in the statement text.
func (f *Filter) ILikeContains(column, value string) *Filter {
	if f == nil || f.err != nil || value == "" {
		return f
	}
	col, err := Col(column)
	if err != nil {
		f.err = err
		return f
	}
	f.conds = append(f.conds, Condition{column: col, op: opILikeContains, values: []any{value}})
	return f
}

// IsNull adds `column IS NULL`.
func (f *Filter) IsNull(column string) *Filter { return f.Add(column, OpIsNull) }

// IsNotNull adds `column IS NOT NULL`.
func (f *Filter) IsNotNull(column string) *Filter { return f.Add(column, OpIsNotNull) }

// Err returns the first construction error.
func (f *Filter) Err() error {
	if f == nil {
		return nil
	}
	return f.err
}

// Len returns the number of conditions.
func (f *Filter) Len() int {
	if f == nil {
		return 0
	}
	return len(f.conds)
}

// SQL compiles the accumulated conditions into a fragment without the WHERE
// keyword, using PostgreSQL placeholders that start at startOrdinal.
//
// It returns the fragment, its bind values and the next free ordinal. An empty
// or failed filter yields ("", nil, startOrdinal).
func (f *Filter) SQL(startOrdinal int) (string, []any, int) {
	return f.SQLWith(Postgres, startOrdinal)
}

// SQLWith is SQL for an explicit dialect. The MySQL mirror repositories use it
// so one predicate definition serves both storage engines (ADR-023).
func (f *Filter) SQLWith(formatter Formatter, startOrdinal int) (string, []any, int) {
	if f == nil || f.err != nil || len(f.conds) == 0 {
		return "", nil, startOrdinal
	}
	if formatter == nil {
		formatter = Postgres
	}
	ph := formatter.Placeholder
	mySQL := formatter.Label() == MySQL.Label()
	var sb strings.Builder
	args := make([]any, 0, len(f.conds))
	ordinal := startOrdinal
	for i, cond := range f.conds {
		if i > 0 {
			sb.WriteString(" AND ")
		}
		switch cond.op {
		case opAlwaysFalse:
			sb.WriteString("FALSE")
		case opAlwaysTrue:
			sb.WriteString("TRUE")
		case OpIsNull:
			sb.WriteString(cond.column.String())
			sb.WriteString(" IS NULL")
		case OpIsNotNull:
			sb.WriteString(cond.column.String())
			sb.WriteString(" IS NOT NULL")
		case OpIn, OpNotIn:
			sb.WriteString(cond.column.String())
			if cond.op == OpIn {
				sb.WriteString(" IN (")
			} else {
				sb.WriteString(" NOT IN (")
			}
			for j, value := range cond.values {
				if j > 0 {
					sb.WriteString(", ")
				}
				sb.WriteString(ph(ordinal))
				args = append(args, value)
				ordinal++
			}
			sb.WriteString(")")
		case opILikeContains:
			sb.WriteString(cond.column.String())
			if mySQL {
				// MySQL 的 || 是逻辑或，字符串拼接只能用 CONCAT；默认排序规则下
				// LIKE 已经大小写不敏感，因此不需要 ILIKE。
				sb.WriteString(" LIKE CONCAT('%', ")
				sb.WriteString(ph(ordinal))
				sb.WriteString(", '%')")
			} else {
				sb.WriteString(" ILIKE '%' || ")
				sb.WriteString(ph(ordinal))
				sb.WriteString(" || '%'")
			}
			args = append(args, cond.values[0])
			ordinal++
		default:
			sb.WriteString(cond.column.String())
			sb.WriteString(" ")
			sb.WriteString(cond.op.renderFor(mySQL))
			sb.WriteString(" ")
			sb.WriteString(ph(ordinal))
			args = append(args, cond.values[0])
			ordinal++
		}
	}
	if len(args) == 0 {
		return sb.String(), nil, ordinal
	}
	return sb.String(), args, ordinal
}

// render returns the SQL operator for the scalar comparison operators.
func (o Op) render() string { return o.renderFor(false) }

// renderFor renders the operator for a dialect. MySQL has no ILIKE; its LIKE is
// case-insensitive under the default collation, which is what the mirror
// repositories already relied on.
func (o Op) renderFor(mySQL bool) string {
	switch o {
	case OpEq:
		return "="
	case OpNe:
		return "<>"
	case OpGt:
		return ">"
	case OpGte:
		return ">="
	case OpLt:
		return "<"
	case OpLte:
		return "<="
	case OpLike:
		return "LIKE"
	case OpILike:
		if mySQL {
			return "LIKE"
		}
		return "ILIKE"
	default:
		return "="
	}
}

// placeholder renders a PostgreSQL positional bind parameter.
func placeholder(ordinal int) string { return "$" + strconv.Itoa(ordinal) }

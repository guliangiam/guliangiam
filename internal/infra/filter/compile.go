// Package filter compiles storage-neutral list predicates into parameterized SQL.
package filter

import (
	"strings"
	"time"

	"github.com/google/uuid"
	domainquery "github.com/guliangiam/guliangiam/internal/domain/query"
	"github.com/guliangiam/guliangiam/internal/infra/dialect"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/sqlguard"
)

type Kind string

const (
	String    Kind = "string"
	Boolean   Kind = "boolean"
	Timestamp Kind = "timestamp"
	UUID      Kind = "uuid"
)

// Field is a repository-owned SQL mapping. ArraySource and ArrayLength are
// required only for multi-valued attributes and must be trusted SQL constants.
type Field struct {
	Column      string
	Kind        Kind
	Negated     bool
	Array       bool
	ArraySource string
	ArrayLength string
}

type Compiler struct {
	dialect dialect.Dialect
	fields  map[string]Field
}

func New(d dialect.Dialect, fields map[string]Field) *Compiler {
	return &Compiler{dialect: d, fields: fields}
}

// Compile returns an AND clause and its values. start is the first parameter
// ordinal; MySQL placeholders are positional and therefore ignore it.
func (c *Compiler) Compile(expr *domainquery.Expression, start int) (string, []any, error) {
	if expr == nil {
		return "", nil, nil
	}
	predicate, args, err := c.compile(expr, start)
	if err != nil {
		return "", nil, err
	}
	return " AND " + predicate, args, nil
}

func (c *Compiler) compile(expr *domainquery.Expression, start int) (string, []any, error) {
	switch expr.Operator {
	case domainquery.And, domainquery.Or:
		if expr.Left == nil || expr.Right == nil {
			return "", nil, apperrors.NewInvalidArgument("filter logical operator requires two operands")
		}
		left, leftArgs, err := c.compile(expr.Left, start)
		if err != nil {
			return "", nil, err
		}
		right, rightArgs, err := c.compile(expr.Right, start+len(leftArgs))
		if err != nil {
			return "", nil, err
		}
		keyword := "AND"
		if expr.Operator == domainquery.Or {
			keyword = "OR"
		}
		return "(" + left + " " + keyword + " " + right + ")", append(leftArgs, rightArgs...), nil
	case domainquery.Not:
		if expr.Left == nil {
			return "", nil, apperrors.NewInvalidArgument("filter not operator requires an operand")
		}
		child, args, err := c.compile(expr.Left, start)
		if err != nil {
			return "", nil, err
		}
		return "NOT (" + child + ")", args, nil
	default:
		return c.comparison(expr, start)
	}
}

func (c *Compiler) comparison(expr *domainquery.Expression, start int) (string, []any, error) {
	field, ok := c.fields[strings.ToLower(expr.Attribute)]
	if !ok {
		return "", nil, apperrors.NewInvalidArgumentf("unsupported filter attribute: %s", expr.Attribute)
	}
	if err := sqlguard.ValidColumnIdentifier(field.Column); err != nil {
		return "", nil, apperrors.NewInvalidArgumentf("invalid filter column mapping: %s", expr.Attribute)
	}
	column := field.Column
	if field.Kind == UUID {
		column = c.dialect.Cast(column, dialect.LogicalText)
	}
	if field.Negated {
		column = "(NOT " + column + ")"
	}

	if expr.Operator == domainquery.Pr {
		if field.Array {
			if field.ArrayLength == "" {
				return "", nil, apperrors.NewInvalidArgument("filter array mapping is incomplete")
			}
			return "(" + field.ArrayLength + " > 0)", nil, nil
		}
		if field.Kind == String {
			return "(" + column + " IS NOT NULL AND " + column + " <> '')", nil, nil
		}
		return "(" + column + " IS NOT NULL)", nil, nil
	}

	value, err := filterValue(field.Kind, expr.Value)
	if err != nil {
		return "", nil, apperrors.NewInvalidArgumentf("invalid value for filter attribute %s: %s", expr.Attribute, err)
	}
	placeholder := c.dialect.Placeholder(start)
	var comparison string
	switch expr.Operator {
	case domainquery.Eq:
		comparison = "="
	case domainquery.Ne:
		comparison = "<>"
	case domainquery.Sw, domainquery.Ew, domainquery.Co:
		if field.Kind != String && field.Kind != UUID {
			return "", nil, apperrors.NewInvalidArgumentf("operator %s is not valid for filter attribute %s", expr.Operator, expr.Attribute)
		}
		pattern := escapeLike(expr.Value)
		switch expr.Operator {
		case domainquery.Sw:
			pattern += "%"
		case domainquery.Ew:
			pattern = "%" + pattern
		default:
			pattern = "%" + pattern + "%"
		}
		value = pattern
		comparison = "LIKE"
	case domainquery.Gt:
		comparison = ">"
	case domainquery.Lt:
		comparison = "<"
	case domainquery.Ge:
		comparison = ">="
	case domainquery.Le:
		comparison = "<="
	default:
		return "", nil, apperrors.NewInvalidArgumentf("unsupported filter operator: %s", expr.Operator)
	}
	if field.Kind == Boolean && expr.Operator != domainquery.Eq && expr.Operator != domainquery.Ne {
		return "", nil, apperrors.NewInvalidArgumentf("operator %s is not valid for boolean filter attribute %s", expr.Operator, expr.Attribute)
	}
	if field.Kind == Timestamp && (expr.Operator == domainquery.Sw || expr.Operator == domainquery.Ew || expr.Operator == domainquery.Co) {
		return "", nil, apperrors.NewInvalidArgumentf("operator %s is not valid for timestamp filter attribute %s", expr.Operator, expr.Attribute)
	}

	if comparison == "LIKE" {
		comparison = "LOWER(" + column + ") LIKE LOWER(" + placeholder + ") ESCAPE '!'"
	} else if field.Kind == String || field.Kind == UUID {
		comparison = "LOWER(" + column + ") " + comparison + " LOWER(" + placeholder + ")"
	} else {
		comparison = column + " " + comparison + " " + placeholder
	}
	predicate := comparison
	if field.Kind != Boolean {
		predicate = "(" + column + " IS NOT NULL AND " + comparison + ")"
	}
	if field.Array {
		if field.ArraySource == "" {
			return "", nil, apperrors.NewInvalidArgument("filter array mapping is incomplete")
		}
		predicate = "EXISTS (SELECT 1 FROM " + field.ArraySource + " WHERE " + predicate + ")"
	}
	return predicate, []any{value}, nil
}

func filterValue(kind Kind, raw string) (any, error) {
	switch kind {
	case String:
		return raw, nil
	case Boolean:
		if strings.EqualFold(raw, "true") {
			return true, nil
		}
		if strings.EqualFold(raw, "false") {
			return false, nil
		}
		return nil, apperrors.NewInvalidArgument("expected true or false")
	case Timestamp:
		value, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return nil, apperrors.NewInvalidArgument("expected RFC3339 timestamp")
		}
		return value, nil
	case UUID:
		value, err := uuid.Parse(raw)
		if err != nil {
			return nil, apperrors.NewInvalidArgument("expected UUID")
		}
		return value.String(), nil
	default:
		return nil, apperrors.NewInvalidArgument("unsupported filter value type")
	}
}

func escapeLike(value string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(value)
}

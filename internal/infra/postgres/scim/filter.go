package scim

import (
	"strings"

	"github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"
)

func (r *Repository) buildFilterWhere(filter string, startPos int) whereClause {
	// SCIM filter supports: eq, ne, sw, ew, co
	// Format: <attribute> <op> "<value>"
	// Examples: userName eq "admin", displayName co "test", name sw "Dev"

	// Try to parse SCIM filter: attribute op "value"
	for _, op := range []string{" eq ", " ne ", " sw ", " ew ", " co "} {
		idx := indexOfCaseInsensitive(filter, op)
		if idx < 0 {
			continue
		}

		attr := strings.TrimSpace(filter[:idx])
		value := strings.TrimSpace(filter[idx+len(op):])
		// Strip surrounding quotes
		value = strings.Trim(value, `"'`)

		// Map SCIM attribute to DB column. The mapping is a closed switch, so the
		// column can never come from the filter text itself.
		column := scimAttrToColumn(attr)
		if column == "" {
			return whereClause{
				clause:  "1 = 0",
				args:    []interface{}{},
				nextPos: startPos,
			}
		}

		// The predicate is assembled by querykit.Filter: the column is validated on
		// construction and the value stays a bind parameter, including the pattern
		// of the substring operators.
		conditions := querykit.NewFilter()
		switch strings.TrimSpace(op) {
		case "eq":
			conditions.Eq(column, value)
		case "ne":
			conditions.Ne(column, value)
		case "sw":
			conditions.ILike(column, value+"%")
		case "ew":
			conditions.ILike(column, "%"+value)
		case "co":
			conditions.ILike(column, "%"+value+"%")
		}
		if err := conditions.Err(); err != nil {
			return whereClause{
				clause:  "1 = 0",
				args:    []interface{}{},
				nextPos: startPos,
			}
		}
		clause, args, nextPos := conditions.SQL(startPos)
		return whereClause{clause: clause, args: args, nextPos: nextPos}
	}

	// Fallback: simple display-name contains filter.
	fallback := querykit.NewFilter().ILike("display_name", "%"+filter+"%")
	clause, args, nextPos := fallback.SQL(startPos)
	return whereClause{clause: clause, args: args, nextPos: nextPos}
}

// scimAttrToColumn maps SCIM attribute names to database column names.
func scimAttrToColumn(attr string) string {
	switch attr {
	case attrUserName:
		return "username"
	case attrDisplayName:
		return "display_name"
	case attrName:
		return "name"
	case attrEmail:
		return "email"
	case attrPhone:
		return "phone"
	case attrActive:
		return "status"
	default:
		return ""
	}
}

// indexOfCaseInsensitive finds the index of a substring, case-insensitive.
func indexOfCaseInsensitive(s, substr string) int {
	sLower := strings.ToLower(s)
	subLower := strings.ToLower(substr)
	return strings.Index(sLower, subLower)
}

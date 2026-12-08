// Package query defines storage-neutral predicates for repository list queries.
package query

// Operator is a closed comparison/logical operator vocabulary.
type Operator string

const (
	And Operator = "and"
	Or  Operator = "or"
	Not Operator = "not"
	Eq  Operator = "eq"
	Ne  Operator = "ne"
	Sw  Operator = "sw"
	Ew  Operator = "ew"
	Co  Operator = "co"
	Pr  Operator = "pr"
	Gt  Operator = "gt"
	Lt  Operator = "lt"
	Ge  Operator = "ge"
	Le  Operator = "le"
)

// Expression is a logical tree or an attribute comparison. Attribute names and
// values are data, never SQL fragments; each repository maps attributes through
// its own closed whitelist before compiling the predicate.
type Expression struct {
	Operator  Operator
	Attribute string
	Value     string
	Left      *Expression
	Right     *Expression
}

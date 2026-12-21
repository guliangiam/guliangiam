package querykit

import (
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformsorting "github.com/guliangiam/guliangiam/internal/platform/sorting"
	"github.com/guliangiam/guliangiam/internal/platform/sqlguard"
)

// Direction is platform/sorting's validated direction. Re-exported so a caller
// does not have to import two packages for one clause.
type Direction = platformsorting.Direction

const (
	// Ascending is ASC.
	Ascending = platformsorting.Ascending
	// Descending is DESC.
	Descending = platformsorting.Descending
)

// OrderTerm is one validated ORDER BY term.
type OrderTerm struct {
	column    Column
	direction Direction
}

// Order accumulates validated ORDER BY terms.
//
// A caller that already resolved a sort whitelist through platform/sorting can
// pass the produced clause as Query.OrderBy instead; this type exists for
// repository-owned, fixed ordering where no client input is involved.
type Order struct {
	terms []OrderTerm
	err   error
}

// NewOrder returns an empty order.
func NewOrder() *Order { return &Order{} }

// Add appends a term. The direction must be Ascending or Descending.
func (o *Order) Add(column string, direction Direction) *Order {
	if o == nil || o.err != nil {
		return o
	}
	col, err := Col(column)
	if err != nil {
		o.err = err
		return o
	}
	if direction != Ascending && direction != Descending {
		o.err = apperrors.NewInvalidArgumentf("order direction must be ASC or DESC, got %q", direction)
		return o
	}
	o.terms = append(o.terms, OrderTerm{column: col, direction: direction})
	return o
}

// Err returns the first construction error.
func (o *Order) Err() error {
	if o == nil {
		return nil
	}
	return o.err
}

// SQL renders "ORDER BY col ASC, ..." or "" when no term was added.
func (o *Order) SQL() (string, error) {
	if o == nil || o.err != nil || len(o.terms) == 0 {
		return "", o.Err()
	}
	parts := make([]string, 0, len(o.terms))
	for _, term := range o.terms {
		parts = append(parts, term.column.String()+" "+string(term.direction))
	}
	clause := "ORDER BY " + strings.Join(parts, ", ")
	if err := sqlguard.ValidOrderByClause(clause); err != nil {
		return "", apperrors.NewInternal("sql guard violation: " + err.Error())
	}
	return clause, nil
}

package querykit

import (
	platformpagination "github.com/guliangiam/guliangiam/internal/platform/pagination"
)

// Page is the validated page window of a list query. It delegates every bound
// to platform/pagination so the repository-side clamp and the HTTP middleware
// cannot disagree about what pageSize means (手册 4.7.1).
//
// The zero value is "page 1, default size", which is what a caller that forgot
// to set a window should get.
type Page struct {
	number int
	size   int
	// offset overrides the page-derived row offset when hasOffset is set. It
	// exists for callers whose wire format is a 1-based row offset instead of a
	// page number (SCIM startIndex, BE-E-07); the LIMIT still comes from size.
	offset    int
	hasOffset bool
}

// NewPage clamps both inputs onto the served range.
func NewPage(number, size int) Page {
	return Page{number: platformpagination.ClampPage(number), size: platformpagination.ClampPageSize(size)}
}

// WithOffset returns a copy whose OFFSET is the explicit row offset. A negative
// offset is treated as 0, and the value is bounded by the same page ceiling the
// page-number path uses, so an oversized offset cannot overflow the arithmetic.
func (p Page) WithOffset(offset int) Page {
	p.offset = offset
	p.hasOffset = true
	return p
}

// Number returns the 1-based page number.
func (p Page) Number() int { return platformpagination.ClampPage(p.number) }

// Size returns the applied page size.
func (p Page) Size() int { return platformpagination.ClampPageSize(p.size) }

// Offset returns the zero-based row offset computed from the same clamped size
// that SQL() binds as LIMIT.
func (p Page) Offset() int {
	if !p.hasOffset {
		return platformpagination.Offset(p.number, p.size)
	}
	if p.offset <= 0 {
		return 0
	}
	ceiling := platformpagination.MaxPage * platformpagination.MaxPageSize
	if p.offset > ceiling {
		return ceiling
	}
	return p.offset
}

// SQL renders " LIMIT $n OFFSET $m" and binds the values. Both are parameters,
// not literals, so a page window can never carry SQL text.
func (p Page) SQL(nextOrdinal int) (string, []any, int) {
	return p.SQLWith(Postgres, nextOrdinal)
}

// SQLWith renders the window for an explicit dialect (the MySQL mirror binds `?`).
func (p Page) SQLWith(formatter Formatter, nextOrdinal int) (string, []any, int) {
	if formatter == nil {
		formatter = Postgres
	}
	return " LIMIT " + formatter.Placeholder(nextOrdinal) + " OFFSET " + formatter.Placeholder(nextOrdinal+1),
		[]any{p.Size(), p.Offset()}, nextOrdinal + 2
}

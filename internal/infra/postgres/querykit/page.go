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
}

// NewPage clamps both inputs onto the served range.
func NewPage(number, size int) Page {
	return Page{number: platformpagination.ClampPage(number), size: platformpagination.ClampPageSize(size)}
}

// Number returns the 1-based page number.
func (p Page) Number() int { return platformpagination.ClampPage(p.number) }

// Size returns the applied page size.
func (p Page) Size() int { return platformpagination.ClampPageSize(p.size) }

// Offset returns the zero-based row offset computed from the same clamped size
// that SQL() binds as LIMIT.
func (p Page) Offset() int { return platformpagination.Offset(p.number, p.size) }

// SQL renders " LIMIT $n OFFSET $m" and binds the values. Both are parameters,
// not literals, so a page window can never carry SQL text.
func (p Page) SQL(nextOrdinal int) (string, []any, int) {
	return " LIMIT " + placeholder(nextOrdinal) + " OFFSET " + placeholder(nextOrdinal+1),
		[]any{p.Size(), p.Offset()}, nextOrdinal + 2
}

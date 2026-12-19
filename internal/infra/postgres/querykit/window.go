package querykit

// Window is a LIMIT/OFFSET pair where either bound may be absent.
//
// It exists for the paging dialects that are not page-number based. SCIM sends
// `count` and a 1-based `startIndex`, and an omitted `count` means "no LIMIT"
// rather than "default page size" — so Page, which always emits both bounds,
// would change the response. Window keeps the transport's own semantics while
// still binding both values as parameters.
type Window struct {
	limit     int
	hasLimit  bool
	offset    int
	hasOffset bool
}

// NewWindow returns an empty window: no LIMIT, no OFFSET.
func NewWindow() Window { return Window{} }

// WithLimit bounds the row count when n > 0. A non-positive n leaves the window
// without a LIMIT, matching "the caller did not ask for a page size".
func (w Window) WithLimit(n int) Window {
	if n > 0 {
		w.limit = n
		w.hasLimit = true
	}
	return w
}

// WithOffset sets the row offset. OFFSET 0 is emitted on purpose: the list
// endpoints in this repository always bind both window values, so the statement
// shape does not change with the page number. A negative value is clamped to 0.
// A caller that must omit the term entirely (SCIM startIndex is optional) simply
// does not call it.
func (w Window) WithOffset(n int) Window {
	if n < 0 {
		n = 0
	}
	w.offset = n
	w.hasOffset = true
	return w
}

// IsZero reports whether the window bounds nothing.
func (w Window) IsZero() bool { return !w.hasLimit && !w.hasOffset }

// SQL renders the window clause and binds its values.
func (w Window) SQL(nextOrdinal int) (string, []any, int) {
	return w.SQLWith(Postgres, nextOrdinal)
}

// SQLWith renders the window for an explicit dialect.
func (w Window) SQLWith(formatter Formatter, nextOrdinal int) (string, []any, int) {
	if formatter == nil {
		formatter = Postgres
	}
	var clause string
	var args []any
	ordinal := nextOrdinal
	if w.hasLimit {
		clause += " LIMIT " + formatter.Placeholder(ordinal)
		args = append(args, w.limit)
		ordinal++
	}
	if w.hasOffset {
		clause += " OFFSET " + formatter.Placeholder(ordinal)
		args = append(args, w.offset)
		ordinal++
	}
	return clause, args, ordinal
}

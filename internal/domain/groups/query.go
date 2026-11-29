package groups

import domainquery "github.com/guliangiam/guliangiam/internal/domain/query"

type ListQuery struct {
	Page     int
	PageSize int
	// Offset, when > 0, overrides the page-derived row offset (SCIM
	// startIndex semantics, BE-E-07).
	Offset         int
	OrganizationID string
	Keyword        string
	Status         string
	// Type filters by the closed group-type set; empty means no filter.
	Type      string
	SortField string
	SortOrder string
	// Filter is evaluated in both list and count SQL before pagination.
	Filter *domainquery.Expression
}

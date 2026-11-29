package groups

import (
	domainquery "github.com/guliangiam/guliangiam/internal/domain/query"
	"github.com/guliangiam/guliangiam/internal/infra/dialect"
	infrafilter "github.com/guliangiam/guliangiam/internal/infra/filter"
)

var groupListFilterFields = map[string]infrafilter.Field{
	"displayname": {Column: "display_name", Kind: infrafilter.String},
	"members.value": {
		Column:      "member.value",
		Kind:        infrafilter.String,
		Array:       true,
		ArraySource: `jsonb_array_elements_text(COALESCE(users, '[]'::jsonb)) AS member(value)`,
		ArrayLength: `jsonb_array_length(COALESCE(users, '[]'::jsonb))`,
	},
}

func compileGroupListFilter(expr *domainquery.Expression, start int) (string, []any, error) {
	return infrafilter.New(dialect.PostgresDialect{}, groupListFilterFields).Compile(expr, start)
}

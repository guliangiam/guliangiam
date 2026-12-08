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
		ArraySource: `JSON_TABLE(COALESCE(users, '[]'), '$[*]' COLUMNS (value TEXT PATH '$')) AS member`,
		ArrayLength: `JSON_LENGTH(COALESCE(users, '[]'))`,
	},
}

func compileGroupListFilter(expr *domainquery.Expression, start int) (string, []any, error) {
	return infrafilter.New(dialect.MySQLDialect{}, groupListFilterFields).Compile(expr, start)
}

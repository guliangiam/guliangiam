package users

import (
	domainquery "github.com/guliangiam/guliangiam/internal/domain/query"
	"github.com/guliangiam/guliangiam/internal/infra/dialect"
	infrafilter "github.com/guliangiam/guliangiam/internal/infra/filter"
)

var userListFilterFields = map[string]infrafilter.Field{
	"id":                 {Column: "u.id", Kind: infrafilter.UUID},
	"username":           {Column: "u.username", Kind: infrafilter.String},
	"externalid":         {Column: "u.external_id", Kind: infrafilter.String},
	"displayname":        {Column: "p.display_name", Kind: infrafilter.String},
	"name.givenname":     {Column: "p.first_name", Kind: infrafilter.String},
	"name.familyname":    {Column: "p.last_name", Kind: infrafilter.String},
	"emails.value":       {Column: "p.email", Kind: infrafilter.String},
	"phonenumbers.value": {Column: "p.phone", Kind: infrafilter.String},
	"active":             {Column: "u.is_forbidden", Kind: infrafilter.Boolean, Negated: true},
	"meta.created":       {Column: "u.created_at", Kind: infrafilter.Timestamp},
	"meta.lastmodified":  {Column: "u.updated_at", Kind: infrafilter.Timestamp},
}

func compileUserListFilter(expr *domainquery.Expression, start int) (string, []any, error) {
	return infrafilter.New(dialect.PostgresDialect{}, userListFilterFields).Compile(expr, start)
}

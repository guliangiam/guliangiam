package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDBTX_SpanNames verifies auto-derived span naming for the four SQL types.
// Pure unit — no DB and no integration build tag.
func TestDBTX_SpanNames(t *testing.T) {
	cases := []struct {
		sql      string
		expected string
	}{
		{`SELECT * FROM guliangiam.users WHERE id = $1`, "SELECT users"},
		{`INSERT INTO sessions (id, user_id) VALUES ($1, $2)`, "INSERT sessions"},
		{`UPDATE guliangiam.sessions SET revoked_at = $1 WHERE id = $2`, "UPDATE sessions"},
		{`DELETE FROM login_records WHERE id = $1`, "DELETE login_records"},
		{`DELETE FROM tmp`, "DELETE tmp"},
		{`WITH cte AS (SELECT 1) SELECT * FROM cte`, "WITH cte"},
		{`SELECT u.id FROM users u JOIN orgs o ON u.org_id = o.id`, "SELECT users"},
		{`SELECT * FROM public.foo`, "SELECT foo"}, // strip schema
		{`SELECT * FROM "Users"`, "SELECT users"},  // extractTable lowercases
		{`INSERT INTO sessions VALUES ($1)`, "INSERT sessions"},
	}
	for _, c := range cases {
		got := dbSpanName(c.sql)
		assert.Equal(t, c.expected, got, "sql=%q", c.sql)
	}
}

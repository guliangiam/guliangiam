package querykit_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"
)

func TestColAcceptsAllowlistedIdentifiers(t *testing.T) {
	for _, name := range []string{"id", "organization_id", "created_at", "a1", "_private"} {
		col, err := querykit.Col(name)
		require.NoError(t, err, name)
		require.Equal(t, name, col.String())
	}
}

func TestColRejectsUnsafeIdentifiers(t *testing.T) {
	cases := []string{
		"",
		"Users",                 // uppercase would need quoting
		"users; DROP TABLE x",   // statement separator
		"users--",               // comment
		"a.b.c",                 // more than one qualifier (DBP-11 needs exactly one)
		"1column",               // leading digit
		"col name",              // space
		"name'",                 // quote
		strings.Repeat("a", 64), // longer than NAMEDATALEN
		"col\x00",               // NUL
	}
	for _, name := range cases {
		_, err := querykit.Col(name)
		require.Error(t, err, name)
	}
}

func TestNewTableValidatesBothParts(t *testing.T) {
	table, err := querykit.NewTable("guliangiam", "users")
	require.NoError(t, err)
	require.Equal(t, "guliangiam.users", table.String())
	require.False(t, table.IsZero())

	_, err = querykit.NewTable("guliangiam", "users; DROP TABLE users")
	require.Error(t, err)
	_, err = querykit.NewTable("public", "users")
	require.Error(t, err, "only the product schema is allowed by convention")
}

func TestZeroValues(t *testing.T) {
	var col querykit.Column
	require.True(t, col.IsZero())
	require.Empty(t, col.String())

	var table querykit.Table
	require.True(t, table.IsZero())
}

func TestColsAndMustCols(t *testing.T) {
	cols, err := querykit.Cols("id", "name")
	require.NoError(t, err)
	require.Len(t, cols, 2)

	_, err = querykit.Cols("id", "bad name")
	require.Error(t, err)

	require.Len(t, querykit.MustCols("id", "name"), 2)
}

func TestIdentAllowsConfiguredDottedNames(t *testing.T) {
	for _, name := range []string{"users", "public.users", "team_2026.members_archive"} {
		validated, err := querykit.Ident(name)
		require.NoError(t, err, name)
		require.Equal(t, name, validated)
	}
	for _, name := range []string{"", "users; DROP TABLE users", "users --", "users'", strings.Repeat("a", 129)} {
		_, err := querykit.Ident(name)
		require.Error(t, err, name)
	}
}

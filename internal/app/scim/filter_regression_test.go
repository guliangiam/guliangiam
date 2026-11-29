package scim

import (
	"errors"
	"strings"
	"testing"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFilter_RejectsMalformedInput(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"unknown character", `userName eq "alice" @`},
		{"unknown character between tokens", `userName eq "alice" and active eq true;`},
		{"unterminated quote", `userName eq "alice`},
		{"missing right parenthesis", `(userName eq "alice"`},
		{"missing left parenthesis", `userName eq "alice")`},
		{"trailing token", `userName eq "alice" junk`},
		{"trailing comparison", `userName eq "alice" active eq true`},
		{"missing operand", `userName eq "alice" or`},
		{"empty group", `()`},
		{"leading dot", `.userName eq "alice"`},
		{"trailing dot", `userName. eq "alice"`},
		{"empty path segment", `name..givenName eq "alice"`},
		{"invalid escape", `userName eq "alice\q"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node, err := ParseFilter(tt.input)
			require.Error(t, err)
			assert.Nil(t, node)
			var appErr *apperrors.Error
			require.True(t, errors.As(err, &appErr))
			assert.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
		})
	}
}

func TestParseFilter_AcceptsExactResourceLimits(t *testing.T) {
	const (
		prefix = `userName eq "`
		suffix = `"`
	)
	fill := func(chunk string) string {
		return prefix + strings.Repeat(chunk, (maxFilterInputBytes-len(prefix)-len(suffix))/len(chunk)) + suffix
	}

	for name, input := range map[string]string{
		"exact byte limit":        fill("a"),
		"exact UTF-8 byte limit":  fill("é"),
		"exact parenthesis depth": strings.Repeat("(", maxFilterNesting) + `userName eq "alice"` + strings.Repeat(")", maxFilterNesting),
		"exact not depth":         strings.Repeat("not ", maxFilterNesting) + `userName eq "alice"`,
	} {
		t.Run(name, func(t *testing.T) {
			if name == "exact byte limit" || name == "exact UTF-8 byte limit" {
				require.Len(t, input, maxFilterInputBytes)
			}
			expression, err := parseListFilter(input, userFilterAttributes)
			require.NoError(t, err)
			assert.NotNil(t, expression)
		})
	}
}

func TestParseListFilter_RejectsResourceExhaustion(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "input exceeds byte limit",
			input: `userName eq "` + strings.Repeat("a", 8192) + `"`,
		},
		{
			name:  "input exceeds byte limit by one",
			input: `userName eq "` + strings.Repeat("a", maxFilterInputBytes-len(`userName eq "`)) + `"`,
		},
		{
			name:  "UTF-8 input exceeds byte limit",
			input: `userName eq "` + strings.Repeat("é", (maxFilterInputBytes-len(`userName eq "`))/2+1) + `"`,
		},
		{
			name:  "parentheses exceed nesting limit",
			input: strings.Repeat("(", 33) + `userName eq "alice"` + strings.Repeat(")", 33),
		},
		{
			name:  "not exceeds nesting limit",
			input: strings.Repeat("not ", 33) + `userName eq "alice"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "input exceeds byte limit" || tt.name == "input exceeds byte limit by one" || tt.name == "UTF-8 input exceeds byte limit" {
				require.Greater(t, len(tt.input), maxFilterInputBytes)
			}
			expression, err := parseListFilter(tt.input, userFilterAttributes)
			require.Error(t, err)
			assert.Nil(t, expression)
			var appErr *apperrors.Error
			require.True(t, errors.As(err, &appErr))
			assert.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
			assert.Equal(t, "invalidFilter", appErr.Meta["scimType"])
		})
	}
}

func TestParseFilter_DecodesJSONStringEscapes(t *testing.T) {
	node, err := ParseFilter(`displayName eq "Alice \"A\" \\ Team"`)
	require.NoError(t, err)
	assert.Equal(t, `Alice "A" \ Team`, node.Value)
}

func TestParseFilter_AllOperatorsAndPrecedence(t *testing.T) {
	for _, op := range []string{"eq", "ne", "sw", "ew", "co", "gt", "lt", "ge", "le"} {
		t.Run(op, func(t *testing.T) {
			node, err := ParseFilter(`userName ` + op + ` "alice"`)
			require.NoError(t, err)
			assert.Equal(t, op, opToString(node.Op))
		})
	}

	node, err := ParseFilter(`userName eq "a" or userName eq "b" and active eq "true"`)
	require.NoError(t, err)
	require.Equal(t, FilterOr, node.Op)
	require.Equal(t, FilterAnd, node.Right.Op)
}

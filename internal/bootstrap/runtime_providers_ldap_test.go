package bootstrap

import (
	"context"
	"testing"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildLDAPLoginFilter(t *testing.T) {
	cases := []struct {
		name          string
		username      string
		attributeName string
		filter        string
		want          string
	}{
		{name: "plain username", username: "alice", attributeName: "uid", want: "(uid=alice)"},
		{name: "wildcard", username: "*", attributeName: "uid", want: `(uid=\2a)`},
		{name: "parentheses", username: "()", attributeName: "uid", want: `(uid=\28\29)`},
		{name: "filter injection", username: "*)(uid=*)", attributeName: "uid", want: `(uid=\2a\29\28uid=\2a\29)`},
		{name: "backslash", username: `a\b`, attributeName: "uid", want: `(uid=a\5cb)`},
		{name: "NUL", username: "a\x00b", attributeName: "uid", want: `(uid=a\00b)`},
		{name: "combined metacharacters", username: "*()\x00\\", attributeName: "uid", want: `(uid=\2a\28\29\00\5c)`},
		{name: "non ASCII bytes", username: "é", attributeName: "uid", want: `(uid=\c3\a9)`},
		{name: "AD attribute", username: "alice", attributeName: "sAMAccountName", want: "(sAMAccountName=alice)"},
		{name: "empty attribute defaults to uid", username: "alice", want: "(uid=alice)"},
		{
			name:          "administrator filter remains one AND child",
			username:      "alice",
			attributeName: "uid",
			filter:        "(&(objectClass=person)(|(department=Engineering)(department=Operations)))",
			want:          "(&(&(objectClass=person)(|(department=Engineering)(department=Operations)))(uid=alice))",
		},
		{
			name:          "administrator substring wildcard keeps its semantics",
			username:      "alice",
			attributeName: "uid",
			filter:        "(cn=alice*)",
			want:          "(&(cn=alice*)(uid=alice))",
		},
		{
			name:          "administrator escaped wildcard remains literal",
			username:      "alice",
			attributeName: "uid",
			filter:        `(cn=alice\2a)`,
			want:          `(&(cn=alice\2a)(uid=alice))`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := buildLDAPLoginFilter(tc.username, tc.attributeName, tc.filter)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestLDAPBindAndSearch_RejectsUnsafeConfigurationBeforeDial(t *testing.T) {
	cases := []struct {
		name          string
		attributeName string
		filter        string
	}{
		{name: "attribute expression", attributeName: "uid)(|(uid=*)", filter: "(objectClass=person)"},
		{name: "attribute NUL", attributeName: "uid\x00", filter: "(objectClass=person)"},
		{name: "multiple administrator filters", attributeName: "uid", filter: "(a=b)(c=d)"},
		{name: "unbalanced administrator filter", attributeName: "uid", filter: "(objectClass=person"},
		{name: "invalid administrator escape", attributeName: "uid", filter: `(objectClass=\zz)`},
		{name: "administrator filter NUL", attributeName: "uid", filter: "(objectClass=person\x00)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			user, err := ldapBindAndSearch(
				context.Background(),
				"127.0.0.1",
				1,
				"",
				"",
				"dc=example,dc=com",
				false,
				"alice",
				"password",
				tc.filter,
				tc.attributeName,
			)
			require.Nil(t, user)
			require.Error(t, err)
			assert.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code,
				"configuration must fail closed before any directory connection")
		})
	}
}

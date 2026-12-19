package ldaps

import (
	"regexp"
	"strings"

	"github.com/go-ldap/ldap/v3"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

var ldapAttributeNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)

// ValidateLDAPAttributeName accepts only a bare LDAP attribute descriptor. An
// attribute name is filter structure, not an assertion value, so accepting
// wildcards, operators, parentheses, escapes, or whitespace here would let a
// configuration value rewrite the filter. The empty value remains compatible
// with legacy rows/omitted API fields; the login builder defaults it to uid.
func ValidateLDAPAttributeName(attributeName string) error {
	if attributeName == "" {
		return nil
	}
	if !ldapAttributeNamePattern.MatchString(attributeName) {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity,
			"attributeName must be a bare LDAP attribute name", map[string]any{"field": "attributeName"})
	}
	return nil
}

// ValidateLDAPFilter validates an administrator-supplied filter as exactly one
// complete RFC 4515 filter expression. The expression is intentionally not
// escaped: its AND/OR/NOT and substring semantics are operator configuration.
// It is later inserted as one child of the login AND filter. Raw NUL is rejected
// explicitly because go-ldap's parser treats it as an ordinary rune even though
// RFC 4515 requires it to be represented as the \\00 escape.
func ValidateLDAPFilter(filter string) error {
	if filter == "" {
		return nil
	}
	if strings.IndexByte(filter, 0) >= 0 {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity,
			"filter must not contain a raw NUL byte", map[string]any{"field": "filter"})
	}
	if _, err := ldap.CompileFilter(filter); err != nil {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity,
			"filter must be one complete LDAP filter expression: "+err.Error(),
			map[string]any{"field": "filter", "value": filter, "format": "RFC4515"})
	}
	return nil
}

// validateLdapHost rejects a blank directory host: without it every connection
// test and sync would dial an empty address.
func validateLdapHost(host string) error {
	if strings.TrimSpace(host) == "" {
		return apperrors.NewInvalidArgument("host is required")
	}
	return nil
}

// validateLdapPort enforces the TCP port range. port=0 used to be persisted
// and only failed later at dial time.
func validateLdapPort(port int) error {
	if port < 1 || port > 65535 {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "port must be between 1 and 65535", map[string]any{
			"field": "port", "value": port, "min": 1, "max": 65535,
		})
	}
	return nil
}

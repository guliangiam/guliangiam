package auth

import (
	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
)

// HashSessionCredential returns the hex SHA-256 digest persisted in
// session_credentials.token_hash.
func HashSessionCredential(plaintext string) string {
	return sessiondomain.HashCredential(plaintext)
}

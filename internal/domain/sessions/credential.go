package sessions

import (
	"strings"

	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	CredentialPrefix      = "gl_sess_"
	CredentialHashVersion = 1
)

// NewCredential returns a one-time plaintext cookie secret and its persisted
// SHA-256 digest. The plaintext must only be copied into Set-Cookie; it is never
// stored or serialized (ADR-040).
func NewCredential() (plaintext, hash string, err error) {
	plaintext, err = platformcrypto.NewRandomSecret(CredentialPrefix, platformcrypto.SecretEntropyBytes)
	if err != nil {
		return "", "", apperrors.NewInternal("generate session credential")
	}
	return plaintext, HashCredential(plaintext), nil
}

// HashCredential computes the persisted lookup digest for a presented cookie.
// Empty input has no valid hash.
func HashCredential(plaintext string) string {
	plaintext = strings.TrimSpace(plaintext)
	if plaintext == "" {
		return ""
	}
	return platformcrypto.HashTokenValue(plaintext)
}

// IssueCredential attaches a fresh credential to a new session and returns the
// plaintext for the cookie. It must be called before Repository.Create.
func IssueCredential(session *Session) (string, error) {
	plaintext, hash, err := NewCredential()
	if err != nil {
		return "", err
	}
	session.TokenHash = hash
	session.CredentialPlaintext = plaintext
	return plaintext, nil
}

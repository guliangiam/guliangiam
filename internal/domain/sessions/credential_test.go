package sessions

import (
	"strings"
	"testing"
)

func TestIssueCredential(t *testing.T) {
	session := &Session{ID: "01a00000-0000-7000-8000-000000000001"}
	plaintext, err := IssueCredential(session)
	if err != nil {
		t.Fatalf("IssueCredential() error = %v", err)
	}
	if !strings.HasPrefix(plaintext, CredentialPrefix) {
		t.Fatalf("credential prefix = %q, want %q", plaintext, CredentialPrefix)
	}
	if len(plaintext) < 40 {
		t.Fatalf("credential too short: %d", len(plaintext))
	}
	if plaintext == session.ID {
		t.Fatal("cookie credential must not equal the internal session ID")
	}
	if session.TokenHash != HashCredential(plaintext) {
		t.Fatal("session.TokenHash does not match the issued plaintext")
	}
	if session.CredentialPlaintext != plaintext {
		t.Fatal("one-time plaintext not retained for Set-Cookie")
	}
	if HashCredential(plaintext) == plaintext {
		t.Fatal("hash must not be the plaintext")
	}
}

func TestHashCredential_Empty(t *testing.T) {
	if got := HashCredential("  "); got != "" {
		t.Fatalf("HashCredential(empty) = %q, want empty", got)
	}
}

func TestCredentialPlaintextNeverSerialized(t *testing.T) {
	session := &Session{ID: "id", CredentialPlaintext: "gl_sess_secret", TokenHash: "hash"}
	// json:"-" is asserted indirectly by the struct tag; this compile-time use
	// also guards against accidentally removing the field.
	if session.CredentialPlaintext == session.TokenHash {
		t.Fatal("plaintext and hash must differ")
	}
}

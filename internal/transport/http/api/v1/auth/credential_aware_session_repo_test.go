package auth

import (
	"context"

	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
)

// credentialAwareSessionRepo adds the optional hash lookup to a gomock-backed
// repository. The generated mock intentionally covers the core interface only.
type credentialAwareSessionRepo struct {
	sessiondomain.Repository
	byHash *sessiondomain.Session
}

func (r *credentialAwareSessionRepo) GetByTokenHash(context.Context, string) (*sessiondomain.Session, error) {
	return r.byHash, nil
}

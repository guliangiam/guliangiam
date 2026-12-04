package auth

import (
	"context"

	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
)

// logoutStubOrgRepo supplies the empty session policy needed by the session
// resolution path; logout tests are not about organization policy.
type logoutStubOrgRepo struct {
	orgdomain.Repository
}

func (r *logoutStubOrgRepo) GetSessionPolicy(context.Context, string) (map[string]any, error) {
	return map[string]any{}, nil
}

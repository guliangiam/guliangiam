package idempotency

import domain "github.com/guliangiam/guliangiam/internal/domain/idempotency"

type (
	Repository = domain.Repository
	Record     = domain.Record
	Status     = domain.Status
)

const (
	StatusInProgress = domain.StatusInProgress
	StatusSucceeded  = domain.StatusSucceeded
	StatusFailed     = domain.StatusFailed
)

// ScopeFor derives the scope from face/resource, trusted organization ID and
// authenticated user or client ID (规范 4.9.1).
func ScopeFor(resource, organizationID, subject string) string {
	return domain.ScopeFor(resource, organizationID, subject)
}

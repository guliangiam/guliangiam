package faceidsessions

import (
	"context"
	"time"
)

// Repository defines the interface for Face ID session persistence.
type Repository interface {
	GetBySessionID(ctx context.Context, sessionID string) (*Session, error)
	Create(ctx context.Context, session *Session) error
	Update(ctx context.Context, session *Session) error
	// RecordFailedAttempt atomically reserves and counts one failed verification.
	// It returns false without writing when the session is missing, verified,
	// expired, or has already reached maxAttempts. The database predicate and
	// increment are one statement so concurrent failures cannot exceed the limit.
	RecordFailedAttempt(ctx context.Context, sessionID string, now time.Time, maxAttempts int) (bool, error)
	// ConsumeVerified deletes a verified session exactly once; a second caller
	// gets a conflict instead of a second token pair.
	ConsumeVerified(ctx context.Context, sessionID string) error
	DeleteBySessionID(ctx context.Context, sessionID string) error
	DeleteExpired(ctx context.Context) (int64, error)
}

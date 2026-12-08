package auth

import (
	"context"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// rotateSessionIssuance builds a fresh session row from an existing one and
// attaches a new external cookie credential. It returns both the internal ID
// (for audit/CAS relations) and the one-time plaintext (for Set-Cookie).
//
// The caller remains responsible for creating the row in the same transaction,
// revoking the old session, and writing audit/outbox events.
func rotateSessionIssuance(s *Service, old *sessiondomain.Session, now time.Time, expiresAt time.Time) (*sessiondomain.Session, string, error) {
	sessionID, err := s.UUIDGenerator.NewString()
	if err != nil {
		return nil, "", apperrors.NewInternal("generate rotated session id")
	}
	sid, err := newSessionSid()
	if err != nil {
		return nil, "", err
	}
	fresh := &sessiondomain.Session{
		ID:                  sessionID,
		Sid:                 sid,
		UserID:              old.UserID,
		Username:            old.Username,
		OrganizationID:      old.OrganizationID,
		OrganizationSlug:    old.OrganizationSlug,
		ApplicationID:       old.ApplicationID,
		ApplicationSlug:     old.ApplicationSlug,
		SessionState:        statusActive,
		DeviceInfo:          old.DeviceInfo,
		IPAddress:           old.IPAddress,
		UserAgent:           old.UserAgent,
		ExpiresAt:           expiresAt,
		CreatedAt:           now,
		LastSeenAt:          now,
		UpdatedAt:           now,
		Revision:            1,
		AuthenticationLevel: old.AuthenticationLevel,
		AssuranceLevel:      old.AssuranceLevel,
	}
	plaintext, err := sessiondomain.IssueCredential(fresh)
	if err != nil {
		return nil, "", err
	}
	return fresh, plaintext, nil
}

// createRotatedSession persists a fresh session inside tx.
func createRotatedSession(ctx context.Context, tx appuow.UnitOfWork, fresh *sessiondomain.Session) error {
	return tx.Sessions().Create(ctx, fresh)
}

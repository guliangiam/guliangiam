package auth

import (
	"context"
	"strings"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

const pushMfaAccessTokenPrefix = "gl_pat_"

const PushMfaCredentialKind = "push_pat"

func validatePushMfaBearerToken(rawToken string, token *tokendomain.Token, userID, organizationID string, now time.Time) bool {
	return token != nil && strings.HasPrefix(rawToken, pushMfaAccessTokenPrefix) &&
		strings.HasPrefix(token.TokenPrefix, pushMfaAccessTokenPrefix) &&
		token.UserID == userID && userID != "" && token.OrganizationID == organizationID && organizationID != "" &&
		token.ApplicationID != "" && !token.IsRevoked() && token.ExpiresAt.After(now)
}

type PushMfaBearerSession struct {
	UserID           string
	Username         string
	OrganizationID   string
	OrganizationSlug string
	ApplicationID    string
}

func (s *Service) ResolvePushMfaBearerSession(ctx context.Context, rawToken string, now time.Time) (*PushMfaBearerSession, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" || !strings.HasPrefix(rawToken, pushMfaAccessTokenPrefix) || s.UOW == nil {
		return nil, apperrors.NewUnauthorized("authentication required")
	}
	var result *PushMfaBearerSession
	err := s.UOW.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
		if tx.Tokens() == nil || tx.Users() == nil {
			return apperrors.NewUnauthorized("authentication required")
		}
		token, err := tx.Tokens().GetByTokenHash(ctx, platformcrypto.HashTokenValue(rawToken))
		if err != nil {
			if apperrors.FromError(err).Code == apperrors.CodeNotFound {
				return apperrors.NewUnauthorized("authentication required")
			}
			return err
		}
		if token == nil || !validatePushMfaBearerToken(rawToken, token, token.UserID, token.OrganizationID, now) {
			return apperrors.NewUnauthorized("authentication required")
		}
		user, err := tx.Users().GetByIDForOrganization(ctx, token.UserID, token.OrganizationID)
		if err != nil {
			if apperrors.FromError(err).Code == apperrors.CodeNotFound {
				return apperrors.NewUnauthorized("authentication required")
			}
			return err
		}
		if user == nil || user.Status != string(userdomain.UsersStateActive_State) || !user.CanLogin() {
			return apperrors.NewUnauthorized("authentication required")
		}
		username := strings.TrimSpace(user.Username)
		if username == "" {
			username = strings.TrimSpace(token.Username)
		}
		if username == "" {
			return apperrors.NewUnauthorized("authentication required")
		}
		result = &PushMfaBearerSession{
			UserID: user.ID, Username: username, OrganizationID: user.OrganizationID,
			OrganizationSlug: token.OrganizationSlug, ApplicationID: token.ApplicationID,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

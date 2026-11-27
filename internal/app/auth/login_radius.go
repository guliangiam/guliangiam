package auth

import (
	"context"
	"strings"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

type radiusLoginProof struct {
	challengeID string
	userID      string
	providerID  string
	username    string
	config      radiusProviderConfig
}

func (s *Service) preverifyRadiusLogin(ctx context.Context, command LoginCommand, now time.Time) (*radiusLoginProof, *mfaChallengeFailure, error) {
	if command.Passcode == "" || strings.TrimSpace(command.RecoveryCode) != "" {
		return nil, nil, nil
	}
	requestedType := strings.TrimSpace(command.MfaType)
	if requestedType != "" && requestedType != mfaTypeRadius {
		return nil, nil, nil
	}
	if strings.TrimSpace(command.ChallengeID) == "" && strings.TrimSpace(command.Password) == "" {
		return nil, nil, nil
	}

	var proof *radiusLoginProof
	var challenge *mfachallengedomain.Challenge
	err := s.UOW.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
		_, _, user, resolvedChallenge, err := s.resolveLoginContext(ctx, tx, command, now)
		if err != nil || resolvedChallenge == nil && strings.TrimSpace(command.ChallengeID) != "" {
			return err
		}
		challenge = resolvedChallenge
		methods := enabledVerifiedMfaMethods(user)
		if len(methods) == 0 || !requiresMfaVerification(now, user) {
			return nil
		}
		mfaType := resolveRequestedMfaType(command.MfaType, user.PreferredMfaType, methods)
		if mfaType != mfaTypeRadius || challenge != nil && challenge.FailedAttempts >= maxMfaAttempts {
			return nil
		}
		username := strings.TrimSpace(user.MfaRadiusUsername)
		providerID := strings.TrimSpace(user.MfaRadiusProvider)
		if username == "" {
			return apperrors.NewUnauthorized("radius mfa is not configured for the user")
		}
		if providerID == "" {
			return apperrors.NewUnauthorized("radius mfa provider is not configured for the user")
		}
		config, err := resolveRadiusProvider(ctx, tx, providerID, user.OrganizationID)
		if err != nil {
			return err
		}
		proof = &radiusLoginProof{
			userID: user.ID, providerID: providerID, username: username, config: config,
		}
		if challenge != nil {
			proof.challengeID = challenge.ID
		}
		return nil
	})
	if err != nil || proof == nil {
		return nil, nil, nil
	}

	if err := verifyRadiusCredentials(ctx, proof.config, proof.username, command.Passcode); err != nil {
		var failure *mfaChallengeFailure
		if challenge != nil {
			failure = mfaFailureOf(challenge, mfaTypeRadius, now)
			recordMfaFailure(challenge, now)
		}
		return nil, failure, err
	}
	return proof, nil, nil
}

func verifyRadiusLoginProof(ctx context.Context, tx appuow.UnitOfWork, proof *radiusLoginProof, user *userdomain.User, challenge *mfachallengedomain.Challenge) error {
	if proof == nil || proof.userID != user.ID {
		return apperrors.NewUnauthorized("radius mfa proof is missing")
	}
	challengeID := ""
	if challenge != nil {
		challengeID = challenge.ID
	}
	if proof.challengeID != challengeID || proof.providerID != strings.TrimSpace(user.MfaRadiusProvider) || proof.username != strings.TrimSpace(user.MfaRadiusUsername) {
		return apperrors.NewUnauthorized("radius mfa configuration changed")
	}
	current, err := resolveRadiusProvider(ctx, tx, proof.providerID, user.OrganizationID)
	if err != nil {
		return err
	}
	if current != proof.config {
		return apperrors.NewUnauthorized("radius mfa provider configuration changed")
	}
	return nil
}

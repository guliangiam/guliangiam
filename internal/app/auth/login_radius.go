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

var errRadiusProofRequired = apperrors.NewInvalidArgument("radius mfa proof is required")

type radiusLoginMethodProof struct {
	ID         string
	MethodType string
	Enabled    bool
	Verified   bool
}

type radiusLoginProof struct {
	organizationID      string
	applicationID       string
	challengeID         string
	userID              string
	providerID          string
	username            string
	config              radiusProviderConfig
	method              radiusLoginMethodProof
	preferredMfaType    string
	mfaRememberDeadline *time.Time
	reservationRevision int64
	reservedAttempts    int
}

func (p *radiusLoginProof) credentialProof() *loginCredentialProof {
	return &loginCredentialProof{
		organizationID: p.organizationID,
		applicationID:  p.applicationID,
		userID:         p.userID,
		challengeID:    p.challengeID,
	}
}

func radiusLoginMethodSnapshot(user *userdomain.User) (radiusLoginMethodProof, bool) {
	for _, method := range user.MfaMethods {
		if method.MethodType == mfaTypeRadius && method.Enabled && method.Verified {
			return radiusLoginMethodProof{
				ID:         method.ID,
				MethodType: method.MethodType,
				Enabled:    method.Enabled,
				Verified:   method.Verified,
			}, true
		}
	}
	return radiusLoginMethodProof{}, false
}

func cloneMfaRememberDeadline(deadline *time.Time) *time.Time {
	if deadline == nil {
		return nil
	}
	cloned := *deadline
	return &cloned
}

func verifyRadiusLoginState(proof *radiusLoginProof, command LoginCommand, user *userdomain.User, now time.Time) error {
	if proof == nil {
		return apperrors.NewUnauthorized("radius mfa proof is missing")
	}
	method, ok := radiusLoginMethodSnapshot(user)
	if !ok || method != proof.method ||
		proof.preferredMfaType != user.PreferredMfaType ||
		!requiresMfaVerification(now, user) ||
		!sameMfaRememberDeadline(user.MfaRememberDeadline, proof.mfaRememberDeadline) {
		return apperrors.NewUnauthorized("radius mfa configuration changed")
	}
	methods := enabledVerifiedMfaMethods(user)
	if resolveRequestedMfaType(command.MfaType, user.PreferredMfaType, methods) != mfaTypeRadius {
		return apperrors.NewUnauthorized("radius mfa configuration changed")
	}
	return nil
}

func sameMfaRememberDeadline(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.Equal(*right)
}

func (s *Service) preverifyRadiusLogin(ctx context.Context, command LoginCommand, firstFactorProof *loginCredentialProof, now time.Time) (*radiusLoginProof, *mfaChallengeFailure, error) {
	if firstFactorProof == nil {
		return nil, nil, apperrors.NewInternal("radius mfa first factor proof is missing")
	}
	if command.Passcode == "" || strings.TrimSpace(command.RecoveryCode) != "" {
		return nil, nil, nil
	}
	requestedType := strings.TrimSpace(command.MfaType)
	if requestedType != "" && requestedType != mfaTypeRadius {
		return nil, nil, nil
	}

	var proof *radiusLoginProof
	var challenge *mfachallengedomain.Challenge
	var failure *mfaChallengeFailure
	var err error
	for attempt := 0; ; attempt++ {
		proof = nil
		challenge = nil
		failure = nil
		err = s.UOW.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
			organization, application, user, resolvedChallenge, err := s.resolveLoginContext(ctx, tx, command, firstFactorProof, now)
			if err != nil || resolvedChallenge == nil && strings.TrimSpace(command.ChallengeID) != "" {
				return err
			}
			if err := checkLoginAdmission(ctx, tx, organization, application, user, now); err != nil {
				return err
			}
			if err := checkPaidUserSubscription(ctx, tx, user, now); err != nil {
				return err
			}
			challenge = resolvedChallenge
			methods := enabledVerifiedMfaMethods(user)
			if len(methods) == 0 || !requiresMfaVerification(now, user) {
				return nil
			}
			mfaType := resolveRequestedMfaType(command.MfaType, user.PreferredMfaType, methods)
			if mfaType != mfaTypeRadius {
				return nil
			}
			if challenge == nil {
				return apperrors.NewInvalidArgument("radius mfa requires challengeId")
			}
			if challenge.FailedAttempts >= maxMfaAttempts {
				failure = &mfaChallengeFailure{
					ChallengeID: challenge.ID,
					Now:         now,
					Exhausted:   true,
				}
				return apperrors.NewForbidden("too many failed MFA attempts, please start a new login")
			}
			username := strings.TrimSpace(user.MfaRadiusUsername)
			providerID := strings.TrimSpace(user.MfaRadiusProvider)
			if username == "" {
				return apperrors.NewUnauthorized("radius mfa is not configured for the user")
			}
			if providerID == "" {
				return apperrors.NewUnauthorized("radius mfa provider is not configured for the user")
			}
			method, ok := radiusLoginMethodSnapshot(user)
			if !ok {
				return apperrors.NewUnauthorized("radius mfa configuration changed")
			}
			challenge.RecordFailure(now)
			challenge.Revision++
			if err := tx.MfaChallenges().Update(ctx, challenge); err != nil {
				return err
			}
			config, err := resolveRadiusProvider(ctx, tx, providerID, user.OrganizationID)
			if err != nil {
				return err
			}
			proof = &radiusLoginProof{
				organizationID:      organization.ID,
				applicationID:       application.ID,
				userID:              user.ID,
				challengeID:         challenge.ID,
				providerID:          providerID,
				username:            username,
				config:              config,
				method:              method,
				preferredMfaType:    user.PreferredMfaType,
				mfaRememberDeadline: cloneMfaRememberDeadline(user.MfaRememberDeadline),
				reservationRevision: challenge.Revision,
				reservedAttempts:    challenge.FailedAttempts,
			}
			return nil
		})
		if err == nil || attempt >= 2 || apperrors.FromError(err).Code != apperrors.CodeConflict {
			break
		}
	}
	if err != nil {
		return nil, failure, err
	}
	if proof == nil {
		return nil, nil, apperrors.NewUnauthorized("radius mfa configuration changed")
	}

	if err := verifyRadiusCredentials(ctx, proof.config, proof.username, command.Passcode); err != nil {
		failure := mfaFailureOf(challenge, mfaTypeRadius, now)
		if failure != nil {
			failure.AlreadyReserved = true
		}
		return nil, failure, err
	}
	return proof, nil, nil
}

func verifyRadiusLoginProof(ctx context.Context, tx appuow.UnitOfWork, proof *radiusLoginProof, user *userdomain.User, challenge *mfachallengedomain.Challenge) error {
	if proof == nil || challenge == nil || proof.userID != user.ID {
		return apperrors.NewUnauthorized("radius mfa proof is missing")
	}
	if proof.challengeID != challenge.ID || proof.providerID != strings.TrimSpace(user.MfaRadiusProvider) || proof.username != strings.TrimSpace(user.MfaRadiusUsername) {
		return apperrors.NewUnauthorized("radius mfa configuration changed")
	}
	if proof.reservedAttempts <= 0 || proof.reservedAttempts > maxMfaAttempts ||
		challenge.FailedAttempts != proof.reservedAttempts || challenge.Revision != proof.reservationRevision {
		return apperrors.NewUnauthorized("radius mfa attempt reservation changed")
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

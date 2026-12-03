package auth

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformoutbox "github.com/guliangiam/guliangiam/internal/platform/outbox"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

const (
	// PushMfaOutboxAggregateType routes post-commit push delivery to app/auth.
	PushMfaOutboxAggregateType = "mfa_push"
	pushMfaOutboxEventType     = "mfa.push.delivery.requested"
	pushMfaOutboxMaxAttempts   = 5
)

type pushMfaOutboxPayload struct {
	ChallengeID    string `json:"challengeId"`
	OrganizationID string `json:"organizationId"`
	UserID         string `json:"userId"`
	IPAddress      string `json:"ipAddress,omitempty"`
}

func pushMfaOutboxEventID(challengeID string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(PushMfaOutboxAggregateType+":"+challengeID)).String()
}

// enqueuePushMfaNotification persists the delivery intent in the business
// transaction. Provider credentials and receiver details are deliberately not
// copied into the payload; the handler reloads and revalidates them after commit.
func enqueuePushMfaNotification(ctx context.Context, tx appuow.UnitOfWork, challenge *mfachallengedomain.Challenge, user *userdomain.User, now time.Time, ipAddress string) error {
	payload, err := json.Marshal(pushMfaOutboxPayload{
		ChallengeID: challenge.ID, OrganizationID: challenge.OrganizationID,
		UserID: user.ID, IPAddress: ipAddress,
	})
	if err != nil {
		return apperrors.WrapInternal(err, "encode push mfa outbox payload")
	}
	organizationID := challenge.OrganizationID
	return tx.Outbox().Enqueue(ctx, &domainoutbox.OutboxEvent{
		ID: pushMfaOutboxEventID(challenge.ID), OrganizationID: &organizationID,
		AggregateType: PushMfaOutboxAggregateType, AggregateID: challenge.ID,
		EventType: pushMfaOutboxEventType, EventVersion: 1, Payload: payload,
		MaxAttempts: pushMfaOutboxMaxAttempts, AvailableAt: now,
	})
}

// PushMfaOutboxHandler delivers push MFA notifications only after the business
// transaction commits. Delivery is at-least-once: a crash after the provider
// accepts a notification but before the Worker marks the event successful can
// cause a redelivery. The stable event ID and pending-state check reduce stale
// sends but do not turn the external side effect into exactly-once delivery.
type PushMfaOutboxHandler struct {
	uow      appuow.UnitOfWork
	notifier PushNotifier
	clock    clock.Clock
	log      *slog.Logger
}

func NewPushMfaOutboxHandler(uow appuow.UnitOfWork, notifier PushNotifier, clockProvider clock.Clock, logger *slog.Logger) platformoutbox.DeliveryHandler {
	if clockProvider == nil {
		clockProvider = clock.SystemClock{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &PushMfaOutboxHandler{uow: uow, notifier: notifier, clock: clockProvider, log: logger}
}

func (h *PushMfaOutboxHandler) Handle(ctx context.Context, item *platformoutbox.OutboxItem) error {
	if item == nil {
		return platformoutbox.Permanent(apperrors.NewInvalidArgument("push mfa outbox item is nil"))
	}
	var event pushMfaOutboxPayload
	if err := json.Unmarshal(item.Payload, &event); err != nil {
		return platformoutbox.Permanent(apperrors.WrapInternalf(err, "parse push mfa outbox payload"))
	}
	event.ChallengeID = strings.TrimSpace(event.ChallengeID)
	event.OrganizationID = strings.TrimSpace(event.OrganizationID)
	event.UserID = strings.TrimSpace(event.UserID)
	if event.ChallengeID == "" || event.OrganizationID == "" || event.UserID == "" ||
		item.AggregateType != PushMfaOutboxAggregateType || item.AggregateID != event.ChallengeID ||
		item.EventType != pushMfaOutboxEventType || item.OrganizationID == nil || *item.OrganizationID != event.OrganizationID {
		return platformoutbox.Permanent(apperrors.NewInvalidArgument("push mfa outbox payload binding is invalid"))
	}

	var (
		challenge *mfachallengedomain.Challenge
		user      *userdomain.User
		config    pushProviderConfig
		ready     bool
	)
	err := h.uow.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
		var loadErr error
		challenge, loadErr = tx.MfaChallenges().GetByID(ctx, event.ChallengeID)
		if loadErr != nil {
			if apperrors.FromError(loadErr).Code == apperrors.CodeNotFound {
				// Login already consumed it, or it was removed: nothing to send.
				return nil
			}
			return loadErr
		}
		if challenge.OrganizationID != event.OrganizationID || challenge.UserID != event.UserID {
			return platformoutbox.Permanent(apperrors.NewInvalidArgument("push mfa challenge tenant binding changed"))
		}
		if challenge.State != mfachallengedomain.StatePushPending || !challenge.ExpiresAt.After(h.clock.Now()) {
			// Approved, rejected, expired, or otherwise no longer pending.
			return nil
		}
		if challenge.MethodType != mfaTypePush {
			return platformoutbox.Permanent(apperrors.NewInvalidArgument("push mfa challenge method is invalid"))
		}
		user, loadErr = tx.Users().GetByIDForOrganization(ctx, event.UserID, event.OrganizationID)
		if loadErr != nil {
			return loadErr
		}
		if user == nil || user.Status != string(userdomain.UsersStateActive_State) || !user.CanLogin() || !user.MfaPushEnabled {
			return nil
		}
		receiver := strings.TrimSpace(user.MfaPushReceiver)
		providerID := strings.TrimSpace(user.MfaPushProvider)
		if receiver == "" || providerID == "" {
			return platformoutbox.Permanent(apperrors.NewInvalidArgument("push mfa receiver or provider is not configured"))
		}
		config, loadErr = resolvePushProvider(ctx, tx, providerID, event.OrganizationID)
		if loadErr == nil {
			ready = true
		}
		return loadErr
	})
	if err != nil {
		return classifyPushMfaDeliveryError(err)
	}
	// Missing/terminal/expired challenges are acknowledged without sending.
	if !ready || challenge == nil || user == nil || challenge.State != mfachallengedomain.StatePushPending || !challenge.ExpiresAt.After(h.clock.Now()) {
		return nil
	}
	err = h.uow.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
		current, loadErr := tx.MfaChallenges().GetByID(ctx, event.ChallengeID)
		if loadErr != nil {
			if apperrors.FromError(loadErr).Code == apperrors.CodeNotFound {
				ready = false
				return nil
			}
			return loadErr
		}
		if current.OrganizationID != event.OrganizationID || current.UserID != event.UserID ||
			current.MethodType != mfaTypePush || current.Revision != challenge.Revision ||
			current.State != mfachallengedomain.StatePushPending || !current.ExpiresAt.After(h.clock.Now()) {
			ready = false
			return nil
		}
		currentUser, loadErr := tx.Users().GetByIDForOrganization(ctx, event.UserID, event.OrganizationID)
		if loadErr != nil {
			return loadErr
		}
		if currentUser == nil || currentUser.Status != string(userdomain.UsersStateActive_State) || !currentUser.CanLogin() ||
			!currentUser.MfaPushEnabled || strings.TrimSpace(currentUser.MfaPushReceiver) == "" {
			ready = false
			return nil
		}
		currentProviderID := strings.TrimSpace(currentUser.MfaPushProvider)
		if currentProviderID == "" {
			ready = false
			return nil
		}
		currentConfig, loadErr := resolvePushProvider(ctx, tx, currentProviderID, event.OrganizationID)
		if loadErr != nil {
			return loadErr
		}
		challenge, user, config = current, currentUser, currentConfig
		return nil
	})
	if err != nil {
		return classifyPushMfaDeliveryError(err)
	}
	if !ready {
		return nil
	}
	if h.notifier == nil {
		return apperrors.NewUnavailable("push mfa notifier is not configured")
	}

	notification := BuildMfaPushNotification(MfaPushNotificationParams{
		LoginTime: challenge.CreatedAt, IPAddress: event.IPAddress, ActionType: "sign-in",
	})
	if err := h.notifier.Send(ctx, config.providerType, config, strings.TrimSpace(user.MfaPushReceiver), notification.Title, notification.Body); err != nil {
		code := pushMfaErrorCode(err)
		h.log.WarnContext(ctx, "push mfa outbox delivery failed", "challenge_id", challenge.ID, "error_code", code)
		return sanitizePushMfaDeliveryError(err)
	}
	return nil
}

func pushMfaErrorCode(err error) apperrors.Code {
	var appErr *apperrors.Error
	if stderrors.As(err, &appErr) && appErr != nil {
		return appErr.Code
	}
	return apperrors.CodeInternal
}

func sanitizePushMfaDeliveryError(err error) error {
	code := pushMfaErrorCode(err)
	permanent := platformoutbox.IsPermanent(err)
	switch code {
	case apperrors.CodeInvalidArgument, apperrors.CodeUnimplemented:
		permanent = true
	}
	var appErr *apperrors.Error
	if stderrors.As(err, &appErr) && appErr != nil {
		switch appErr.Meta["providerStatus"] {
		case 400, 401, 403, 404:
			permanent = true
		}
	}
	message := "push mfa delivery failed"
	if permanent {
		message = "push mfa delivery rejected"
	}
	sanitized := apperrors.New(code, message)
	if permanent {
		return platformoutbox.Permanent(sanitized)
	}
	return sanitized
}

func classifyPushMfaDeliveryError(err error) error {
	if platformoutbox.IsPermanent(err) {
		return err
	}
	switch pushMfaErrorCode(err) {
	case apperrors.CodeNotFound, apperrors.CodeUnauthorized, apperrors.CodeInvalidArgument, apperrors.CodeUnimplemented:
		return platformoutbox.Permanent(err)
	default:
		return apperrors.WrapInternal(err, "load push mfa delivery context")
	}
}

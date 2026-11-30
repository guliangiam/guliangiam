package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	applications "github.com/guliangiam/guliangiam/internal/domain/applications"
	lockoutattempts "github.com/guliangiam/guliangiam/internal/domain/lockoutattempts"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	qrmock "github.com/guliangiam/guliangiam/internal/domain/qrcodesessions/mock"
	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	subscriptiondomain "github.com/guliangiam/guliangiam/internal/domain/subscriptions"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	webauthndomain "github.com/guliangiam/guliangiam/internal/domain/webauthn"
	webauthnmock "github.com/guliangiam/guliangiam/internal/domain/webauthn/mock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type channelSubscriptionRepository struct {
	subscriptiondomain.Repository
	items []*subscriptiondomain.Subscription
}

func (r *channelSubscriptionRepository) List(_ context.Context, query subscriptiondomain.ListQuery) ([]*subscriptiondomain.Subscription, int64, error) {
	var out []*subscriptiondomain.Subscription
	for _, item := range r.items {
		if item.User == query.User && (query.State == nil || item.State == *query.State) {
			out = append(out, item)
		}
	}
	return out, int64(len(out)), nil
}

type channelSessionRepository struct {
	loginTestSessionRepository
	revokeErr error
	onCreate  func()
	onRevoke  func()
}

func (r *channelSessionRepository) Create(ctx context.Context, session *sessiondomain.Session) error {
	if err := r.loginTestSessionRepository.Create(ctx, session); err != nil {
		return err
	}
	if r.onCreate != nil {
		r.onCreate()
	}
	return nil
}

func (r *channelSessionRepository) Revoke(ctx context.Context, id string, at time.Time) error {
	if err := r.loginTestSessionRepository.Revoke(ctx, id, at); err != nil {
		return err
	}
	if r.onRevoke != nil {
		r.onRevoke()
	}
	return r.revokeErr
}

type channelRollbackWebAuthnRepository struct {
	webauthndomain.Repository
	signCount int64
	updates   []int64
}

func (r *channelRollbackWebAuthnRepository) UpdateSignCount(_ context.Context, _ string, count int64) error {
	return r.UpdateSignCountForActiveOwner(context.Background(), "", "", count)
}

func (r *channelRollbackWebAuthnRepository) UpdateSignCountForActiveOwner(_ context.Context, _ string, _ string, count int64) error {
	r.signCount = count
	r.updates = append(r.updates, count)
	return nil
}

type channelRollbackUnitOfWork struct {
	*loginTestUnitOfWork
	sessions    *channelSessionRepository
	credentials *channelRollbackWebAuthnRepository
}

func (u *channelRollbackUnitOfWork) Sessions() sessiondomain.Repository {
	return u.sessions
}

func (u *channelRollbackUnitOfWork) WebAuthnCredentials() webauthndomain.Repository {
	if u.credentials != nil {
		return u.credentials
	}
	return u.loginTestUnitOfWork.WebAuthnCredentials()
}

func (u *channelRollbackUnitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	sessions := make(map[string]*sessiondomain.Session, len(u.sessions.sessions))
	for id, session := range u.sessions.sessions {
		sessions[id] = session
	}
	revoked := append([]string(nil), u.sessions.revoked...)
	var signCount int64
	if u.credentials != nil {
		signCount = u.credentials.signCount
	}
	if err := fn(ctx, u); err != nil {
		u.sessions.sessions = sessions
		u.sessions.revoked = revoked
		if u.credentials != nil {
			u.credentials.signCount = signCount
		}
		return err
	}
	return nil
}

func TestSessionChannelsRecheckAdmissionAndEntitlementAtIssuance(t *testing.T) {
	for _, boundary := range []string{"qrcode_exchange", "webauthn"} {
		for _, tc := range []struct {
			name     string
			mutate   func(*userdomain.User, *applications.Application, *loginTestOrgRepository, *loginTestUnitOfWork)
			wantCode apperrors.Code
		}{
			{name: "user_disabled", mutate: func(u *userdomain.User, _ *applications.Application, _ *loginTestOrgRepository, _ *loginTestUnitOfWork) {
				u.Status = "disabled"
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "user_forbidden", mutate: func(u *userdomain.User, _ *applications.Application, _ *loginTestOrgRepository, _ *loginTestUnitOfWork) {
				u.IsForbidden = true
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "organization_disabled", mutate: func(_ *userdomain.User, _ *applications.Application, org *loginTestOrgRepository, _ *loginTestUnitOfWork) {
				org.orgs[testOrgSlug].DisableSignin = true
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "application_disabled", mutate: func(_ *userdomain.User, app *applications.Application, _ *loginTestOrgRepository, _ *loginTestUnitOfWork) {
				app.DisableSignin = true
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "application_tag_mismatch", mutate: func(u *userdomain.User, app *applications.Application, _ *loginTestOrgRepository, _ *loginTestUnitOfWork) {
				u.Tag = "employee"
				app.Tags = []string{"contractor"}
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "account_locked", mutate: func(_ *userdomain.User, _ *applications.Application, _ *loginTestOrgRepository, uow *loginTestUnitOfWork) {
				until := time.Now().Add(time.Hour)
				uow.lockoutAttempt.attempts = map[string]*lockoutattempts.Attempt{testUserID: {LockedUntil: &until}}
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "paid_entitlement_expired", mutate: func(u *userdomain.User, _ *applications.Application, _ *loginTestOrgRepository, uow *loginTestUnitOfWork) {
				u.UserType = "paid-user"
				uow.subscriptionRepo = &channelSubscriptionRepository{items: []*subscriptiondomain.Subscription{{User: u.ID, State: subscriptiondomain.StateExpired}}}
			}, wantCode: apperrors.CodeForbidden},
		} {
			t.Run(boundary+"/"+tc.name, func(t *testing.T) {
				ctrl := gomock.NewController(t)
				org := newTestOrg()
				user := newTestUser()
				app := newTestApp()
				consoleApp := defaultConsoleApp(org.ID, org.Slug)
				uow := newTestUow(org, user, app)
				uow.appRepo.apps[consoleApp.ID] = consoleApp
				targetApp := app
				if boundary == "webauthn" {
					targetApp = consoleApp
				}
				tc.mutate(user, targetApp, uow.orgRepo, uow)
				sessions := &loginTestSessionRepository{}
				uow.sessRepo = sessions
				svc := newTestService(uow)
				evaluator := &channelRiskEvaluator{decision: "allow"}
				svc.RiskEvaluator = evaluator

				var err error
				var sessionID string
				if boundary == "qrcode_exchange" {
					qrRepo := qrmock.NewMockRepository(ctrl)
					confirmed := sessionForQrRisk(user, org.ID)
					qrRepo.EXPECT().GetByCodeID(gomock.Any(), confirmed.CodeID).Return(confirmed, nil)
					qrRepo.EXPECT().UpdateStatus(gomock.Any(), gomock.Any()).Return(nil)
					uow.qrRepo = qrRepo
					_, sessionID, err = svc.ExchangeQRCode(context.Background(), ExchangeQRCodeCommand{CodeID: confirmed.CodeID, PreviousSessionID: "previous-session"})
				} else {
					challenge := "server-issued-challenge"
					clientData, authData, signature, coseKey := signWebAuthnAssertion(t, org.Slug, challenge, 1)
					credential := activeCredential(user.ID, coseKey)
					credentialRepo := webauthnmock.NewMockRepository(ctrl)
					if tc.name != "user_disabled" && tc.name != "user_forbidden" && tc.name != "organization_disabled" {
						stubIssuedChallenge(t, credentialRepo, webauthndomain.CeremonyTypeAuthentication, challenge, user.ID, org.Slug)
					}
					credentialRepo.EXPECT().GetByCredentialID(gomock.Any(), credential.CredentialID).Return(credential, nil).AnyTimes().AnyTimes()
					uow.webAuthnRepo = credentialRepo
					_, sessionID, err = svc.WebAuthnAuthenticationFinish(context.Background(), WebAuthnAuthenticationFinishCommand{
						OrganizationSlug: org.Slug, Username: user.Username, ChallengeID: testChallengeID,
						Challenge: challenge, CredentialID: base64.RawURLEncoding.EncodeToString(credential.CredentialID),
						ClientDataJSON: clientData, AuthenticatorData: authData, Signature: signature, PreviousSessionID: "previous-session",
					})
				}
				require.Error(t, err)
				wantCode := tc.wantCode
				if boundary == "webauthn" && (tc.name == "user_disabled" || tc.name == "user_forbidden" || tc.name == "organization_disabled" || tc.name == "application_disabled") {
					wantCode = apperrors.CodeForbidden
				}
				assert.Equal(t, wantCode, apperrors.FromError(err).Code)
				assert.Empty(t, sessionID)
				assert.Empty(t, sessions.sessions)
				assert.Empty(t, sessions.revoked)
				assert.Empty(t, evaluator.commands, "admission must run before risk and any issuance side effect")
			})
		}
	}
}

func TestQRCodeScanRechecksAdmissionBeforeBinding(t *testing.T) {
	for _, boundary := range []string{"authenticated", "anonymous"} {
		for _, tc := range []struct {
			name     string
			mutate   func(*userdomain.User, *applications.Application, *orgdomain.Organization, *loginTestUnitOfWork)
			wantCode apperrors.Code
		}{
			{name: "organization_disabled", mutate: func(_ *userdomain.User, _ *applications.Application, org *orgdomain.Organization, _ *loginTestUnitOfWork) {
				org.DisableSignin = true
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "application_disabled", mutate: func(_ *userdomain.User, app *applications.Application, _ *orgdomain.Organization, _ *loginTestUnitOfWork) {
				app.DisableSignin = true
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "application_tag_mismatch", mutate: func(user *userdomain.User, app *applications.Application, _ *orgdomain.Organization, _ *loginTestUnitOfWork) {
				user.Tag = "employee"
				app.Tags = []string{"contractor"}
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "application_organization_mismatch", mutate: func(_ *userdomain.User, app *applications.Application, _ *orgdomain.Organization, _ *loginTestUnitOfWork) {
				app.OrganizationID = "another-organization"
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "user_disabled", mutate: func(user *userdomain.User, _ *applications.Application, _ *orgdomain.Organization, _ *loginTestUnitOfWork) {
				user.Status = "disabled"
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "user_forbidden", mutate: func(user *userdomain.User, _ *applications.Application, _ *orgdomain.Organization, _ *loginTestUnitOfWork) {
				user.IsForbidden = true
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "account_locked", mutate: func(_ *userdomain.User, _ *applications.Application, _ *orgdomain.Organization, uow *loginTestUnitOfWork) {
				until := time.Now().Add(time.Hour)
				uow.lockoutAttempt.attempts = map[string]*lockoutattempts.Attempt{testUserID: {LockedUntil: &until}}
			}, wantCode: apperrors.CodeUnauthorized},
			{name: "paid_entitlement_expired", mutate: func(user *userdomain.User, _ *applications.Application, _ *orgdomain.Organization, uow *loginTestUnitOfWork) {
				user.UserType = "paid-user"
				uow.subscriptionRepo = &channelSubscriptionRepository{items: []*subscriptiondomain.Subscription{{User: user.ID, State: subscriptiondomain.StateExpired}}}
			}, wantCode: apperrors.CodeForbidden},
		} {
			if boundary == "anonymous" && (tc.name == "user_disabled" || tc.name == "user_forbidden" || tc.name == "account_locked" || tc.name == "paid_entitlement_expired") {
				continue
			}
			t.Run(boundary+"/"+tc.name, func(t *testing.T) {
				ctrl := gomock.NewController(t)
				org := newTestOrg()
				user := newTestUser()
				app := newTestApp()
				users := newQRTestUserRepository(user)
				sessions := &loginTestSessionRepository{}
				uow := &loginTestUnitOfWork{
					orgRepo:        newQRTestOrgRepository(org),
					userRepo:       users,
					appRepo:        &loginTestAppRepository{apps: map[string]*applications.Application{app.ID: app}},
					qrRepo:         qrmock.NewMockRepository(ctrl),
					sessRepo:       sessions,
					lockoutAttempt: &loginTestLockoutAttemptRepository{},
				}
				tc.mutate(user, app, org, uow)
				uow.qrRepo.(*qrmock.MockRepository).EXPECT().GetByCode(gomock.Any(), testQRCode).Return(newQRLoginSession(), nil)
				svc := newTestService(uow)
				evaluator := &channelRiskEvaluator{decision: "allow"}
				svc.RiskEvaluator = evaluator

				command := ScanQRCodeCommand{Code: testQRCode, Username: "newcomer"}
				if boundary == "authenticated" {
					command.ScannerUsername = user.Username
					command.ScannerOrganizationID = org.ID
				}
				_, sessionID, err := svc.ScanQRCode(context.Background(), command)
				require.Error(t, err)
				assert.Equal(t, tc.wantCode, apperrors.FromError(err).Code)
				assert.Empty(t, sessionID)
				assert.Empty(t, sessions.sessions)
				assert.Empty(t, users.created)
				assert.Empty(t, evaluator.commands, "admission must run before risk and any binding side effect")
			})
		}
	}
}

func TestSessionChannelsRollBackIssuedSessionWhenPreviousSessionRevokeFails(t *testing.T) {
	for _, boundary := range []string{"qrcode_exchange", "webauthn"} {
		t.Run(boundary, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			org := newTestOrg()
			user := newTestUser()
			app := newTestApp()
			uow := newTestUow(org, user, app)
			consoleApp := defaultConsoleApp(org.ID, org.Slug)
			uow.appRepo.apps[consoleApp.ID] = consoleApp
			sessions := &channelSessionRepository{revokeErr: errors.New("revoke unavailable")}
			uow.sessRepo = &sessions.loginTestSessionRepository
			rollbackUOW := &channelRollbackUnitOfWork{loginTestUnitOfWork: uow, sessions: sessions}
			svc := newTestService(uow)
			svc.UOW = rollbackUOW
			svc.RiskEvaluator = &channelRiskEvaluator{decision: "allow"}

			var err error
			var sessionID string
			var credentials *channelRollbackWebAuthnRepository
			if boundary == "qrcode_exchange" {
				qrRepo := qrmock.NewMockRepository(ctrl)
				confirmed := sessionForQrRisk(user, org.ID)
				qrRepo.EXPECT().GetByCodeID(gomock.Any(), confirmed.CodeID).Return(confirmed, nil)
				qrRepo.EXPECT().UpdateStatus(gomock.Any(), gomock.Any()).Return(nil)
				uow.qrRepo = qrRepo
				_, sessionID, err = svc.ExchangeQRCode(context.Background(), ExchangeQRCodeCommand{CodeID: confirmed.CodeID, PreviousSessionID: "previous-session"})
			} else {
				challenge := "server-issued-challenge"
				clientData, authData, signature, coseKey := signWebAuthnAssertion(t, org.Slug, challenge, 1)
				credential := activeCredential(user.ID, coseKey)
				credentialRepo := webauthnmock.NewMockRepository(ctrl)
				stubIssuedChallenge(t, credentialRepo, webauthndomain.CeremonyTypeAuthentication, challenge, user.ID, org.Slug)
				credentialRepo.EXPECT().GetByCredentialID(gomock.Any(), credential.CredentialID).Return(credential, nil).AnyTimes()
				credentials = &channelRollbackWebAuthnRepository{Repository: credentialRepo, signCount: credential.SignCount}
				rollbackUOW.credentials = credentials
				uow.webAuthnRepo = credentialRepo
				_, sessionID, err = svc.WebAuthnAuthenticationFinish(context.Background(), WebAuthnAuthenticationFinishCommand{
					OrganizationSlug: org.Slug, Username: user.Username, ChallengeID: testChallengeID,
					Challenge: challenge, CredentialID: base64.RawURLEncoding.EncodeToString(credential.CredentialID),
					ClientDataJSON: clientData, AuthenticatorData: authData, Signature: signature, PreviousSessionID: "previous-session",
				})
			}
			require.ErrorContains(t, err, "revoke unavailable")
			assert.Empty(t, sessionID)
			assert.Empty(t, sessions.sessions, "session creation must roll back with the failed rotation")
			assert.Empty(t, sessions.revoked)
			if credentials != nil {
				assert.Equal(t, []int64{1}, credentials.updates)
				assert.Zero(t, credentials.signCount, "sign count must roll back with the failed rotation")
			}
		})
	}
}

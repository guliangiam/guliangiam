package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"

	"github.com/pquerna/otp/totp"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	actionsapp "github.com/guliangiam/guliangiam/internal/app/actions"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	applications "github.com/guliangiam/guliangiam/internal/domain/applications"
	qrcodedomain "github.com/guliangiam/guliangiam/internal/domain/qrcodesessions"
	qrmock "github.com/guliangiam/guliangiam/internal/domain/qrcodesessions/mock"
	recordsdomain "github.com/guliangiam/guliangiam/internal/domain/records"
	riskdomain "github.com/guliangiam/guliangiam/internal/domain/risk"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	webauthndomain "github.com/guliangiam/guliangiam/internal/domain/webauthn"
	webauthnmock "github.com/guliangiam/guliangiam/internal/domain/webauthn/mock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type actionsAuditOrderRepository struct {
	recordsdomain.Repository
	onCreate func()
}

func (r actionsAuditOrderRepository) Create(ctx context.Context, record *recordsdomain.Record) error {
	if record.Action == "actions.pre_login.denied" && r.onCreate != nil {
		r.onCreate()
	}
	return r.Repository.Create(ctx, record)
}

type actionsAuditOrderUOW struct {
	*loginTestUnitOfWork
	depth          int
	auditedInside  bool
	transactionLog []string
}

func (u *actionsAuditOrderUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	u.depth++
	u.transactionLog = append(u.transactionLog, "begin")
	defer func() {
		u.depth--
		u.transactionLog = append(u.transactionLog, "end")
	}()
	return fn(ctx, u)
}

func (u *actionsAuditOrderUOW) Records() recordsdomain.Repository {
	return actionsAuditOrderRepository{Repository: u.loginTestUnitOfWork.Records(), onCreate: func() {
		u.auditedInside = u.auditedInside || u.depth > 1
		u.transactionLog = append(u.transactionLog, "audit")
	}}
}

func TestActionsDenialAuditRunsAfterLoginTransactionRollback(t *testing.T) {
	ctrl := gomock.NewController(t)
	org, user, app := newTestOrg(), newTestUser(), newTestApp()
	uow := &actionsAuditOrderUOW{loginTestUnitOfWork: newTestUow(org, user, app)}
	uow.outboxRepo = &authTestOutboxRepository{}
	confirmed := sessionForQrRisk(user, org.ID)
	qrRepo := qrmock.NewMockRepository(ctrl)
	qrRepo.EXPECT().GetByCodeID(gomock.Any(), confirmed.CodeID).Return(confirmed, nil)
	qrRepo.EXPECT().UpdateStatus(gomock.Any(), gomock.Any()).Return(nil)
	uow.qrRepo = qrRepo
	svc := newTestService(uow)
	svc.UOW = uow
	svc.RiskEvaluator = &channelRiskEvaluator{decision: "allow"}
	svc.Actions = &fakeActionsDispatcher{results: map[string]*actionsapp.DispatchResult{
		"pre_login": denyResult("blocked by tenant policy"),
	}}

	_, sessionID, err := svc.ExchangeQRCode(context.Background(), ExchangeQRCodeCommand{CodeID: confirmed.CodeID})
	require.Error(t, err)
	assert.Empty(t, sessionID)
	assert.False(t, uow.auditedInside, "denial audit must not open a nested transaction while the caller holds the audit-chain lock: depth=%d log=%v", uow.depth, uow.transactionLog)
	assert.Equal(t, []string{"begin", "end", "begin", "audit", "end"}, uow.transactionLog)
	assertActionsDenyAudit(t, uow.outboxRepo.(*authTestOutboxRepository), "actions.pre_login.denied")
}

type channelRiskEvaluator struct {
	decision   string
	err        error
	onEvaluate func()
	commands   []riskdomain.LoginRiskCommand
}

func (e *channelRiskEvaluator) EvaluateAndRecordLoginRisk(_ context.Context, _ riskdomain.LoginRiskTx, command riskdomain.LoginRiskCommand) (riskdomain.LoginRiskResult, error) {
	if e.onEvaluate != nil {
		e.onEvaluate()
	}
	e.commands = append(e.commands, command)
	if e.err != nil {
		return riskdomain.LoginRiskResult{}, e.err
	}
	return riskdomain.LoginRiskResult{DecisionID: "decision-1", Decision: e.decision}, nil
}

func TestMfaRiskDenialPrecedesCallerAuditChainWrite(t *testing.T) {
	const secret = "JBSWY3DPEHPK3PXP"
	user := newTestUser(func(u *userdomain.User) {
		u.TotpSecret = secret
		u.PreferredMfaType = mfaTypeTotp
		u.MfaMethods = []userdomain.UserMfaMethod{{
			ID: "mfa-totp", UserID: testUserID, MethodType: mfaTypeTotp, Enabled: true, Verified: true,
		}}
	})
	uow := newTestUow(newTestOrg(), user, newTestApp())
	svc := newTestService(uow)
	var riskCalls int
	evaluator := &channelRiskEvaluator{decision: "deny"}
	svc.RiskEvaluator = evaluator
	evaluator.onEvaluate = func() {
		riskCalls++
		for _, record := range uow.AuditRecords() {
			require.NotContains(t, []string{"user.updated", "mfa.challenge.deleted"}, record.Action,
				"risk evidence must be persisted before the caller acquires the audit-chain lock")
		}
	}

	first, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: testOrgSlug, Username: testUsername, Password: testPassword, ApplicationID: testAppID,
	})
	require.NoError(t, err)
	require.NotEmpty(t, first.Response.ChallengeID)
	require.NotEmpty(t, first.Response.ChallengeID)
	code, err := totp.GenerateCode(secret, svc.Clock.Now())
	require.NoError(t, err)

	_, err = svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: testOrgSlug, Username: testUsername, ApplicationID: testAppID,
		ChallengeID: first.Response.ChallengeID, MfaType: mfaTypeTotp, Passcode: code,
	})
	require.Error(t, err)
	assert.Equal(t, 1, riskCalls)
	assert.Empty(t, uow.sessRepo.sessions)
}

func TestQRCodeSessionIssuanceRequiresRiskAllow(t *testing.T) {
	for _, boundary := range []string{"scan", "exchange"} {
		for _, tc := range []struct {
			name     string
			decision string
			err      error
			wantCode apperrors.Code
		}{
			{name: "allow", decision: "allow"},
			{name: "deny", decision: "deny", wantCode: apperrors.CodeUnauthorized},
			{name: "challenge", decision: "challenge", wantCode: apperrors.CodeUnauthorized},
			{name: "evaluator_error", err: errors.New("risk unavailable"), wantCode: apperrors.CodeUnavailable},
		} {
			t.Run(boundary+"/"+tc.name, func(t *testing.T) {
				ctrl := gomock.NewController(t)
				org := newTestOrg()
				user := newTestUser()
				evaluator := &channelRiskEvaluator{decision: tc.decision, err: tc.err}
				sessions := &loginTestSessionRepository{}
				svc := newTestService(&loginTestUnitOfWork{
					orgRepo:  newQRTestOrgRepository(org),
					userRepo: newQRTestUserRepository(user),
					appRepo:  &loginTestAppRepository{apps: map[string]*applications.Application{testAppID: newTestApp()}},
					sessRepo: sessions,
				})
				svc.RiskEvaluator = evaluator

				if boundary == "scan" {
					qrRepo := qrmock.NewMockRepository(ctrl)
					pending := sessionForQrRisk(user, org.ID)
					pending.Status = "pending"
					pending.UserID = ""
					pending.Username = ""
					qrRepo.EXPECT().GetByCode(gomock.Any(), testQRCode).Return(pending, nil)
					if tc.wantCode == "" {
						qrRepo.EXPECT().UpdateStatus(gomock.Any(), gomock.Any()).Return(nil)
					}
					users := newQRTestUserRepository()
					svc.UOW = &loginTestUnitOfWork{
						orgRepo:  newQRTestOrgRepository(org),
						userRepo: users,
						appRepo:  &loginTestAppRepository{apps: map[string]*applications.Application{testAppID: newTestApp()}},
						qrRepo:   qrRepo,
						sessRepo: sessions,
					}
					_, sessionID, err := svc.ScanQRCode(context.Background(), ScanQRCodeCommand{
						Code: testQRCode, Username: "new-guest", IPAddress: "203.0.113.8", UserAgent: "risk-agent",
					})
					assertQrRiskResult(t, err, tc.wantCode, sessionID)
					if tc.wantCode == "" {
						assert.NotEmpty(t, sessionID)
						assert.Len(t, users.created, 1)
					} else {
						assert.Empty(t, sessions.sessions)
						assert.Empty(t, users.created, "risk rejection must precede anonymous account creation")
					}
					require.Len(t, evaluator.commands, 1)
					command := evaluator.commands[0]
					assert.Equal(t, "qrcode", command.LoginChannel)
					assert.Equal(t, org.ID, command.OrganizationID)
					assert.Nil(t, command.UserID, "uncommitted registration identities cannot be referenced by independent rejection evidence")
					assert.Equal(t, testQRCode, command.Signals[fieldCode])
					assertRiskRequestMetadata(t, command)
					return
				}

				qrRepo := qrmock.NewMockRepository(ctrl)
				confirmed := sessionForQrRisk(user, org.ID)
				qrRepo.EXPECT().GetByCodeID(gomock.Any(), confirmed.CodeID).Return(confirmed, nil)
				qrRepo.EXPECT().UpdateStatus(gomock.Any(), gomock.Any()).Return(nil)
				if tc.wantCode == "" {
					qrRepo.EXPECT().DeleteByCodeID(gomock.Any(), confirmed.CodeID).Return(nil)
				}
				svc.UOW.(*loginTestUnitOfWork).qrRepo = qrRepo
				_, sessionID, err := svc.ExchangeQRCode(context.Background(), ExchangeQRCodeCommand{
					CodeID: confirmed.CodeID, PreviousSessionID: "previous-session", IPAddress: "203.0.113.8", UserAgent: "risk-agent",
				})
				assertQrRiskResult(t, err, tc.wantCode, sessionID)
				if tc.wantCode == "" {
					assert.NotEmpty(t, sessionID)
					assert.Equal(t, []string{"previous-session"}, sessions.revoked)
				} else {
					assert.Empty(t, sessions.sessions)
					assert.Empty(t, sessions.revoked)
				}
				require.Len(t, evaluator.commands, 1)
				command := evaluator.commands[0]
				assert.Equal(t, "qrcode", command.LoginChannel)
				assert.Equal(t, org.ID, command.OrganizationID)
				require.NotNil(t, command.UserID)
				assert.Equal(t, user.ID, *command.UserID)
				assert.Equal(t, confirmed.CodeID, command.Signals["code_id"])
				assertRiskRequestMetadata(t, command)
			})
		}
	}
}

func TestWebAuthnSessionIssuanceRequiresRiskAllow(t *testing.T) {
	for _, tc := range []struct {
		name     string
		decision string
		err      error
		wantCode apperrors.Code
	}{
		{name: "allow", decision: "allow"},
		{name: "deny", decision: "deny", wantCode: apperrors.CodeUnauthorized},
		{name: "challenge", decision: "challenge", wantCode: apperrors.CodeUnauthorized},
		{name: "evaluator_error", err: errors.New("risk unavailable"), wantCode: apperrors.CodeUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			org := newTestOrg()
			user := newTestUser()
			challenge := "server-issued-challenge"
			clientData, authData, signature, coseKey := signWebAuthnAssertion(t, org.Slug, challenge, 1)
			credential := activeCredential(user.ID, coseKey)
			credentialRepo := webauthnmock.NewMockRepository(ctrl)
			stubIssuedChallenge(t, credentialRepo, webauthndomain.CeremonyTypeAuthentication, challenge, user.ID, org.Slug)
			credentialRepo.EXPECT().GetByCredentialID(gomock.Any(), credential.CredentialID).Return(credential, nil).AnyTimes()
			if tc.wantCode == "" {
				credentialRepo.EXPECT().UpdateSignCountForActiveOwner(gomock.Any(), credential.ID, user.ID, int64(1)).Return(nil)
			}
			sessions := &loginTestSessionRepository{}
			evaluator := &channelRiskEvaluator{decision: tc.decision, err: tc.err}
			app := defaultConsoleApp(org.ID, org.Slug)
			svc := newTestService(&loginTestUnitOfWork{
				orgRepo:      newQRTestOrgRepository(org),
				appRepo:      &loginTestAppRepository{apps: map[string]*applications.Application{app.ID: app}},
				userRepo:     newQRTestUserRepository(user),
				sessRepo:     sessions,
				webAuthnRepo: credentialRepo,
			})
			svc.RiskEvaluator = evaluator

			_, sessionID, err := svc.WebAuthnAuthenticationFinish(context.Background(), WebAuthnAuthenticationFinishCommand{
				OrganizationSlug: org.Slug, Username: user.Username, ChallengeID: testChallengeID,
				Challenge: challenge, CredentialID: base64.RawURLEncoding.EncodeToString(credential.CredentialID),
				ClientDataJSON: clientData, AuthenticatorData: authData, Signature: signature,
				PreviousSessionID: "previous-session", IPAddress: "203.0.113.8", UserAgent: "risk-agent",
			})
			if tc.wantCode == "" {
				require.NoError(t, err)
				assert.NotEmpty(t, sessionID)
				assert.Equal(t, []string{"previous-session"}, sessions.revoked)
			} else {
				require.Error(t, err)
				assert.Equal(t, tc.wantCode, apperrors.FromError(err).Code)
				assert.Empty(t, sessionID)
				assert.Empty(t, sessions.sessions)
				assert.Empty(t, sessions.revoked)
			}
			require.Len(t, evaluator.commands, 1)
			command := evaluator.commands[0]
			assert.Equal(t, "webauthn", command.LoginChannel)
			assert.Equal(t, org.ID, command.OrganizationID)
			require.NotNil(t, command.UserID)
			assert.Equal(t, user.ID, *command.UserID)
			require.NotNil(t, command.IP)
			assert.Equal(t, "203.0.113.8", *command.IP)
			assert.Equal(t, "risk-agent", command.UserAgent)
		})
	}
}

func TestWebAuthnPreLoginActionsGateSessionIssuance(t *testing.T) {
	for _, tc := range []struct {
		name     string
		result   *actionsapp.DispatchResult
		err      error
		wantCode apperrors.Code
	}{
		{name: "allow", result: &actionsapp.DispatchResult{Allow: true}},
		{name: "deny", result: denyResult("blocked by tenant policy"), wantCode: apperrors.CodeUnauthorized},
		{name: "dispatch_error", err: errors.New("actions unavailable"), wantCode: apperrors.CodeUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			org := newTestOrg()
			user := newTestUser()
			challenge := "server-issued-challenge"
			clientData, authData, signature, coseKey := signWebAuthnAssertion(t, org.Slug, challenge, 1)
			credential := activeCredential(user.ID, coseKey)
			credentialRepo := webauthnmock.NewMockRepository(ctrl)
			stubIssuedChallenge(t, credentialRepo, webauthndomain.CeremonyTypeAuthentication, challenge, user.ID, org.Slug)
			credentialRepo.EXPECT().GetByCredentialID(gomock.Any(), credential.CredentialID).Return(credential, nil).AnyTimes()

			var order []string
			sessions := &channelSessionRepository{
				onCreate: func() { order = append(order, "session") },
				onRevoke: func() { order = append(order, "revoke") },
			}
			evaluator := &channelRiskEvaluator{
				decision: "allow",
				onEvaluate: func() {
					order = append(order, "risk")
				},
			}
			app := defaultConsoleApp(org.ID, org.Slug)
			outbox := &authTestOutboxRepository{}
			uow := newTestUow(org, user, app)
			uow.appRepo.apps = map[string]*applications.Application{app.ID: app}
			uow.outboxRepo = outbox
			uow.recordsRepo = &authTestRecordsRepository{}
			uow.webAuthnRepo = credentialRepo
			uow.sessRepo = &sessions.loginTestSessionRepository
			svc := newTestService(uow)
			svc.UOW = &channelRollbackUnitOfWork{loginTestUnitOfWork: uow, sessions: sessions}
			svc.RiskEvaluator = evaluator
			dispatcher := &orderedPreLoginActions{fakeActionsDispatcher: &fakeActionsDispatcher{
				results: map[string]*actionsapp.DispatchResult{"pre_login": tc.result},
				errs:    map[string]error{},
			}}
			if tc.err != nil {
				dispatcher.errs["pre_login"] = tc.err
			}
			dispatcher.before = func() { order = append(order, "pre_login") }
			svc.Actions = dispatcher
			if tc.wantCode == "" {
				credentialRepo.EXPECT().UpdateSignCountForActiveOwner(gomock.Any(), credential.ID, user.ID, int64(1)).DoAndReturn(
					func(context.Context, string, string, int64) error {
						order = append(order, "sign_count")
						return nil
					})
			}

			_, sessionID, err := svc.WebAuthnAuthenticationFinish(context.Background(), WebAuthnAuthenticationFinishCommand{
				OrganizationSlug: org.Slug, Username: user.Username, ChallengeID: testChallengeID,
				Challenge: challenge, CredentialID: base64.RawURLEncoding.EncodeToString(credential.CredentialID),
				ClientDataJSON: clientData, AuthenticatorData: authData, Signature: signature,
				PreviousSessionID: "previous-session", IPAddress: "203.0.113.8", UserAgent: "risk-agent",
			})
			require.Len(t, dispatcher.callsFor("pre_login"), 1)
			call := dispatcher.callsFor("pre_login")[0]
			assert.Equal(t, org.ID, call.orgID)
			assert.Equal(t, "webauthn", call.input["channel"])
			assert.Equal(t, app.ID, call.input["application_id"])
			assert.Equal(t, user.ID, call.input["user_id"])
			assert.Equal(t, "203.0.113.8", call.input["ip"])
			assert.Equal(t, "risk-agent", call.input["user_agent"])
			assert.NotContains(t, string(call.raw), challenge)
			assert.NotContains(t, string(call.raw), signature)

			if tc.wantCode == "" {
				require.NoError(t, err)
				assert.NotEmpty(t, sessionID)
				assert.Equal(t, []string{"risk", "pre_login", "sign_count", "session", "revoke"}, order)
				assert.Equal(t, []string{"previous-session"}, sessions.revoked)
				return
			}
			require.Error(t, err)
			assert.Equal(t, tc.wantCode, apperrors.FromError(err).Code)
			assert.Empty(t, sessionID)
			assert.Empty(t, sessions.sessions)
			assert.Empty(t, sessions.revoked)
			assert.Equal(t, []string{"risk", "pre_login"}, order)
			payload := assertActionsDenyAudit(t, outbox, "actions.pre_login.denied")
			if tc.err != nil {
				assert.Equal(t, "error", payload["outcome"])
			} else {
				assert.Equal(t, "denied", payload["outcome"])
				assert.Equal(t, []any{"blocked by tenant policy"}, payload["reasons"])
			}
		})
	}
}

type orderedPreLoginActions struct {
	*fakeActionsDispatcher
	before func()
}

func (f *orderedPreLoginActions) DispatchPreLogin(ctx context.Context, orgID string, input json.RawMessage) (*actionsapp.DispatchResult, error) {
	if f.before != nil {
		f.before()
	}
	return f.fakeActionsDispatcher.DispatchPreLogin(ctx, orgID, input)
}

func assertRiskRequestMetadata(t *testing.T, command riskdomain.LoginRiskCommand) {
	t.Helper()
	require.NotNil(t, command.IP)
	assert.Equal(t, "203.0.113.8", *command.IP)
	assert.Equal(t, "risk-agent", command.UserAgent)
}

func sessionForQrRisk(user *userdomain.User, organizationID string) *qrcodedomain.Session {
	return newQRLoginSession(func(session *qrcodedomain.Session) {
		session.OrganizationID = organizationID
		session.ApplicationID = testAppID
		session.Status = "confirmed"
		session.UserID = user.ID
		session.Username = user.Username
	})
}

func assertQrRiskResult(t *testing.T, err error, wantCode apperrors.Code, sessionID string) {
	t.Helper()
	if wantCode == "" {
		require.NoError(t, err)
	} else {
		require.Error(t, err)
		assert.Equal(t, wantCode, apperrors.FromError(err).Code)
		assert.Empty(t, sessionID)
	}
}

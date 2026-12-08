package auth

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	"github.com/guliangiam/guliangiam/internal/domain/applications"
	"github.com/guliangiam/guliangiam/internal/domain/castickets"
	faceidsessions "github.com/guliangiam/guliangiam/internal/domain/faceidsessions"
	lockoutattempts "github.com/guliangiam/guliangiam/internal/domain/lockoutattempts"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	subscriptiondomain "github.com/guliangiam/guliangiam/internal/domain/subscriptions"
	"github.com/guliangiam/guliangiam/internal/domain/users"
	webauthndomain "github.com/guliangiam/guliangiam/internal/domain/webauthn"
	webauthnmock "github.com/guliangiam/guliangiam/internal/domain/webauthn/mock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// loginBoundaryUnitOfWork proves that subscription admission runs through the
// transaction handle, rather than through the service's outer UoW.
type loginBoundaryUnitOfWork struct {
	*loginTestUnitOfWork
	inTransaction   bool
	subscriptionHit bool
}

func (u *loginBoundaryUnitOfWork) Subscriptions() subscriptiondomain.Repository {
	u.subscriptionHit = u.inTransaction
	return u.loginTestUnitOfWork.Subscriptions()
}

func (u *loginBoundaryUnitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	u.inTransaction = true
	defer func() { u.inTransaction = false }()
	return fn(ctx, u)
}

type loginAdmissionSubscriptionRepository struct {
	subscriptiondomain.Repository
	mu      sync.Mutex
	items   []*subscriptiondomain.Subscription
	calls   int
	queries []subscriptiondomain.ListQuery
}

func (r *loginAdmissionSubscriptionRepository) List(_ context.Context, q subscriptiondomain.ListQuery) ([]*subscriptiondomain.Subscription, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	r.queries = append(r.queries, q)
	var matched []*subscriptiondomain.Subscription
	for _, item := range r.items {
		if item.User != q.User || (q.State != nil && item.State != *q.State) {
			continue
		}
		matched = append(matched, item)
	}
	return matched, int64(len(matched)), nil
}

func TestCompleteFaceIDLogin_UnifiedAdmissionBeforeConsumption(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*users.User, *applications.Application, *loginTestUnitOfWork, time.Time)
	}{
		{name: "locked", mutate: func(_ *users.User, _ *applications.Application, uow *loginTestUnitOfWork, now time.Time) {
			lockedUntil := now.Add(time.Minute)
			uow.lockoutAttempt = &loginTestLockoutAttemptRepository{attempts: map[string]*lockoutattempts.Attempt{
				testUserID: {UserID: testUserID, Attempts: 5, LockedUntil: &lockedUntil},
			}}
		}},
		{name: "disabled", mutate: func(user *users.User, _ *applications.Application, _ *loginTestUnitOfWork, _ time.Time) {
			user.Status = "disabled"
		}},
		{name: "forbidden", mutate: func(user *users.User, _ *applications.Application, _ *loginTestUnitOfWork, _ time.Time) {
			user.IsForbidden = true
		}},
		{name: "organization_disabled", mutate: func(_ *users.User, _ *applications.Application, uow *loginTestUnitOfWork, _ time.Time) {
			uow.orgRepo = newQRTestOrgRepository(newTestOrg(func(org *orgdomain.Organization) { org.DisableSignin = true }))
		}},
		{name: "application_disabled", mutate: func(_ *users.User, app *applications.Application, _ *loginTestUnitOfWork, _ time.Time) {
			app.DisableSignin = true
		}},
		{name: "application_tag_mismatch", mutate: func(user *users.User, app *applications.Application, _ *loginTestUnitOfWork, _ time.Time) {
			user.Tag = "employee"
			app.Tags = []string{"contractor"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newTestUser(func(user *users.User) { user.IsVerified = true })
			org := newTestOrg()
			app := newTestApp()
			base := &loginTestUnitOfWork{
				orgRepo:  newQRTestOrgRepository(org),
				userRepo: newQRTestUserRepository(user),
				appRepo:  &loginTestAppRepository{apps: map[string]*applications.Application{app.ID: app}},
				sessRepo: &loginTestSessionRepository{},
			}
			tc.mutate(user, app, base, time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC))
			faceRepo := &loginTestFaceIDSessionRepository{}
			sessionID := newVerifiedFaceIDSession(faceRepo, user.ID)
			base.faceidRepo = faceRepo
			uow := &faceIDTransactionalTestUOW{loginBoundaryUnitOfWork: &loginBoundaryUnitOfWork{loginTestUnitOfWork: base}}
			svc := newTestService(uow)

			result, err := svc.CompleteFaceIDLogin(context.Background(), CompleteFaceIDLoginCommand{SessionID: sessionID, ApplicationID: app.ID})
			require.Error(t, err)
			assert.Nil(t, result)
			assert.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code)
			assert.Empty(t, base.sessRepo.sessions)
			assert.Contains(t, faceRepo.sessions, sessionID, "rolled-back admission must not consume the verified session")
		})
	}
}

// faceIDTransactionalTestUOW models rollback of the conditional delete when a
// later admission gate rejects. The real UoW provides this transaction boundary.
type faceIDTransactionalTestUOW struct {
	*loginBoundaryUnitOfWork
}

func (u *faceIDTransactionalTestUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	repo := u.faceidRepo.(*loginTestFaceIDSessionRepository)
	repo.mu.Lock()
	snapshot := make(map[string]*faceidsessions.Session, len(repo.sessions))
	for id, session := range repo.sessions {
		copy := *session
		snapshot[id] = &copy
	}
	consumed := len(repo.consumed)
	repo.mu.Unlock()
	err := u.loginBoundaryUnitOfWork.WithinTransaction(ctx, fn)
	if err != nil {
		repo.mu.Lock()
		repo.sessions = snapshot
		repo.consumed = repo.consumed[:consumed]
		repo.mu.Unlock()
	}
	return err
}

func TestCompleteFaceIDLogin_ConcurrentCompletionIssuesOneSession(t *testing.T) {
	faceRepo := &loginTestFaceIDSessionRepository{readBarrier: make(chan struct{})}
	sessionID := newVerifiedFaceIDSession(faceRepo, testUserID)
	services := make([]Service, 0, 2)
	for range 2 {
		user := newTestUser(func(user *users.User) { user.IsVerified = true })
		org := newTestOrg()
		app := newTestApp()
		services = append(services, newTestService(&loginTestUnitOfWork{
			orgRepo: newQRTestOrgRepository(org), userRepo: newQRTestUserRepository(user),
			appRepo:  &loginTestAppRepository{apps: map[string]*applications.Application{app.ID: app}},
			sessRepo: &loginTestSessionRepository{}, faceidRepo: faceRepo,
		}))
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, svc := range services {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := svc.CompleteFaceIDLogin(context.Background(), CompleteFaceIDLoginCommand{SessionID: sessionID, ApplicationID: testAppID})
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	successes := 0
	for err := range errs {
		if err == nil {
			successes++
		}
	}
	assert.Equal(t, 1, successes, "conditional consume inside the transaction must allow one issuer")
	faceRepo.mu.Lock()
	assert.Len(t, faceRepo.consumed, 1)
	assert.Empty(t, faceRepo.sessions)
	faceRepo.mu.Unlock()
}

func TestCompleteFaceIDLogin_AdmissionFailureCanBeRetriedAfterRemediation(t *testing.T) {
	user := newTestUser(func(user *users.User) { user.IsVerified = true })
	org := newTestOrg()
	app := newTestApp()
	faceRepo := &loginTestFaceIDSessionRepository{}
	sessionID := newVerifiedFaceIDSession(faceRepo, user.ID)
	sessRepo := &loginTestSessionRepository{}
	base := &loginTestUnitOfWork{
		orgRepo: newQRTestOrgRepository(org), userRepo: newQRTestUserRepository(user),
		appRepo:  &loginTestAppRepository{apps: map[string]*applications.Application{app.ID: app}},
		sessRepo: sessRepo, faceidRepo: faceRepo,
	}
	uow := &faceIDTransactionalTestUOW{loginBoundaryUnitOfWork: &loginBoundaryUnitOfWork{loginTestUnitOfWork: base}}
	svc := newTestService(uow)
	command := CompleteFaceIDLoginCommand{SessionID: sessionID, ApplicationID: app.ID}
	user.Status = "disabled"
	_, err := svc.CompleteFaceIDLogin(context.Background(), command)
	require.Error(t, err)
	assert.Empty(t, sessRepo.sessions)
	user.Status = "active"
	result, err := svc.CompleteFaceIDLogin(context.Background(), command)
	require.NoError(t, err, "rolled-back admission must leave the verified session usable")
	assert.NotNil(t, result)
	assert.Len(t, sessRepo.sessions, 1)
}

func TestCompleteFaceIDLogin_PaidEntitlementUsesSigningClock(t *testing.T) {
	user := newTestUser(func(user *users.User) { user.IsVerified = true; user.UserType = "paid-user" })
	org := newTestOrg()
	app := newTestApp()
	faceRepo := &loginTestFaceIDSessionRepository{}
	sessionID := newVerifiedFaceIDSession(faceRepo, user.ID)
	sessRepo := &loginTestSessionRepository{}
	expiresAt := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	subs := &loginAdmissionSubscriptionRepository{items: []*subscriptiondomain.Subscription{{
		User: user.ID, OrganizationID: org.ID, State: subscriptiondomain.StateActive, ExpireAt: &expiresAt,
	}}}
	base := &loginTestUnitOfWork{
		orgRepo: newQRTestOrgRepository(org), userRepo: newQRTestUserRepository(user),
		appRepo:  &loginTestAppRepository{apps: map[string]*applications.Application{app.ID: app}},
		sessRepo: sessRepo, faceidRepo: faceRepo, subscriptionRepo: subs,
	}
	uow := &faceIDTransactionalTestUOW{loginBoundaryUnitOfWork: &loginBoundaryUnitOfWork{loginTestUnitOfWork: base}}
	svc := newTestService(uow)
	command := CompleteFaceIDLoginCommand{SessionID: sessionID, ApplicationID: app.ID}
	_, err := svc.CompleteFaceIDLogin(context.Background(), command)
	require.Error(t, err, "entitlement expiring exactly at the injected signing instant is not active")
	assert.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)
	assert.Empty(t, sessRepo.sessions)
	expiresAt = expiresAt.Add(time.Nanosecond)
	result, err := svc.CompleteFaceIDLogin(context.Background(), command)
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Len(t, sessRepo.sessions, 1)
}

func TestCompleteFaceIDLogin_RejectsForeignOrganizationApplication(t *testing.T) {
	user := newTestUser(func(user *users.User) { user.IsVerified = true })
	org := newTestOrg()
	foreignApp := newTestApp(func(app *applications.Application) { app.OrganizationID = "foreign-org" })
	faceRepo := &loginTestFaceIDSessionRepository{}
	sessionID := newVerifiedFaceIDSession(faceRepo, user.ID)
	sessRepo := &loginTestSessionRepository{}
	svc := newFaceIDTestService(user, org, foreignApp, sessRepo, faceRepo)

	result, err := svc.CompleteFaceIDLogin(context.Background(), CompleteFaceIDLoginCommand{SessionID: sessionID, ApplicationID: foreignApp.ID})
	require.Error(t, err)
	assert.Nil(t, result)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
	assert.Empty(t, sessRepo.sessions)
	assert.Empty(t, faceRepo.consumed)
	assert.Contains(t, faceRepo.sessions, sessionID)
}

func TestPaidUserWithoutEntitlement_RejectedAtAlternativeLoginBoundaries(t *testing.T) {
	for _, channel := range []string{"qrcode", "faceid", "webauthn"} {
		t.Run(channel, func(t *testing.T) {
			user := newTestUser(func(user *users.User) {
				user.IsVerified = true
				user.UserType = "paid-user"
			})
			org := newTestOrg()
			app := newTestApp()
			subs := &loginAdmissionSubscriptionRepository{}
			sessRepo := &loginTestSessionRepository{}
			base := &loginTestUnitOfWork{
				orgRepo: newQRTestOrgRepository(org), userRepo: newQRTestUserRepository(user),
				appRepo:  &loginTestAppRepository{apps: map[string]*applications.Application{app.ID: app}},
				sessRepo: sessRepo, subscriptionRepo: subs,
			}
			uow := &loginBoundaryUnitOfWork{loginTestUnitOfWork: base}
			svc := newTestService(uow)
			var err error
			switch channel {
			case "qrcode":
				base.qrRepo = &qrExchangeRepository{session: newConfirmedQRExchangeSession()}
				_, _, err = svc.ExchangeQRCode(context.Background(), ExchangeQRCodeCommand{CodeID: "qr-session-001"})
			case "faceid":
				faceRepo := &loginTestFaceIDSessionRepository{}
				sessionID := newVerifiedFaceIDSession(faceRepo, user.ID)
				base.faceidRepo = faceRepo
				_, err = svc.CompleteFaceIDLogin(context.Background(), CompleteFaceIDLoginCommand{SessionID: sessionID, ApplicationID: app.ID})
			case "webauthn":
				ctrl := gomock.NewController(t)
				challenge := "paid-user-challenge"
				clientData, authData, signature, coseKey := signWebAuthnAssertion(t, org.Slug, challenge, 1)
				credential := activeCredential(user.ID, coseKey)
				credentialRepo := webauthnmock.NewMockRepository(ctrl)
				stubIssuedChallenge(t, credentialRepo, webauthndomain.CeremonyTypeAuthentication, challenge, user.ID, org.Slug)
				credentialRepo.EXPECT().GetByCredentialID(gomock.Any(), credential.CredentialID).Return(credential, nil)
				credentialRepo.EXPECT().UpdateSignCount(gomock.Any(), credential.ID, int64(1)).Return(nil).Times(0)
				base.webAuthnRepo = credentialRepo
				_, _, err = svc.WebAuthnAuthenticationFinish(context.Background(), WebAuthnAuthenticationFinishCommand{
					OrganizationSlug: org.Slug, Username: user.Username, ChallengeID: testChallengeID,
					Challenge: challenge, CredentialID: "Y3JlZGVudGlhbC1pZC0wMDE", Signature: signature,
					AuthenticatorData: authData, ClientDataJSON: clientData, ApplicationID: app.ID,
				})
			}
			require.Error(t, err)
			assert.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)
			assert.Empty(t, sessRepo.sessions, "denied entitlement must not create a session")
			assert.Positive(t, subs.calls)
			assert.True(t, uow.subscriptionHit, "subscription lookup must use the transaction handle")
			for _, query := range subs.queries {
				assert.Equal(t, user.ID, query.User)
			}
		})
	}
}

type loginSocialUserRepository struct {
	*loginTestUserRepository
	user *users.User
}

func (r loginSocialUserRepository) GetByProviderIdentity(context.Context, string, string) (*users.User, error) {
	return r.user, nil
}

type loginCredentialBoundaryUOW struct {
	*loginTestUnitOfWork
	providerRepo    providerdomain.Repository
	casRepo         castickets.Repository
	userRepo        users.Repository
	inTransaction   bool
	subscriptionHit bool
}

func (u *loginCredentialBoundaryUOW) Providers() providerdomain.Repository { return u.providerRepo }
func (u *loginCredentialBoundaryUOW) CASTickets() castickets.Repository    { return u.casRepo }
func (u *loginCredentialBoundaryUOW) Users() users.Repository {
	if u.userRepo != nil {
		return u.userRepo
	}
	return u.loginTestUnitOfWork.Users()
}
func (u *loginCredentialBoundaryUOW) Subscriptions() subscriptiondomain.Repository {
	u.subscriptionHit = u.inTransaction
	return u.loginTestUnitOfWork.Subscriptions()
}
func (u *loginCredentialBoundaryUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	u.inTransaction = true
	defer func() { u.inTransaction = false }()
	return fn(ctx, u)
}

func TestPaidUserEntitlement_OtherCredentialLoginBoundaries(t *testing.T) {
	originalExchange := exchangeSocialCode
	exchangeSocialCode = func(context.Context, SocialProviderConfig, string) (*SocialUserInfo, error) {
		return &SocialUserInfo{ID: "subject-1", Username: testUsername, Email: "testuser@example.com"}, nil
	}
	t.Cleanup(func() { exchangeSocialCode = originalExchange })

	for _, channel := range []string{"social", "kerberos", "cas"} {
		t.Run(channel, func(t *testing.T) {
			user := newTestUser(func(user *users.User) { user.UserType = "paid-user" })
			org := newTestOrg()
			app := newTestApp()
			sessRepo := &loginTestSessionRepository{}
			casRepo := &casTestTicketRepository{}
			expiresAt := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			subs := &loginAdmissionSubscriptionRepository{items: []*subscriptiondomain.Subscription{{
				User: user.ID, OrganizationID: org.ID, State: subscriptiondomain.StateActive, ExpireAt: &expiresAt,
			}}}
			base := newTestUow(org, user, app)
			base.sessRepo = sessRepo
			base.subscriptionRepo = subs
			uow := &loginCredentialBoundaryUOW{
				loginTestUnitOfWork: base,
				providerRepo: rotationTestProviderRepository{provider: &providerdomain.Provider{
					ID: rotationTestSocialProviderID, OrganizationID: org.ID, Name: "corp-github",
					Category: providerdomain.CategoryOAuth, ProviderType: providerdomain.ProviderGitHub, Enabled: true,
				}},
				casRepo:  casRepo,
				userRepo: loginSocialUserRepository{loginTestUserRepository: base.userRepo, user: user},
			}
			svc := newTestService(uow)
			login := func() (any, error) {
				switch channel {
				case "social":
					return svc.LoginWithProvider(context.Background(), SocialLoginCommand{
						OrganizationSlug: org.Slug, ProviderID: rotationTestSocialProviderID,
						Code: "authorization-code", ApplicationID: app.ID,
					})
				case "kerberos":
					return svc.KerberosLogin(context.Background(), KerberosLoginCommand{
						OrganizationSlug: org.Slug, SPNEGOToken: testUsername + "@EXAMPLE.COM", ApplicationID: app.ID,
					})
				default:
					return svc.CASLogin(context.Background(), CASLoginCommand{
						OrganizationSlug: org.Slug, Username: user.Username, Password: testPassword, Service: "https://service.example.com",
					})
				}
			}

			result, err := login()
			require.Error(t, err, "entitlement expiring exactly at the injected signing instant is not active")
			assert.Nil(t, result)
			assert.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)
			assert.Empty(t, sessRepo.sessions, "denied entitlement must not create a session")
			assert.Empty(t, casRepo.tickets, "denied entitlement must not create a CAS service ticket")
			assert.Positive(t, subs.calls)
			assert.True(t, uow.subscriptionHit, "subscription lookup must use the transaction handle")
			for _, query := range subs.queries {
				assert.Equal(t, user.ID, query.User)
			}

			expiresAt = expiresAt.Add(time.Nanosecond)
			result, err = login()
			require.NoError(t, err)
			assert.NotNil(t, result)
			if channel == "cas" {
				assert.Len(t, casRepo.tickets, 1)
			} else {
				assert.Len(t, sessRepo.sessions, 1)
			}
		})
	}
}

func TestWebAuthnAuthenticationFinish_RejectsForeignOrganizationApplication(t *testing.T) {
	ctrl := gomock.NewController(t)
	org := newTestOrg()
	user := newTestUser()
	foreignApp := newTestApp(func(app *applications.Application) { app.OrganizationID = "foreign-org" })
	challenge := "foreign-application-challenge"
	clientData, authData, signature, coseKey := signWebAuthnAssertion(t, org.Slug, challenge, 1)
	credential := activeCredential(user.ID, coseKey)
	credentialRepo := webauthnmock.NewMockRepository(ctrl)
	stubIssuedChallenge(t, credentialRepo, webauthndomain.CeremonyTypeAuthentication, challenge, user.ID, org.Slug)
	credentialRepo.EXPECT().GetByCredentialID(gomock.Any(), credential.CredentialID).Return(credential, nil)
	credentialRepo.EXPECT().UpdateSignCount(gomock.Any(), credential.ID, int64(1)).Return(nil).Times(0)
	sessRepo := &loginTestSessionRepository{}
	svc := newTestService(&loginTestUnitOfWork{
		orgRepo: newQRTestOrgRepository(org), userRepo: newQRTestUserRepository(user),
		appRepo:      &loginTestAppRepository{apps: map[string]*applications.Application{foreignApp.ID: foreignApp}},
		webAuthnRepo: credentialRepo, sessRepo: sessRepo,
	})

	_, sessionID, err := svc.WebAuthnAuthenticationFinish(context.Background(), WebAuthnAuthenticationFinishCommand{
		OrganizationSlug: org.Slug, Username: user.Username, ChallengeID: testChallengeID,
		Challenge: challenge, CredentialID: "Y3JlZGVudGlhbC1pZC0wMDE", Signature: signature,
		AuthenticatorData: authData, ClientDataJSON: clientData, ApplicationID: foreignApp.ID,
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
	assert.Empty(t, sessionID)
	assert.Empty(t, sessRepo.sessions)
}

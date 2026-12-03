package auth

import (
	"context"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	applicationsdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestInitiatePushMfaBindsChallengeToUserTenant(t *testing.T) {
	originalResolve := resolvePushProvider
	t.Cleanup(func() { resolvePushProvider = originalResolve })
	resolvePushProvider = func(context.Context, appuow.UnitOfWork, string, string) (pushProviderConfig, error) {
		return pushProviderConfig{providerType: "pushbullet"}, nil
	}

	for _, tc := range []struct {
		name          string
		organization  string
		application   string
		wantErrorCode apperrors.Code
	}{
		{name: "foreign organization", organization: "org-victim", application: testAppID, wantErrorCode: apperrors.CodeForbidden},
		{name: "foreign application", organization: testOrgID, application: "01a0ea76-0c00-7000-8000-000000000099", wantErrorCode: apperrors.CodeInvalidArgument},
		{name: "matching tenant", organization: testOrgID, application: testAppID},
		{name: "default application", organization: testOrgID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			org := newTestOrg()
			user := newTestUser(func(u *userdomain.User) {
				u.MfaPushReceiver = "receiver-a"
				u.MfaPushProvider = "provider-push"
			})
			app := newTestApp()
			org.Settings.DefaultApplicationID = app.ID
			uow := newTestUow(org, user, app)
			uow.appRepo.apps["01a0ea76-0c00-7000-8000-000000000099"] = newTestApp(func(a *applicationsdomain.Application) {
				a.ID = "01a0ea76-0c00-7000-8000-000000000099"
				a.OrganizationID = "org-victim"
				a.Slug = "victim-app"
			})
			notifier := &tenantTestPushNotifier{}
			svc := newTestService(uow)
			svc.PushNotifier = notifier

			result, err := svc.InitiatePushMfa(context.Background(), InitiatePushMfaCommand{
				UserID:         user.ID,
				OrganizationID: tc.organization,
				ApplicationID:  tc.application,
			})
			if tc.wantErrorCode != "" {
				if err == nil || apperrors.FromError(err).Code != tc.wantErrorCode {
					t.Fatalf("InitiatePushMfa() error = %v, want code %q", err, tc.wantErrorCode)
				}
				if result != nil || notifier.calls != 0 || len(uow.challengeRepo.items) != 0 {
					t.Fatalf("rejected initiate produced result=%+v sends=%d challenges=%d", result, notifier.calls, len(uow.challengeRepo.items))
				}
				return
			}
			if err != nil {
				t.Fatalf("InitiatePushMfa() error = %v", err)
			}
			challenge := uow.challengeRepo.items[result.ChallengeID]
			if challenge == nil {
				t.Fatal("InitiatePushMfa() did not create a challenge")
			}
			if challenge.OrganizationID != org.ID || challenge.ApplicationID != app.ID || challenge.UserID != user.ID {
				t.Fatalf("challenge tenant binding = org %q app %q user %q", challenge.OrganizationID, challenge.ApplicationID, challenge.UserID)
			}
			if notifier.calls != 0 {
				t.Fatalf("push sends = %d, want 0 before commit", notifier.calls)
			}
			events := uow.AuditEvents()
			pushEvents := 0
			for _, event := range events {
				if event.AggregateType == PushMfaOutboxAggregateType && event.AggregateID == result.ChallengeID {
					pushEvents++
				}
			}
			if pushEvents != 1 {
				t.Fatalf("push outbox events = %d, want 1", pushEvents)
			}
		})
	}
}

func TestInitiatePushMfaDefaultApplicationPrecedesOrganizationSlug(t *testing.T) {
	originalResolve := resolvePushProvider
	t.Cleanup(func() { resolvePushProvider = originalResolve })
	resolvePushProvider = func(context.Context, appuow.UnitOfWork, string, string) (pushProviderConfig, error) {
		return pushProviderConfig{providerType: "pushbullet"}, nil
	}

	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.MfaPushReceiver = "receiver-a"
		u.MfaPushProvider = "provider-push"
	})
	defaultApp := newTestApp()
	shadowApp := newTestApp(func(a *applicationsdomain.Application) {
		a.ID = "01a0ea76-0c00-7000-8000-000000000098"
		a.Slug = org.Slug
	})
	org.Settings.DefaultApplicationID = defaultApp.ID
	uow := newTestUow(org, user, defaultApp)
	uow.appRepo.apps[shadowApp.ID] = shadowApp
	svc := newTestService(uow)
	svc.PushNotifier = &tenantTestPushNotifier{}

	result, err := svc.InitiatePushMfa(context.Background(), InitiatePushMfaCommand{UserID: user.ID})
	if err != nil {
		t.Fatalf("InitiatePushMfa() error = %v", err)
	}
	if got := uow.challengeRepo.items[result.ChallengeID].ApplicationID; got != defaultApp.ID {
		t.Fatalf("challenge application = %q, want configured default %q", got, defaultApp.ID)
	}
}

func TestLoginRejectsCrossTenantChallengeWithoutSession(t *testing.T) {
	const totpSecret = "JBSWY3DPEHPK3PXP"
	for _, tc := range []struct {
		name             string
		challengeOrg     *orgdomain.Organization
		challengeApp     *applicationsdomain.Application
		userOrganization string
	}{
		{
			name:         "user belongs to another organization",
			challengeOrg: newTestOrg(func(o *orgdomain.Organization) { o.ID = "org-victim"; o.Slug = "victim-org" }),
			challengeApp: newTestApp(func(a *applicationsdomain.Application) {
				a.ID = "app-victim"
				a.OrganizationID = "org-victim"
				a.Slug = "victim-app"
			}),
			userOrganization: "org-attacker",
		},
		{
			name:         "application belongs to another organization",
			challengeOrg: newTestOrg(),
			challengeApp: newTestApp(func(a *applicationsdomain.Application) {
				a.ID = "app-victim"
				a.OrganizationID = "org-victim"
				a.Slug = "victim-app"
			}),
			userOrganization: testOrgID,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newTestUser(func(u *userdomain.User) {
				u.OrganizationID = tc.userOrganization
				u.TotpSecret = totpSecret
				u.PreferredMfaType = mfaTypeTotp
				u.MfaMethods = []userdomain.UserMfaMethod{{ID: "totp-1", UserID: u.ID, MethodType: mfaTypeTotp, Enabled: true, Verified: true}}
			})
			uow := newTestUow(tc.challengeOrg, user, tc.challengeApp)
			uow.orgRepo.orgs[tc.challengeOrg.ID] = tc.challengeOrg
			uow.challengeRepo.items = make(map[string]*mfachallengedomain.Challenge)
			now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			uow.challengeRepo.items["cross-tenant-challenge"] = &mfachallengedomain.Challenge{
				ID: "cross-tenant-challenge", OrganizationID: tc.challengeOrg.ID,
				ApplicationID: tc.challengeApp.ID, UserID: user.ID,
				State: mfachallengedomain.StatePushPending, ExpiresAt: now.Add(5 * time.Minute), Revision: 1,
			}
			svc := newTestService(uow)
			code, err := totp.GenerateCode(totpSecret, svc.Clock.Now())
			if err != nil {
				t.Fatal(err)
			}

			result, err := svc.Login(context.Background(), LoginCommand{
				Username:    user.Username,
				ChallengeID: "cross-tenant-challenge",
				MfaType:     mfaTypeTotp,
				Passcode:    code,
			})
			if err == nil || apperrors.FromError(err).Code != apperrors.CodeUnauthorized {
				t.Fatalf("Login() result=%+v error=%v, want unauthorized", result, err)
			}
			if result != nil || len(uow.sessRepo.sessions) != 0 {
				t.Fatalf("cross-tenant challenge produced result=%+v sessions=%d", result, len(uow.sessRepo.sessions))
			}
		})
	}
}

type tenantTestPushNotifier struct {
	calls int
}

func (n *tenantTestPushNotifier) Send(context.Context, string, pushProviderConfig, string, string, string) error {
	n.calls++
	return nil
}

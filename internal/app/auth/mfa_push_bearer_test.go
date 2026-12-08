package auth

import (
	"context"
	"testing"
	"time"

	notificationproviderdomain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	domainusers "github.com/guliangiam/guliangiam/internal/domain/users"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestResolvePushMfaBearerSessionRejectsIneligibleIdentity(t *testing.T) {
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		mutate func(*domainusers.User, *tokendomain.Token)
	}{
		{name: "forbidden user", mutate: func(user *domainusers.User, _ *tokendomain.Token) { user.IsForbidden = true }},
		{name: "deleted user", mutate: func(user *domainusers.User, _ *tokendomain.Token) {
			deletedAt := now.Add(-time.Minute)
			user.DeletedAt = &deletedAt
		}},
		{name: "exact expiry", mutate: func(_ *domainusers.User, token *tokendomain.Token) { token.ExpiresAt = now }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newPushMfaTestUser()
			uow := newTestUow(newTestOrg(), user, newTestApp())
			rawToken := "gl_pat_push-bearer-ineligible"
			token := &tokendomain.Token{
				ID: "push-bearer-token", UserID: user.ID, OrganizationID: testOrgID,
				ApplicationID: testAppID, TokenPrefix: pushMfaAccessTokenPrefix,
				TokenHash: platformcrypto.HashTokenValue(rawToken), ExpiresAt: now.Add(time.Hour),
			}
			tc.mutate(user, token)
			uow.tokenRepo = &testTokenRepository{tokensByHash: map[string]*tokendomain.Token{token.TokenHash: token}}

			svc := newTestService(uow)
			session, err := svc.ResolvePushMfaBearerSession(context.Background(), rawToken, now)

			if err == nil || apperrors.FromError(err).Code != apperrors.CodeUnauthorized || session != nil {
				t.Fatalf("ResolvePushMfaBearerSession() session=%+v error=%v, want unauthorized", session, err)
			}
		})
	}
}

func TestPushMfaBearerSessionCompletesChallengeLifecycle(t *testing.T) {
	user := newPushMfaTestUser()
	base := newTestUow(newTestOrg(), user, newTestApp())
	uow := &pushVerifyUnitOfWork{
		loginTestUnitOfWork: base,
		challenges:          base.challengeRepo,
		providers:           newPushMfaTestProvider(),
		notificationProviders: &pushNativeProviderRepository{provider: &notificationproviderdomain.NotificationProvider{
			ID: "provider-push", OrganizationID: testOrgID, ProviderType: "pushbullet",
			AccessToken: "synthetic-native-token", IsEnabled: true,
		}},
	}
	accessToken := "gl_pat_push-bearer-synthetic"
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	uow.tokenRepo = &testTokenRepository{tokensByHash: map[string]*tokendomain.Token{
		platformcrypto.HashTokenValue(accessToken): {
			ID: "push-bearer-token", UserID: user.ID, OrganizationID: testOrgID,
			ApplicationID: testAppID, TokenPrefix: pushMfaAccessTokenPrefix,
			TokenHash: platformcrypto.HashTokenValue(accessToken), ExpiresAt: now.Add(time.Hour),
		},
	}}
	svc := newTestService(uow)
	bearer, err := svc.ResolvePushMfaBearerSession(context.Background(), accessToken, now)
	if err != nil || bearer == nil {
		t.Fatalf("ResolvePushMfaBearerSession() session=%+v error=%v", bearer, err)
	}

	initial, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: testOrgSlug, Username: testUsername, Password: testPassword,
		ApplicationID: testAppID,
	})
	if err != nil {
		t.Fatalf("initial Login() error = %v", err)
	}
	challengeID := initial.Response.ChallengeID
	dispatched, err := svc.Login(context.Background(), LoginCommand{
		ChallengeID: challengeID, Username: testUsername, MfaType: mfaTypePush,
	})
	if err != nil || dispatched.Response.ChallengeState != "push_pending" {
		t.Fatalf("push dispatch response=%+v error=%v", dispatched, err)
	}

	command := LoginChallengeCommand{
		ChallengeID: challengeID, SessionUserID: bearer.UserID,
		SessionOrganizationID: bearer.OrganizationID, SessionAccessToken: accessToken,
		CredentialKind: PushMfaCredentialKind,
	}
	if _, err := svc.GetLoginChallenge(context.Background(), command); err != nil {
		t.Fatalf("Bearer GetLoginChallenge() error = %v", err)
	}
	approved, err := svc.ApproveLoginChallenge(context.Background(), command)
	if err != nil || approved.State != "approved" {
		t.Fatalf("Bearer ApproveLoginChallenge() response=%+v error=%v", approved, err)
	}
	verified, err := svc.VerifyPushMfa(context.Background(), VerifyPushMfaCommand{
		ChallengeID: challengeID, UserID: user.ID, SessionAccessToken: accessToken,
	})
	if err != nil || verified == nil || !verified.Approved {
		t.Fatalf("Bearer VerifyPushMfa() result=%+v error=%v", verified, err)
	}
	completed, err := svc.Login(context.Background(), LoginCommand{
		ChallengeID: challengeID, Username: testUsername, MfaType: mfaTypePush,
	})
	if err != nil || completed.Response.Status != LoginStatusSuccess {
		t.Fatalf("Bearer approved Login() response=%+v error=%v", completed, err)
	}
	if uow.challenges.(*loginTestChallengeRepository).items[challengeID] != nil {
		t.Fatal("successful Login() did not consume the Bearer-approved challenge")
	}
}

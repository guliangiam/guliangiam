package auth

import (
	"context"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
)

type radiusLoginProviderRepository struct {
	providerdomain.Repository
	config *providerdomain.ProviderConfig
	onRead func()
}

func (r *radiusLoginProviderRepository) GetByIDForOrganization(context.Context, string, string) (*providerdomain.Provider, error) {
	if r.onRead != nil {
		r.onRead()
	}
	return &providerdomain.Provider{
		ID:             "radius-provider-1",
		OrganizationID: testOrgID,
		Category:       providerdomain.CategoryMFA,
		ProviderType:   "radius",
		Enabled:        true,
		ProviderURL:    "radius://radius.internal:1812",
		ClientSecret:   "synthetic-radius-secret",
	}, nil
}

func (r *radiusLoginProviderRepository) GetConfig(context.Context, string) (*providerdomain.ProviderConfig, error) {
	return r.config, nil
}

type radiusLoginUnitOfWork struct {
	*loginTestUnitOfWork
	inTransaction bool
	providerRepo  *radiusLoginProviderRepository
}

func (u *radiusLoginUnitOfWork) Providers() providerdomain.Repository {
	return u.providerRepo
}

func (u *radiusLoginUnitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	u.inTransaction = true
	defer func() { u.inTransaction = false }()
	return fn(ctx, u)
}

func TestLoginRadiusVerifiesOutsideDatabaseTransaction(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.MfaRadiusUsername = "radius-user"
		u.MfaRadiusProvider = "radius-provider-1"
		u.MfaMethods = []userdomain.UserMfaMethod{{
			ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true,
		}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "radius-challenge-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo: &radiusLoginProviderRepository{
			config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"},
		},
	}
	called := false
	verifyRadiusCredentials = func(_ context.Context, config radiusProviderConfig, username, password string) error {
		called = true
		if uow.inTransaction {
			t.Fatal("RADIUS network verification must not run inside the login database transaction")
		}
		if config.Host != "radius.internal" || username != "radius-user" || password != "radius-password" {
			t.Fatalf("unexpected RADIUS proof: host=%q username=%q password=%q", config.Host, username, password)
		}
		return nil
	}
	svc := newTestService(uow)

	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug,
		Username:         user.Username,
		ApplicationID:    app.ID,
		ChallengeID:      challenge.ID,
		MfaType:          mfaTypeRadius,
		Passcode:         "radius-password",
	})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if !called {
		t.Fatal("expected RADIUS verification")
	}
	if result.Response.Status != LoginStatusSuccess {
		t.Fatalf("Login() status = %q, want %q", result.Response.Status, LoginStatusSuccess)
	}
	if _, exists := base.challengeRepo.items[challenge.ID]; exists {
		t.Fatal("successful MFA challenge was not consumed")
	}
}

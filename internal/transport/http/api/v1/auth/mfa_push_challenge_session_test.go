package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	audituow "github.com/guliangiam/guliangiam/internal/app/uow/mock"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appauth "github.com/guliangiam/guliangiam/internal/app/auth"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	applicationsdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	notificationproviderdomain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	domainproviders "github.com/guliangiam/guliangiam/internal/domain/providers"
	domainsessions "github.com/guliangiam/guliangiam/internal/domain/sessions"
	domaintokens "github.com/guliangiam/guliangiam/internal/domain/tokens"
	domainusers "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type pushMfaChallengeProviderRepo struct {
	domainproviders.Repository
	provider *domainproviders.Provider
}

func (r *pushMfaChallengeProviderRepo) GetByID(_ context.Context, id string) (*domainproviders.Provider, error) {
	if r.provider == nil || r.provider.ID != id {
		return nil, apperrors.NewNotFound("provider not found")
	}
	return r.provider, nil
}

func (r *pushMfaChallengeProviderRepo) GetByIDForOrganization(_ context.Context, id, organizationID string) (*domainproviders.Provider, error) {
	provider, err := r.GetByID(context.Background(), id)
	if err != nil {
		return nil, err
	}
	if provider.OrganizationID != organizationID {
		return nil, apperrors.NewNotFound("provider not found")
	}
	return provider, nil
}

func (r *pushMfaChallengeProviderRepo) GetConfig(_ context.Context, providerID string) (*domainproviders.ProviderConfig, error) {
	return &domainproviders.ProviderConfig{ProviderID: providerID, Config: map[string]any{}}, nil
}

type pushMfaChallengeRepo struct {
	items    map[string]*mfachallengedomain.Challenge
	created  *mfachallengedomain.Challenge
	deleted  []string
	getCalls int
}

func (r *pushMfaChallengeRepo) GetByID(_ context.Context, id string) (*mfachallengedomain.Challenge, error) {
	r.getCalls++
	challenge, ok := r.items[id]
	if !ok {
		return nil, apperrors.NewNotFound("login challenge not found")
	}
	return challenge, nil
}

func (r *pushMfaChallengeRepo) Create(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	r.items[challenge.ID] = challenge
	r.created = challenge
	return nil
}

func (r *pushMfaChallengeRepo) Update(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	r.items[challenge.ID] = challenge
	return nil
}

func (r *pushMfaChallengeRepo) Consume(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	current, ok := r.items[challenge.ID]
	if !ok || current.Revision != challenge.Revision || current.State != challenge.State {
		return apperrors.NewConflict("login challenge state changed")
	}
	delete(r.items, challenge.ID)
	r.deleted = append(r.deleted, challenge.ID)
	return nil
}

func (r *pushMfaChallengeRepo) Delete(_ context.Context, id string) error {
	if _, ok := r.items[id]; !ok {
		return apperrors.NewNotFound("login challenge not found")
	}
	delete(r.items, id)
	r.deleted = append(r.deleted, id)
	return nil
}

type pushMfaChallengeOrgRepo struct {
	orgdomain.Repository
	organization *orgdomain.Organization
}

func (r *pushMfaChallengeOrgRepo) GetByID(_ context.Context, id string) (*orgdomain.Organization, error) {
	if r.organization == nil || r.organization.ID != id {
		return nil, apperrors.NewNotFound("organization not found")
	}
	return r.organization, nil
}

type pushMfaChallengeAppRepo struct {
	applicationsdomain.Repository
	applications map[string]*applicationsdomain.Application
}

func (r *pushMfaChallengeAppRepo) GetByID(_ context.Context, id string) (*applicationsdomain.Application, error) {
	application, ok := r.applications[id]
	if !ok {
		return nil, apperrors.NewNotFound("application not found")
	}
	return application, nil
}

func (r *pushMfaChallengeAppRepo) GetByOrganizationAndSlug(_ context.Context, organizationID, slug string) (*applicationsdomain.Application, error) {
	for _, application := range r.applications {
		if application.OrganizationID == organizationID && application.Slug == slug {
			return application, nil
		}
	}
	return nil, apperrors.NewNotFound("application not found")
}

type pushMfaChallengeNativeProviderRepo struct {
	notificationproviderdomain.Repository
	provider *notificationproviderdomain.NotificationProvider
}

func (r *pushMfaChallengeNativeProviderRepo) GetByIDForOrganization(_ context.Context, id, organizationID string) (*notificationproviderdomain.NotificationProvider, error) {
	if r.provider == nil || r.provider.ID != id || r.provider.OrganizationID != organizationID {
		return nil, apperrors.NewNotFound("notification provider not found")
	}
	return r.provider, nil
}

type pushMfaBearerTokenRepo struct {
	domaintokens.Repository
	token  *domaintokens.Token
	getErr error
}

func (r *pushMfaBearerTokenRepo) GetByTokenHash(_ context.Context, hash string) (*domaintokens.Token, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	if r.token == nil || r.token.TokenHash != hash {
		return nil, apperrors.NewNotFound("access token not found")
	}
	return r.token, nil
}

type pushMfaChallengeSessionRepo struct {
	domainsessions.Repository
	session *domainsessions.Session
	getErr  error
}

func (r *pushMfaChallengeSessionRepo) GetByID(_ context.Context, id string) (*domainsessions.Session, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	if r.session == nil || r.session.ID != id {
		return nil, apperrors.NewNotFound("session not found")
	}
	return r.session, nil
}

func (r *pushMfaChallengeSessionRepo) GetByTokenHash(ctx context.Context, _ string) (*domainsessions.Session, error) {
	return r.GetByID(ctx, pushMfaSessionID)
}

type pushMfaChallengeUOW struct {
	audituow.AuditUOW
	users                 *pushMfaUserRepo
	sessions              *pushMfaChallengeSessionRepo
	tokens                *pushMfaBearerTokenRepo
	providers             *pushMfaChallengeProviderRepo
	notificationProviders *pushMfaChallengeNativeProviderRepo
	challenges            *pushMfaChallengeRepo
	orgs                  *pushMfaChallengeOrgRepo
	apps                  *pushMfaChallengeAppRepo
}

func (u *pushMfaChallengeUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func (u *pushMfaChallengeUOW) Users() domainusers.Repository         { return u.users }
func (u *pushMfaChallengeUOW) Sessions() domainsessions.Repository   { return u.sessions }
func (u *pushMfaChallengeUOW) Tokens() domaintokens.Repository       { return u.tokens }
func (u *pushMfaChallengeUOW) Providers() domainproviders.Repository { return u.providers }
func (u *pushMfaChallengeUOW) NotificationProviders() notificationproviderdomain.Repository {
	return u.notificationProviders
}
func (u *pushMfaChallengeUOW) MfaChallenges() mfachallengedomain.Repository { return u.challenges }
func (u *pushMfaChallengeUOW) Organizations() orgdomain.Repository          { return u.orgs }
func (u *pushMfaChallengeUOW) Applications() applicationsdomain.Repository  { return u.apps }

func newPushMfaChallengeTestHandler(t *testing.T) (Handler, *pushMfaUserRepo, *pushMfaChallengeRepo) {
	users := &pushMfaUserRepo{user: &domainusers.User{
		ID:              pushMfaSessionUser,
		OrganizationID:  pushMfaOrgID,
		Username:        "alice",
		Status:          string(domainusers.UsersStateActive_State),
		MfaPushEnabled:  true,
		MfaPushReceiver: "receiver-a",
		MfaPushProvider: pushMfaProviderID,
	}}
	challenges := &pushMfaChallengeRepo{items: make(map[string]*mfachallengedomain.Challenge)}
	uow := &pushMfaChallengeUOW{
		users: users,
		sessions: &pushMfaChallengeSessionRepo{session: &domainsessions.Session{
			ID: pushMfaSessionID, UserID: pushMfaSessionUser, OrganizationID: pushMfaOrgID,
			ApplicationID: "app-a", SessionState: domainsessions.StateActive, ExpiresAt: time.Now().Add(time.Hour),
		}},
		tokens: &pushMfaBearerTokenRepo{token: &domaintokens.Token{
			ID: "push-bearer-token", UserID: pushMfaSessionUser, OrganizationID: pushMfaOrgID,
			ApplicationID: "app-a", TokenPrefix: "gl_pat_", TokenHash: platformcrypto.HashTokenValue(pushMfaBearerToken), ExpiresAt: time.Now().Add(time.Hour),
		}},
		providers: &pushMfaChallengeProviderRepo{provider: &domainproviders.Provider{
			ID:             pushMfaProviderID,
			OrganizationID: pushMfaOrgID,
			Category:       domainproviders.ProviderCategory("Notification"),
			ProviderType:   domainproviders.ProviderType("pushbullet"),
			Enabled:        true,
		}},
		notificationProviders: &pushMfaChallengeNativeProviderRepo{provider: &notificationproviderdomain.NotificationProvider{
			ID: pushMfaProviderID, OrganizationID: pushMfaOrgID, ProviderType: "pushbullet",
			AccessToken: "synthetic-native-token", IsEnabled: true,
		}},
		challenges: challenges,
		orgs:       &pushMfaChallengeOrgRepo{organization: &orgdomain.Organization{ID: pushMfaOrgID, Slug: "org-a"}},
		apps: &pushMfaChallengeAppRepo{applications: map[string]*applicationsdomain.Application{
			"app-a":      {ID: "app-a", OrganizationID: pushMfaOrgID, Slug: "app-a"},
			"app-victim": {ID: "app-victim", OrganizationID: "org-victim", Slug: "victim-app"},
		}},
	}
	service := &appauth.Service{Clock: clock.SystemClock{}, UUIDGenerator: pushMfaUUID{}, UOW: uow}
	return Handler{Service: service}, users, challenges
}

func approvedPushMfaChallenge(id, userID string) *mfachallengedomain.Challenge {
	return &mfachallengedomain.Challenge{
		ID:             id,
		OrganizationID: pushMfaOrgID,
		UserID:         userID,
		ApplicationID:  "app-a",
		State:          mfachallengedomain.StateApproved,
		MethodType:     "push",
		ExpiresAt:      time.Now().Add(time.Hour),
	}
}

func TestPushMfaInitiateBindsSubjectToSession(t *testing.T) {
	cases := []struct {
		name           string
		bodyUserID     string
		organization   string
		application    string
		sessionUserID  string
		wantStatus     int
		wantCode       string
		wantRequested  []string
		wantPushEvents int
	}{
		{"owner succeeds", "", "", "", pushMfaSessionUser, http.StatusOK, "", []string{pushMfaSessionUser}, 1},
		{"explicit foreign userId rejected", pushMfaForeignUser, "", "", pushMfaSessionUser, http.StatusForbidden, "forbidden", nil, 0},
		{"forged organization replaced by session tenant", "", "org-victim", "", pushMfaSessionUser, http.StatusOK, "", []string{pushMfaSessionUser}, 1},
		{"foreign application rejected", "", pushMfaOrgID, "app-victim", pushMfaSessionUser, http.StatusBadRequest, "invalid_argument", []string{pushMfaSessionUser}, 0},
		{"missing session rejected", "", "", "", "", http.StatusUnauthorized, "unauthorized", nil, 0},
		{"missing local user rejected", "", "", "", "ghost-user", http.StatusUnauthorized, "unauthorized", []string{"ghost-user"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, users, challenges := newPushMfaChallengeTestHandler(t)

			organizationID := tc.organization
			if organizationID == "" {
				organizationID = pushMfaOrgID
			}
			applicationID := tc.application
			if applicationID == "" {
				applicationID = "app-a"
			}
			body := `{"organizationId":"` + organizationID + `","applicationId":"` + applicationID + `"}`
			if tc.bodyUserID != "" {
				body = `{"userId":"` + tc.bodyUserID + `","organizationId":"` + pushMfaOrgID + `","applicationId":"app-a"}`
			}
			req := pushMfaSessionRequest("/mfa/push/initiate", body, tc.sessionUserID)
			recorder := httptest.NewRecorder()
			pushMfaRouter(handler).ServeHTTP(recorder, req)

			require.Equal(t, tc.wantStatus, recorder.Code)
			assert.Equal(t, tc.wantRequested, users.requested)
			pushEvents := 0
			for _, event := range handler.Service.UOW.(*pushMfaChallengeUOW).AuditEvents() {
				if event.AggregateType == appauth.PushMfaOutboxAggregateType {
					pushEvents++
				}
			}
			assert.Equal(t, tc.wantPushEvents, pushEvents)
			if tc.wantCode != "" {
				assert.Contains(t, recorder.Body.String(), `"code":"`+tc.wantCode+`"`)
				assert.Nil(t, challenges.created, "a rejected initiate must not mint a challenge")
				return
			}
			require.NotNil(t, challenges.created)
			assert.Equal(t, pushMfaSessionUser, challenges.created.UserID,
				"the challenge owner must be the session user")
			assert.Equal(t, pushMfaOrgID, challenges.created.OrganizationID,
				"the challenge tenant must come from the session, never the request body")
			assert.Equal(t, "app-a", challenges.created.ApplicationID)
		})
	}
}

func TestPushMfaInitiateRecordsClientIPInNotificationOutbox(t *testing.T) {
	handler, _, _ := newPushMfaChallengeTestHandler(t)
	req := pushMfaSessionRequest("/mfa/push/initiate", `{"applicationId":"app-a"}`, pushMfaSessionUser)
	req.RemoteAddr = "203.0.113.7:43210"
	recorder := httptest.NewRecorder()
	pushMfaRouter(handler).ServeHTTP(recorder, req)
	require.Equal(t, http.StatusOK, recorder.Code)

	for _, event := range handler.Service.UOW.(*pushMfaChallengeUOW).AuditEvents() {
		if event.AggregateType != appauth.PushMfaOutboxAggregateType {
			continue
		}
		var payload struct {
			IPAddress string `json:"ipAddress"`
		}
		require.NoError(t, json.Unmarshal(event.Payload, &payload))
		assert.Equal(t, "203.0.113.7", payload.IPAddress)
		return
	}
	t.Fatal("InitiatePushMfa() did not enqueue a push notification event")
}

func TestPushMfaVerifyPollsWithoutConsumingChallenge(t *testing.T) {
	handler, _, challenges := newPushMfaChallengeTestHandler(t)
	challenges.items["challenge-own"] = approvedPushMfaChallenge("challenge-own", pushMfaSessionUser)

	for attempt := 0; attempt < 2; attempt++ {
		request := pushMfaSessionRequest("/mfa/push/verify", `{"challengeId":"challenge-own"}`, pushMfaSessionUser)
		recorder := httptest.NewRecorder()
		pushMfaRouter(handler).ServeHTTP(recorder, request)

		require.Equal(t, http.StatusOK, recorder.Code)
		var result appauth.VerifyPushMfaResult
		require.NoError(t, json.NewDecoder(recorder.Body).Decode(&result))
		assert.True(t, result.Approved)
		assert.Empty(t, challenges.deleted)
		assert.Contains(t, challenges.items, "challenge-own", "polling must leave consumption to Login")
	}
}

func TestPushMfaVerifyRejectsForeignChallenge(t *testing.T) {
	handler, _, challenges := newPushMfaChallengeTestHandler(t)
	challenges.items["challenge-victim"] = approvedPushMfaChallenge("challenge-victim", pushMfaForeignUser)

	req := pushMfaSessionRequest("/mfa/push/verify", `{"challengeId":"challenge-victim"}`, pushMfaSessionUser)
	recorder := httptest.NewRecorder()
	pushMfaRouter(handler).ServeHTTP(recorder, req)

	// Foreign and missing challenges share the module's invalid/expired shape
	// instead of a 403 that would confirm the challenge id exists.
	require.Equal(t, http.StatusUnauthorized, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `"code":"unauthorized"`)
	assert.Contains(t, recorder.Body.String(), "mfa challenge is invalid or expired")
	assert.Contains(t, challenges.items, "challenge-victim",
		"a foreign session must not consume the victim's challenge")
}

func TestPushMfaVerifyRejectsChallengeOutsideSessionTenantOrMethod(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*mfachallengedomain.Challenge)
	}{
		{name: "same user foreign organization", mutate: func(c *mfachallengedomain.Challenge) { c.OrganizationID = "org-victim" }},
		{name: "non push method", mutate: func(c *mfachallengedomain.Challenge) { c.MethodType = "totp" }},
		{name: "missing method", mutate: func(c *mfachallengedomain.Challenge) { c.MethodType = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, _, challenges := newPushMfaChallengeTestHandler(t)
			challenge := approvedPushMfaChallenge("challenge-invalid", pushMfaSessionUser)
			tc.mutate(challenge)
			challenges.items[challenge.ID] = challenge

			req := pushMfaSessionRequest("/mfa/push/verify", `{"challengeId":"challenge-invalid"}`, pushMfaSessionUser)
			recorder := httptest.NewRecorder()
			pushMfaRouter(handler).ServeHTTP(recorder, req)

			require.Equal(t, http.StatusUnauthorized, recorder.Code)
			assert.Contains(t, recorder.Body.String(), "mfa challenge is invalid or expired")
			assert.Empty(t, challenges.deleted)
			assert.Contains(t, challenges.items, challenge.ID)
		})
	}
}

func TestPushMfaVerifyAndApproveRejectAnotherApplication(t *testing.T) {
	for _, path := range []string{"/mfa/push/verify", "/login-challenges/challenge-other-app", "/login-challenges/challenge-other-app/approve"} {
		t.Run(path, func(t *testing.T) {
			handler, _, challenges := newPushMfaChallengeTestHandler(t)
			challenge := approvedPushMfaChallenge("challenge-other-app", pushMfaSessionUser)
			challenge.ApplicationID = "app-b"
			challenges.items[challenge.ID] = challenge
			body := `{"challengeId":"challenge-other-app"}`
			if path != "/mfa/push/verify" {
				body = ""
			}
			method := http.MethodPost
			if path == "/login-challenges/challenge-other-app" {
				method = http.MethodGet
			}
			req := pushMfaSessionRequest(path, body, pushMfaSessionUser)
			req.Method = method
			recorder := httptest.NewRecorder()
			router := chi.NewRouter()
			registerMfaRoutes(router, handler)
			registerSharedRoutes(router, handler)
			router.ServeHTTP(recorder, req)

			require.Equal(t, http.StatusUnauthorized, recorder.Code)
			assert.Contains(t, recorder.Body.String(), "mfa challenge is invalid or expired")
			assert.Equal(t, mfachallengedomain.StateApproved, challenges.items[challenge.ID].State)
		})
	}
}

func TestPushMfaVerifyRequiresSession(t *testing.T) {
	handler, _, challenges := newPushMfaChallengeTestHandler(t)

	req := pushMfaSessionRequest("/mfa/push/verify", `{"challengeId":"challenge-own"}`, "")
	recorder := httptest.NewRecorder()
	pushMfaRouter(handler).ServeHTTP(recorder, req)

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `"code":"unauthorized"`)
	assert.Zero(t, challenges.getCalls, "no session must be rejected before any challenge lookup")
}

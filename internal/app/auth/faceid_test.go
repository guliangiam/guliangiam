package auth

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applications "github.com/guliangiam/guliangiam/internal/domain/applications"
	"github.com/guliangiam/guliangiam/internal/domain/faceidproviders"
	faceidsessions "github.com/guliangiam/guliangiam/internal/domain/faceidsessions"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// Face ID 登录的服务层用例：complete 必须签发会话、落服务端解析的会话元数据、执行
// 与密码登录同一套租户会话策略，并在带 responseType 却缺 applicationId 时拦成 422
// （此前它恒以 nil application 调 handleLoggedIn，OIDC 授权码流程会 panic 成 500）。

// loginTestFaceIDSessionRepository 是 Face ID 会话仓储的内存实现。
type loginTestFaceIDSessionRepository struct {
	mu          sync.Mutex
	sessions    map[string]*faceidsessions.Session
	consumed    []string
	reads       int
	readBarrier chan struct{}
}

func (r *loginTestFaceIDSessionRepository) GetBySessionID(_ context.Context, sessionID string) (*faceidsessions.Session, error) {
	r.mu.Lock()
	session, ok := r.sessions[sessionID]
	if !ok {
		r.mu.Unlock()
		return nil, apperrors.NewNotFound("face id session not found")
	}
	copy := *session
	r.reads++
	r.mu.Unlock()
	if r.readBarrier != nil {
		r.mu.Lock()
		if r.reads >= 2 {
			select {
			case <-r.readBarrier:
			default:
				close(r.readBarrier)
			}
		}
		r.mu.Unlock()
		<-r.readBarrier
	}
	return &copy, nil
}

func (r *loginTestFaceIDSessionRepository) Create(_ context.Context, session *faceidsessions.Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sessions == nil {
		r.sessions = map[string]*faceidsessions.Session{}
	}
	copy := *session
	r.sessions[session.SessionID] = &copy
	return nil
}

func (r *loginTestFaceIDSessionRepository) Update(ctx context.Context, session *faceidsessions.Session) error {
	return r.Create(ctx, session)
}

func (r *loginTestFaceIDSessionRepository) ConsumeVerified(_ context.Context, sessionID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	session, ok := r.sessions[sessionID]
	// 与 queryConsumeVerified 同谓词：只消费具备挑战证明（verified + liveness_ok +
	// 非空 challenge）的行。
	if !ok || !session.Verified || !session.LivenessOK || session.Challenge == "" {
		return apperrors.NewConflict("face id session has already been consumed")
	}
	r.consumed = append(r.consumed, sessionID)
	delete(r.sessions, sessionID)
	return nil
}

func (r *loginTestFaceIDSessionRepository) DeleteBySessionID(_ context.Context, sessionID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.sessions, sessionID)
	return nil
}

func (r *loginTestFaceIDSessionRepository) DeleteExpired(context.Context) (int64, error) {
	return 0, nil
}

// RecordFailedAttempt models the database's guarded increment, not a stale
// read-modify-write. It lets the service concurrency test exercise the contract.
func (r *loginTestFaceIDSessionRepository) RecordFailedAttempt(_ context.Context, sessionID string, now time.Time, maxAttempts int) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	session, ok := r.sessions[sessionID]
	if !ok || session.Verified || !now.Before(session.ExpiresAt) || session.AttemptCount >= maxAttempts {
		return false, nil
	}
	session.AttemptCount++
	session.LivenessOK = false
	session.Verified = false
	session.UpdatedAt = now
	return true, nil
}

// newVerifiedFaceIDSession 放入一条已验证的 Face ID 会话并返回 sessionId。
func newVerifiedFaceIDSession(repo *loginTestFaceIDSessionRepository, userID string) string {
	const sessionID = "faceid-session-001"
	repo.sessions = map[string]*faceidsessions.Session{
		sessionID: {
			ID:         "019fid-0000-0000-0000-000000000001",
			SessionID:  sessionID,
			UserID:     userID,
			Challenge:  "challenge",
			Verified:   true,
			LivenessOK: true,
			ExpiresAt:  time.Now().Add(5 * time.Minute),
		},
	}
	return sessionID
}

func newFaceIDTestService(
	user *userdomain.User,
	org *orgdomain.Organization,
	app *applications.Application,
	sessRepo *loginTestSessionRepository,
	faceidRepo *loginTestFaceIDSessionRepository,
) Service {
	uow := &loginTestUnitOfWork{
		orgRepo:    newQRTestOrgRepository(org),
		userRepo:   newQRTestUserRepository(user),
		sessRepo:   sessRepo,
		faceidRepo: faceidRepo,
	}
	if app != nil {
		uow.appRepo = &loginTestAppRepository{apps: map[string]*applications.Application{app.ID: app}}
	}
	return newTestService(uow)
}

func TestCompleteFaceIDLogin_IssuesSessionWithApplicationContext(t *testing.T) {
	user := newTestUser(func(u *userdomain.User) { u.IsVerified = true })
	org := newTestOrg()
	app := newTestApp()
	faceidRepo := &loginTestFaceIDSessionRepository{}
	sessionID := newVerifiedFaceIDSession(faceidRepo, user.ID)
	sessRepo := &loginTestSessionRepository{}
	svc := newFaceIDTestService(user, org, app, sessRepo, faceidRepo)

	result, err := svc.CompleteFaceIDLogin(context.Background(), CompleteFaceIDLoginCommand{
		SessionID:     sessionID,
		ApplicationID: app.ID,
		IPAddress:     "203.0.113.7",
		UserAgent:     "test-agent",
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, "success", result.Response.Status)
	assert.Equal(t, []string{sessionID}, faceidRepo.consumed, "会话一次性消费")

	issued := sessRepo.sessions[result.SessionID]
	require.NotNil(t, issued)
	assert.Equal(t, "faceid", issued.DeviceInfo["loginMethod"])
	assert.Equal(t, app.ID, issued.ApplicationID, "协议上下文的目标应用要绑进会话")
	assert.Equal(t, "203.0.113.7", issued.IPAddress)
	assert.Equal(t, "test-agent", issued.UserAgent)

	require.NotNil(t, user.LastSigninAt, "服务端登录路径同样要记录 signin 统计")
	assert.Equal(t, "203.0.113.7", user.LastSigninIP)
}

func TestCompleteFaceIDLogin_RejectsExpiredVerifiedSession(t *testing.T) {
	user := newTestUser(func(u *userdomain.User) { u.IsVerified = true })
	faceidRepo := &loginTestFaceIDSessionRepository{}
	sessionID := newVerifiedFaceIDSession(faceidRepo, user.ID)
	sessRepo := &loginTestSessionRepository{}
	svc := newFaceIDTestService(user, newTestOrg(), nil, sessRepo, faceidRepo)
	faceidRepo.sessions[sessionID].ExpiresAt = svc.Clock.Now().Add(-time.Nanosecond)

	result, err := svc.CompleteFaceIDLogin(context.Background(), CompleteFaceIDLoginCommand{
		SessionID: sessionID,
	})

	require.Error(t, err)
	assert.Nil(t, result)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
	assert.Empty(t, sessRepo.sessions, "过期 Face ID 会话不得签发登录会话")
	assert.Empty(t, faceidRepo.consumed, "过期会话应在消费前拒绝")
}

func TestCompleteFaceIDLogin_ExpirationBoundary(t *testing.T) {
	for _, tc := range []struct {
		name      string
		expiresIn time.Duration
		wantError bool
	}{
		{name: "before_expiry_is_valid", expiresIn: time.Nanosecond},
		{name: "at_expiry_is_rejected", expiresIn: 0, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newTestUser(func(u *userdomain.User) { u.IsVerified = true })
			faceidRepo := &loginTestFaceIDSessionRepository{}
			sessionID := newVerifiedFaceIDSession(faceidRepo, user.ID)
			sessRepo := &loginTestSessionRepository{}
			svc := newFaceIDTestService(user, newTestOrg(), nil, sessRepo, faceidRepo)
			faceidRepo.sessions[sessionID].ExpiresAt = svc.Clock.Now().Add(tc.expiresIn)

			result, err := svc.CompleteFaceIDLogin(context.Background(), CompleteFaceIDLoginCommand{
				SessionID: sessionID,
			})

			if tc.wantError {
				require.Error(t, err)
				assert.Nil(t, result)
				assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
				assert.Empty(t, sessRepo.sessions)
				assert.Empty(t, faceidRepo.consumed)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, result)
			assert.Len(t, sessRepo.sessions, 1)
			assert.Equal(t, []string{sessionID}, faceidRepo.consumed)
		})
	}
}

func TestCompleteFaceIDLogin_RejectsMissingOrUnverifiedSession(t *testing.T) {
	for _, tc := range []struct {
		name     string
		exists   bool
		verified bool
		wantCode apperrors.Code
	}{
		{name: "missing", wantCode: apperrors.CodeInvalidArgument},
		{name: "unverified", exists: true, wantCode: apperrors.CodeUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newTestUser(func(u *userdomain.User) { u.IsVerified = true })
			faceidRepo := &loginTestFaceIDSessionRepository{}
			sessionID := "missing-faceid-session"
			if tc.exists {
				sessionID = newVerifiedFaceIDSession(faceidRepo, user.ID)
				faceidRepo.sessions[sessionID].Verified = tc.verified
			}
			sessRepo := &loginTestSessionRepository{}
			svc := newFaceIDTestService(user, newTestOrg(), nil, sessRepo, faceidRepo)

			result, err := svc.CompleteFaceIDLogin(context.Background(), CompleteFaceIDLoginCommand{
				SessionID: sessionID,
			})

			require.Error(t, err)
			assert.Nil(t, result)
			assert.Equal(t, tc.wantCode, apperrors.FromError(err).Code)
			assert.Empty(t, sessRepo.sessions)
			assert.Empty(t, faceidRepo.consumed)
		})
	}
}

func TestCompleteFaceIDLogin_RejectsConsumedSessionWithoutIssuingAnother(t *testing.T) {
	user := newTestUser(func(u *userdomain.User) { u.IsVerified = true })
	faceidRepo := &loginTestFaceIDSessionRepository{}
	sessionID := newVerifiedFaceIDSession(faceidRepo, user.ID)
	sessRepo := &loginTestSessionRepository{}
	svc := newFaceIDTestService(user, newTestOrg(), nil, sessRepo, faceidRepo)
	command := CompleteFaceIDLoginCommand{SessionID: sessionID}

	first, err := svc.CompleteFaceIDLogin(context.Background(), command)
	require.NoError(t, err)
	require.NotNil(t, first)
	require.Len(t, sessRepo.sessions, 1)

	second, err := svc.CompleteFaceIDLogin(context.Background(), command)
	require.Error(t, err)
	assert.Nil(t, second)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
	assert.Len(t, sessRepo.sessions, 1, "已消费会话不得再签发登录会话")
	assert.Equal(t, []string{sessionID}, faceidRepo.consumed, "已消费会话不得重复消费")
}

func TestCompleteFaceIDLogin_RequiresApplicationForProtocolContext(t *testing.T) {
	user := newTestUser(func(u *userdomain.User) { u.IsVerified = true })
	org := newTestOrg()
	faceidRepo := &loginTestFaceIDSessionRepository{}
	sessionID := newVerifiedFaceIDSession(faceidRepo, user.ID)
	svc := newFaceIDTestService(user, org, nil, &loginTestSessionRepository{}, faceidRepo)

	// 带 responseType 却不带 applicationId：必须是 422 而不是 nil application panic。
	_, err := svc.CompleteFaceIDLogin(context.Background(), CompleteFaceIDLoginCommand{
		SessionID:    sessionID,
		ResponseType: "code",
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
}

func TestCompleteFaceIDLogin_AppliesOrganizationSessionPolicy(t *testing.T) {
	user := newTestUser(func(u *userdomain.User) { u.IsVerified = true })
	org := newConcurrentPolicyOrg(1, "reject_new")
	app := newTestApp()
	faceidRepo := &loginTestFaceIDSessionRepository{}
	sessionID := newVerifiedFaceIDSession(faceidRepo, user.ID)

	existing := newPolicySession("019ses-existing", user.ID, "203.0.113.9", time.Now().Add(-time.Hour))
	sessRepo := &loginTestSessionRepository{
		sessions: map[string]*sessiondomain.Session{existing.ID: existing},
	}
	svc := newFaceIDTestService(user, org, app, sessRepo, faceidRepo)

	_, err := svc.CompleteFaceIDLogin(context.Background(), CompleteFaceIDLoginCommand{
		SessionID:     sessionID,
		ApplicationID: app.ID,
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
}

// ──────────────────────────────────────────────
// InitiateFaceID 测试
// ──────────────────────────────────────────────

func TestInitiateFaceID_Success_WhenRealNameVerifiedAndTemplateRegistered(t *testing.T) {
	// Face ID 是主登录凭证：可用性 = 已实名 + 有效底图，不再依赖 MfaMethods[faceid]。
	// 这里不设置任何 MFA method，仅靠实名 + 底图（legacy JSONB 回退）即可发起。
	user := newTestUser(func(u *userdomain.User) {
		u.IsVerified = true
		u.MfaMethods = nil
		u.FaceIds = []userdomain.FaceId{
			{ImageUrl: "https://cdn.example.com/face-template.bin"},
		}
	})
	org := newTestOrg()
	faceidRepo := &loginTestFaceIDSessionRepository{}
	svc := newFaceIDTestService(user, org, nil, &loginTestSessionRepository{}, faceidRepo)

	result, err := svc.InitiateFaceID(context.Background(), InitiateFaceIDCommand{
		OrganizationSlug: org.Slug,
		Username:         user.Username,
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.NotEmpty(t, result.SessionID)
	assert.NotEmpty(t, result.Challenge)
	assert.Equal(t, 2*time.Minute, time.Duration(result.ExpiresIn)*time.Second)

	// repo 落库了新 session
	created, ok := faceidRepo.sessions[result.SessionID]
	require.True(t, ok, "session should be persisted")
	assert.Equal(t, user.ID, created.UserID)
	assert.Equal(t, 0, created.AttemptCount, "new session starts with 0 attempts")
}

func TestInitiateFaceID_Rejects_WhenUserHasNoFaceTemplate(t *testing.T) {
	user := newTestUser(func(u *userdomain.User) {
		u.IsVerified = true
		// 已实名但底图未注册 — 必须在 Initiate 阶段拒绝，而不是延迟到 Verify。
		u.FaceIds = nil
	})
	org := newTestOrg()
	faceidRepo := &loginTestFaceIDSessionRepository{}
	svc := newFaceIDTestService(user, org, nil, &loginTestSessionRepository{}, faceidRepo)

	_, err := svc.InitiateFaceID(context.Background(), InitiateFaceIDCommand{
		OrganizationSlug: org.Slug,
		Username:         user.Username,
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code,
		"无 template 必须返回 401 而不是让错误延迟到 Verify 阶段")
}

func TestInitiateFaceID_Rejects_WhenNotRealNameVerified(t *testing.T) {
	// 有底图但未实名：实名门槛先于底图门槛拒绝（设计 3.2 已实名前置）。
	user := newTestUser(func(u *userdomain.User) {
		u.IsVerified = false
		u.FaceIds = []userdomain.FaceId{
			{ImageUrl: "https://cdn.example.com/face-template.bin"},
		}
	})
	org := newTestOrg()
	faceidRepo := &loginTestFaceIDSessionRepository{}
	svc := newFaceIDTestService(user, org, nil, &loginTestSessionRepository{}, faceidRepo)

	_, err := svc.InitiateFaceID(context.Background(), InitiateFaceIDCommand{
		OrganizationSlug: org.Slug,
		Username:         user.Username,
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code)
	assert.Empty(t, faceidRepo.sessions, "未实名不得创建 faceid 会话")
}

func newVerifyFaceIDTestService(user *userdomain.User, faceRepo *loginTestFaceIDSessionRepository, provider *faceidproviders.FaceIdProvider) Service {
	uow := &loginFaceIDProviderUOW{
		loginTestUnitOfWork: &loginTestUnitOfWork{
			userRepo:   newQRTestUserRepository(user),
			faceidRepo: faceRepo,
		},
		providers: loginFaceIDProviderRepository{provider: provider},
	}
	return newTestService(uow)
}

func TestVerifyFaceID_RejectsMissingLivenessScore(t *testing.T) {
	originalLiveness, originalCompare := faceIdVerifyLivenessFunc, faceIdCompareFaceFunc
	t.Cleanup(func() { faceIdVerifyLivenessFunc, faceIdCompareFaceFunc = originalLiveness, originalCompare })
	faceIdVerifyLivenessFunc = func(context.Context, string, string, string, string, string, string, string, string) (bool, float64, string, string, bool, error) {
		return true, 0, "0-1", "synthetic-session", true, nil
	}
	compareCalled := false
	faceIdCompareFaceFunc = func(context.Context, string, string, string, string, string, string, string, string) (bool, float64, string, bool, error) {
		compareCalled = true
		return true, 1, "0-1", true, nil
	}
	user := newTestUser(func(user *userdomain.User) {
		user.IsVerified = true
		user.FaceIds = []userdomain.FaceId{{ImageUrl: "synthetic-template"}}
	})
	faceRepo := &loginTestFaceIDSessionRepository{sessions: map[string]*faceidsessions.Session{
		"verify-session": {SessionID: "verify-session", UserID: user.ID, Challenge: "challenge", ExpiresAt: time.Now().Add(time.Minute)},
	}}
	svc := newVerifyFaceIDTestService(user, faceRepo, &faceidproviders.FaceIdProvider{
		ProviderType: "synthetic",
		Config:       map[string]any{"liveness_threshold": 0.8, "match_threshold": 0.8},
	})

	result, err := svc.VerifyFaceID(context.Background(), VerifyFaceIDCommand{SessionID: "verify-session", ImageData: "synthetic-image"})

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Verified, "缺少活体分值不得凭 provider 布尔值放行")
	assert.False(t, result.LivenessPassed)
	assert.False(t, compareCalled, "活体分值未达阈值时不得进入比对")
	assert.Equal(t, 1, faceRepo.sessions["verify-session"].AttemptCount)
}

func TestVerifyFaceID_RejectsMissingComparisonScore(t *testing.T) {
	originalLiveness, originalCompare := faceIdVerifyLivenessFunc, faceIdCompareFaceFunc
	t.Cleanup(func() { faceIdVerifyLivenessFunc, faceIdCompareFaceFunc = originalLiveness, originalCompare })
	faceIdVerifyLivenessFunc = func(context.Context, string, string, string, string, string, string, string, string) (bool, float64, string, string, bool, error) {
		return true, 1, "0-1", "synthetic-session", true, nil
	}
	faceIdCompareFaceFunc = func(context.Context, string, string, string, string, string, string, string, string) (bool, float64, string, bool, error) {
		return true, 0, "0-1", true, nil
	}
	user := newTestUser(func(user *userdomain.User) {
		user.IsVerified = true
		user.FaceIds = []userdomain.FaceId{{ImageUrl: "synthetic-template"}}
	})
	faceRepo := &loginTestFaceIDSessionRepository{sessions: map[string]*faceidsessions.Session{
		"verify-session": {SessionID: "verify-session", UserID: user.ID, Challenge: "challenge", ExpiresAt: time.Now().Add(time.Minute)},
	}}
	svc := newVerifyFaceIDTestService(user, faceRepo, &faceidproviders.FaceIdProvider{
		ProviderType: "synthetic",
		Config:       map[string]any{"liveness_threshold": 0.8, "match_threshold": 0.8},
	})

	result, err := svc.VerifyFaceID(context.Background(), VerifyFaceIDCommand{SessionID: "verify-session", ImageData: "synthetic-image"})

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Verified, "缺少比对分值不得凭 provider 布尔值放行")
	assert.True(t, result.LivenessPassed)
	assert.Equal(t, 1, faceRepo.sessions["verify-session"].AttemptCount)
}

func TestVerifyFaceID_RejectsSessionAtExpiryBoundary(t *testing.T) {
	originalLiveness, originalCompare := faceIdVerifyLivenessFunc, faceIdCompareFaceFunc
	t.Cleanup(func() { faceIdVerifyLivenessFunc, faceIdCompareFaceFunc = originalLiveness, originalCompare })
	providerCalled := false
	faceIdVerifyLivenessFunc = func(context.Context, string, string, string, string, string, string, string, string) (bool, float64, string, string, bool, error) {
		providerCalled = true
		return true, 1, "0-1", "synthetic-session", true, nil
	}
	faceIdCompareFaceFunc = func(context.Context, string, string, string, string, string, string, string, string) (bool, float64, string, bool, error) {
		return true, 1, "0-1", true, nil
	}
	user := newTestUser(func(user *userdomain.User) {
		user.IsVerified = true
		user.FaceIds = []userdomain.FaceId{{ImageUrl: "synthetic-template"}}
	})
	faceRepo := &loginTestFaceIDSessionRepository{sessions: map[string]*faceidsessions.Session{
		"verify-session": {SessionID: "verify-session", UserID: user.ID, Challenge: "challenge", ExpiresAt: time.Now().Add(time.Minute)},
	}}
	svc := newVerifyFaceIDTestService(user, faceRepo, &faceidproviders.FaceIdProvider{
		ProviderType: "synthetic",
		Config:       map[string]any{"liveness_threshold": 0.8, "match_threshold": 0.8},
	})
	faceRepo.sessions["verify-session"].ExpiresAt = svc.Clock.Now()

	result, err := svc.VerifyFaceID(context.Background(), VerifyFaceIDCommand{SessionID: "verify-session", ImageData: "synthetic-image"})

	require.Error(t, err)
	assert.Nil(t, result)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
	assert.False(t, providerCalled, "到期边界必须早于 provider 调用拒绝")
	assert.NotContains(t, faceRepo.sessions, "verify-session", "过期 session 应立即删除")
}

func TestCompleteFaceIDLogin_RejectsVerifiedSessionWithoutChallengeProof(t *testing.T) {
	user := newTestUser(func(user *userdomain.User) { user.IsVerified = true })
	faceRepo := &loginTestFaceIDSessionRepository{}
	sessionID := newVerifiedFaceIDSession(faceRepo, user.ID)
	// 挑战证明 = 持久化 challenge + verified + liveness_ok 的组合状态；
	// 未活体绑定成功的行缺 liveness_ok，即使 verified 被置位也不得签发。
	faceRepo.sessions[sessionID].LivenessOK = false
	sessRepo := &loginTestSessionRepository{}
	svc := newFaceIDTestService(user, newTestOrg(), nil, sessRepo, faceRepo)

	result, err := svc.CompleteFaceIDLogin(context.Background(), CompleteFaceIDLoginCommand{SessionID: sessionID})

	require.Error(t, err)
	assert.Nil(t, result)
	assert.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code)
	assert.Empty(t, sessRepo.sessions, "缺少 challenge-proof 的已验证 session 不得签发")
	assert.Empty(t, faceRepo.consumed)
}

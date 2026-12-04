package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	"github.com/guliangiam/guliangiam/internal/domain/faceidproviders"
	faceiddomain "github.com/guliangiam/guliangiam/internal/domain/faceidsessions"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

const (
	// faceIDSessionTTL 覆盖移动端弱网场景的目标态 TTL。
	// 原始 10min → 目标态 2min（faceid.md §附录 A TTL 收敛）。
	// 安全原则：人脸比对是高频活体检测，长 TTL 允许更长的会话劫持窗口。
	faceIDSessionTTL = 2 * time.Minute

	// faceIDMaxAttempts 业务级人脸比对尝试上限。
	// 超过后删除 session，防止暴力穷举（faceid.md §附录 A attempt_count 收敛）。
	faceIDMaxAttempts = 3
)

// InitiateFaceIDCommand contains parameters for initiating a Face ID session.
type InitiateFaceIDCommand struct {
	OrganizationSlug string
	Username         string
	ApplicationID    string
	IPAddress        string
}

// InitiateFaceIDResult contains the session information for the frontend.
type InitiateFaceIDResult struct {
	SessionID string `json:"sessionId"`
	Challenge string `json:"challenge"`
	ExpiresIn int64  `json:"expiresIn"`
}

// VerifyFaceIDCommand contains parameters for verifying a Face ID capture.
type VerifyFaceIDCommand struct {
	SessionID  string
	ImageData  string
	DeviceInfo string
}

// VerifyFaceIDResult contains the verification result.
type VerifyFaceIDResult struct {
	Verified       bool `json:"verified"`
	LivenessPassed bool `json:"livenessPassed"`
}

// CompleteFaceIDLoginCommand contains parameters for completing a Face ID login.
type CompleteFaceIDLoginCommand struct {
	SessionID         string
	PreviousSessionID string
	// ApplicationID 是协议上下文的目标应用（授权页登录时由控制台给出）。
	ApplicationID string
	ResponseType  string
	RedirectURI   string
	State         string
	Nonce         string
	Scope         []string

	// 会话元数据：由传输层从连接与请求头解析，不是客户端可自报的字段
	// （LastSigninIP 与异常登录检测都依赖它）。
	IPAddress string
	UserAgent string
}

var faceIdVerifyLivenessFunc faceIdVerifyLivenessFuncType = defaultVerifyLiveness

type faceIdVerifyLivenessFuncType func(
	ctx context.Context,
	providerType, accessKeyID, accessKeySecret, endpoint string,
	sessionID, challenge, imageData, deviceInfo string,
) (isLive bool, score float64, scoreScale, providerSessionID string, challengeBound bool, err error)

func defaultVerifyLiveness(_ context.Context, _, _, _, _, _, _, _, _ string) (bool, float64, string, string, bool, error) {
	return false, 0, "", "", false, apperrors.NewUnimplemented("face ID liveness verification not configured: faceIdVerifyLivenessFunc not wired")
}

var faceIdCompareFaceFunc faceIdCompareFaceFuncType = defaultCompareFace

type faceIdCompareFaceFuncType func(
	ctx context.Context,
	providerType, accessKeyID, accessKeySecret, endpoint string,
	sessionID, challenge, imageData, storedTemplate string,
) (isMatch bool, confidence float64, scoreScale string, challengeBound bool, err error)

func defaultCompareFace(_ context.Context, _, _, _, _, _, _, _, _ string) (bool, float64, string, bool, error) {
	return false, 0, "", false, apperrors.NewUnimplemented("face ID comparison not configured: faceIdCompareFaceFunc not wired")
}

// SetFaceIdAdapters wires the Face ID adapter functions.
func SetFaceIdAdapters(verifyLivenessFn faceIdVerifyLivenessFuncType, compareFaceFn faceIdCompareFaceFuncType) {
	if verifyLivenessFn != nil {
		faceIdVerifyLivenessFunc = verifyLivenessFn
	}
	if compareFaceFn != nil {
		faceIdCompareFaceFunc = compareFaceFn
	}
}

// Provider score scales declared by the Face ID SPI (faceid.md §1.1 强制契约).
// The App normalizes raw provider scores and configured thresholds onto the
// 0-1 dimension before adjudication; 0-1 and 0-100 values are never compared
// directly.
const (
	faceIDScoreScale0To1   = "0-1"
	faceIDScoreScale0To100 = "0-100"

	faceIDLivenessThresholdKey = "liveness_threshold"
	faceIDMatchThresholdKey    = "match_threshold"
)

// normalizeFaceIDScore maps a raw score onto the 0-1 dimension for the declared
// scale. Unknown scales, NaN/Inf and out-of-range values are provider faults:
// they fail closed without consuming a business attempt.
func normalizeFaceIDScore(score float64, scoreScale string) (float64, error) {
	var normalized float64
	switch scoreScale {
	case faceIDScoreScale0To1:
		normalized = score
	case faceIDScoreScale0To100:
		normalized = score / 100
	default:
		return 0, apperrors.NewUnimplemented("face id provider score scale is unusable")
	}
	if math.IsNaN(normalized) || math.IsInf(normalized, 0) || normalized < 0 || normalized > 1 {
		return 0, apperrors.NewUnimplemented("face id provider score is out of range")
	}
	return normalized, nil
}

// normalizeFaceIDThreshold parses provider.config.<key> and interprets it in
// the same scale as the accompanying provider score (faceid.md §2.2 同源解析).
// Missing or non-numeric thresholds are configuration faults, never defaults.
func normalizeFaceIDThreshold(config map[string]any, key, scoreScale string) (float64, error) {
	raw, ok := config[key]
	if !ok {
		return 0, apperrors.NewUnimplemented("face id provider threshold is not configured")
	}
	value, ok := faceIDConfigFloat(raw)
	if !ok {
		return 0, apperrors.NewUnimplemented("face id provider threshold is not numeric")
	}
	return normalizeFaceIDScore(value, scoreScale)
}

func faceIDConfigFloat(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

// adjudicateFaceIDScore is the single App-level gate for one SPI score. A
// missing challenge binding or a normalized score below the configured
// threshold is a business rejection (reported as pass=false so the caller
// consumes an attempt); an unusable score, scale or threshold is a
// provider/configuration fault returned as err so no attempt is consumed.
// Provider booleans (isLive / isMatch) are derived results and never authority.
func adjudicateFaceIDScore(bound bool, score float64, scoreScale string, config map[string]any, thresholdKey string) (pass bool, err error) {
	normalized, err := normalizeFaceIDScore(score, scoreScale)
	if err != nil {
		return false, err
	}
	threshold, err := normalizeFaceIDThreshold(config, thresholdKey, scoreScale)
	if err != nil {
		return false, err
	}
	if !bound {
		return false, nil
	}
	return normalized >= threshold, nil
}

// InitiateFaceID creates a new Face ID verification session persisted to the database.
func (s *Service) InitiateFaceID(ctx context.Context, command InitiateFaceIDCommand) (*InitiateFaceIDResult, error) {
	if strings.TrimSpace(command.OrganizationSlug) == "" {
		return nil, apperrors.NewInvalidArgument("organizationSlug is required")
	}
	if strings.TrimSpace(command.Username) == "" {
		return nil, apperrors.NewInvalidArgument("username is required")
	}

	organization, err := s.UOW.Organizations().GetBySlug(ctx, command.OrganizationSlug)
	if err != nil {
		return nil, err
	}

	user, err := s.UOW.Users().GetByUsername(ctx, organization.ID, command.Username)
	if err != nil {
		return nil, err
	}

	// Face ID 是主登录凭证（与密码/WebAuthn 同级），不是 MFA 二次因子：可用性 =
	// 已实名 + 已注册有效底图。注册闭环（user_face_templates）不再写 MfaMethods[faceid]，
	// 旧的 MfaMethods 寄生开关会让新注册用户无法登录，这里改为实名门槛 + 底图门槛。
	if !user.IsVerified {
		return nil, apperrors.NewUnauthorized("face id login requires real-name verification")
	}

	if _, err := s.getFaceTemplate(ctx, user); err != nil {
		return nil, apperrors.NewUnauthorized("face template not registered for this user")
	}

	sessionID, err := s.UUIDGenerator.NewString()
	if err != nil {
		return nil, apperrors.NewInternal("generate session id")
	}

	challengeBytes := make([]byte, 32)
	if _, err := rand.Read(challengeBytes); err != nil {
		return nil, apperrors.NewInternal("generate challenge")
	}
	challenge := base64.RawURLEncoding.EncodeToString(challengeBytes)

	now := s.Clock.Now()
	dbSessionID, err := s.UUIDGenerator.NewString()
	if err != nil {
		return nil, apperrors.NewInternal("generate db session id")
	}

	session := &faceiddomain.Session{
		ID:        dbSessionID,
		SessionID: sessionID,
		Challenge: challenge,
		UserID:    user.ID,
		ExpiresAt: now.Add(faceIDSessionTTL),
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.UOW.FaceIDSessions().Create(ctx, session); err != nil {
		return nil, err
	}

	return &InitiateFaceIDResult{
		SessionID: sessionID,
		Challenge: challenge,
		ExpiresIn: int64(faceIDSessionTTL / time.Second),
	}, nil
}

// VerifyFaceID verifies a face capture against the user's registered template.
func (s *Service) VerifyFaceID(ctx context.Context, command VerifyFaceIDCommand) (*VerifyFaceIDResult, error) {
	if strings.TrimSpace(command.SessionID) == "" {
		return nil, apperrors.NewInvalidArgument("sessionId is required")
	}
	if strings.TrimSpace(command.ImageData) == "" {
		return nil, apperrors.NewInvalidArgument("imageData is required")
	}

	session, err := s.UOW.FaceIDSessions().GetBySessionID(ctx, command.SessionID)
	if err != nil {
		return nil, apperrors.NewInvalidArgument("invalid or expired session")
	}

	now := s.Clock.Now()
	// Validity is strictly expires_at > now (faceid.md §1.3 #3): the expiry
	// instant itself is already expired, matching the RecordFailedAttempt SQL
	// predicate expires_at > now.
	if !session.ExpiresAt.After(now) {
		_ = s.UOW.FaceIDSessions().DeleteBySessionID(ctx, command.SessionID)
		return nil, apperrors.NewInvalidArgument("session has expired")
	}

	if session.Verified {
		return nil, apperrors.NewConflict("session already verified")
	}

	// attempt_count 前置闸门：超过上限直接删除 session，防止暴力穷举。
	// 返回 CodeAccountLocked（423 Locked）让前端区分"会话过期(400)"vs"尝试超限(423)"，
	// 引导用户重新发起 Initiate 流程（与密码登录的 account_locked 体验一致）。
	if session.AttemptCount >= faceIDMaxAttempts {
		_ = s.UOW.FaceIDSessions().DeleteBySessionID(ctx, command.SessionID)
		return nil, apperrors.NewAccountLocked("too many failed face verification attempts, please re-initiate")
	}

	user, err := s.UOW.Users().GetByID(ctx, session.UserID)
	if err != nil {
		return nil, err
	}

	provider, err := resolveFaceIdProvider(ctx, s.UOW, user.OrganizationID)
	if err != nil {
		return nil, sanitizeFaceIDProviderError(err, "face id provider not available")
	}

	// The persisted challenge is the binding anchor for this ceremony; a session
	// row without it can never carry challenge proof.
	if strings.TrimSpace(session.Challenge) == "" {
		return nil, apperrors.NewConflict("face id session challenge is missing")
	}

	_, livenessScore, livenessScale, _, livenessBound, err := faceIdVerifyLivenessFunc(
		ctx,
		provider.ProviderType,
		provider.AccessKeyID,
		provider.AccessKeySecret,
		provider.Endpoint,
		command.SessionID,
		session.Challenge,
		command.ImageData,
		command.DeviceInfo,
	)
	if err != nil {
		return nil, sanitizeFaceIDProviderError(err, "face id liveness verification failed")
	}
	livenessPass, err := adjudicateFaceIDScore(livenessBound, livenessScore, livenessScale, provider.Config, faceIDLivenessThresholdKey)
	if err != nil {
		return nil, sanitizeFaceIDProviderError(err, "face id liveness verification failed")
	}

	// Below-threshold or unbound liveness is a business failure: it must not
	// reach comparison and must atomically reserve one attempt (faceid.md §1.3 #7).
	if !livenessPass {
		if err := s.recordFaceIDFailedAttempt(ctx, command.SessionID, s.Clock.Now()); err != nil {
			return nil, err
		}
		return &VerifyFaceIDResult{
			Verified:       false,
			LivenessPassed: false,
		}, nil
	}

	faceTemplate, err := s.getFaceTemplate(ctx, user)
	if err != nil {
		return nil, apperrors.NewInternal(err.Error())
	}

	_, compareScore, compareScale, compareBound, err := faceIdCompareFaceFunc(
		ctx,
		provider.ProviderType,
		provider.AccessKeyID,
		provider.AccessKeySecret,
		provider.Endpoint,
		command.SessionID,
		session.Challenge,
		command.ImageData,
		faceTemplate,
	)
	if err != nil {
		return nil, sanitizeFaceIDProviderError(err, "face comparison failed")
	}
	comparisonPass, err := adjudicateFaceIDScore(compareBound, compareScore, compareScale, provider.Config, faceIDMatchThresholdKey)
	if err != nil {
		return nil, sanitizeFaceIDProviderError(err, "face comparison failed")
	}

	// Comparison failures reserve an attempt atomically; provider errors above
	// are operational failures and do not consume business attempts.
	if !comparisonPass {
		if err := s.recordFaceIDFailedAttempt(ctx, command.SessionID, s.Clock.Now()); err != nil {
			return nil, err
		}
		return &VerifyFaceIDResult{Verified: false, LivenessPassed: true}, nil
	}
	// Proof of a challenge-bound success is represented by the existing column
	// state: non-empty persisted challenge + verified + liveness_ok. Only this
	// adjudicated path may establish it; Complete re-checks all three.
	session.Verified = true
	session.LivenessOK = true
	session.UpdatedAt = s.Clock.Now()
	if err := s.UOW.FaceIDSessions().Update(ctx, session); err != nil {
		return nil, err
	}

	return &VerifyFaceIDResult{
		Verified:       true,
		LivenessPassed: true,
	}, nil
}

// recordFaceIDFailedAttempt delegates eligibility and increment to one database
// statement. A stale in-memory count is never authoritative.
func (s *Service) recordFaceIDFailedAttempt(ctx context.Context, sessionID string, now time.Time) error {
	reserved, err := s.UOW.FaceIDSessions().RecordFailedAttempt(ctx, sessionID, now, faceIDMaxAttempts)
	if err != nil {
		return err
	}
	if reserved {
		return nil
	}
	latest, err := s.UOW.FaceIDSessions().GetBySessionID(ctx, sessionID)
	if err == nil && !latest.Verified && latest.AttemptCount >= faceIDMaxAttempts {
		return apperrors.NewAccountLocked("too many failed face verification attempts, please re-initiate")
	}
	return apperrors.NewConflict("face id session changed during verification")
}

// CompleteFaceIDLogin completes a Face ID login by issuing tokens.
func (s *Service) CompleteFaceIDLogin(ctx context.Context, command CompleteFaceIDLoginCommand) (*LoginResult, error) {
	if strings.TrimSpace(command.SessionID) == "" {
		return nil, apperrors.NewInvalidArgument("sessionId is required")
	}

	session, err := s.UOW.FaceIDSessions().GetBySessionID(ctx, command.SessionID)
	if err != nil {
		return nil, apperrors.NewInvalidArgument("invalid or expired session")
	}

	// Challenge proof on the current schema is the persisted state combination
	// non-empty challenge + verified + liveness_ok, establishable only by an
	// adjudicated challenge-bound Verify. A row missing any part never signs in.
	if !faceIDChallengeProof(session) {
		return nil, apperrors.NewUnauthorized("face id verification not completed")
	}
	if !session.ExpiresAt.After(s.Clock.Now()) {
		return nil, apperrors.NewInvalidArgument("session has expired")
	}

	// The opaque session identifies the user; use a system read only to discover
	// the tenant, then narrow all signing reads and writes to that tenant.
	discoveredUser, err := s.UOW.Users().GetByID(tenantctx.System(ctx), session.UserID)
	if err != nil {
		return nil, err
	}
	ctx = tenantctx.WithTenantScope(ctx, discoveredUser.OrganizationID, "", tenantctx.TenantFilterCross)

	loginCmd := LoginCommand{
		OrganizationSlug: discoveredUser.OrganizationID,
		Username:         discoveredUser.Username,
		ApplicationID:    command.ApplicationID,
		ResponseType:     command.ResponseType,
		RedirectURI:      command.RedirectURI,
		State:            command.State,
		Nonce:            command.Nonce,
		Scope:            command.Scope,
	}

	var user *userdomain.User
	var organization *orgdomain.Organization
	var result *LoginResult
	err = s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		now := s.Clock.Now()

		// Re-read and admit inside the signing transaction. Conditional consume
		// below is the single-issuance gate; any rejection rolls it back, so a
		// denied admission cannot turn a verified session into an ambiguous replay.
		session, err = tx.FaceIDSessions().GetBySessionID(ctx, command.SessionID)
		if err != nil {
			return apperrors.NewInvalidArgument("invalid or expired session")
		}
		if !faceIDChallengeProof(session) {
			return apperrors.NewUnauthorized("face id verification not completed")
		}
		if !session.ExpiresAt.After(now) {
			return apperrors.NewInvalidArgument("session has expired")
		}
		user, err = tx.Users().GetByID(ctx, session.UserID)
		if err != nil {
			return err
		}
		if !user.IsVerified {
			return apperrors.NewUnauthorized("face id login requires real-name verification")
		}
		organization, err = tx.Organizations().GetByID(ctx, user.OrganizationID)
		if err != nil {
			return err
		}

		var application *applicationdomain.Application
		if strings.TrimSpace(command.ApplicationID) != "" {
			application, err = tx.Applications().GetByIDForOrganization(ctx, command.ApplicationID, user.OrganizationID)
			if err != nil {
				return err
			}
			if application == nil || application.OrganizationID != user.OrganizationID {
				return apperrors.NewUnauthorized("face id application does not belong to the user organization")
			}
		}
		if application == nil && strings.TrimSpace(command.ResponseType) != "" {
			return apperrors.NewInvalidArgument("applicationId is required when responseType is set")
		}
		if err := checkLoginAdmission(ctx, tx, organization, application, user, now); err != nil {
			return err
		}
		if err := checkPaidUserSubscription(ctx, tx, user, now); err != nil {
			return err
		}
		if err := tx.FaceIDSessions().ConsumeVerified(ctx, command.SessionID); err != nil {
			return err
		}
		loginCmd.OrganizationSlug = organization.Slug
		loginCmd.Username = user.Username

		// ── Risk engine evaluation (faceid channel) ────────────────────
		// Face ID itself is a strong second factor — challenge is treated
		// as deny because there's no step-up beyond Face ID in this flow.
		uid := user.ID
		if evalErr := s.evaluateLoginRisk(ctx, tx, "faceid", organization.ID, &uid,
			command.IPAddress, command.UserAgent, "",
			map[string]any{"faceid_session": command.SessionID}); evalErr != nil {
			switch evalErr.(type) {
			case *RiskDeniedError, *RiskChallengeError:
				return apperrors.NewUnauthorized("access denied by risk assessment")
			default:
				return evalErr
			}
		}

		// ADR-029 pre_login (faceid channel): fail-closed policy gate
		// before the session row is committed.
		applicationID := ""
		if application != nil {
			applicationID = application.ID
		}
		if err := s.enforceActionsPreLogin(ctx, "faceid", organization.ID, user.ID, user.Username,
			applicationID, command.IPAddress, command.UserAgent); err != nil {
			return err
		}

		sessionID, err := s.UUIDGenerator.NewString()
		if err != nil {
			return apperrors.NewInternal("generate session id")
		}

		sid, err := newSessionSid()
		if err != nil {
			return err
		}
		sess := &sessiondomain.Session{
			ID:                  sessionID,
			Sid:                 sid,
			UserID:              user.ID,
			Username:            user.Username,
			OrganizationID:      organization.ID,
			OrganizationSlug:    organization.Slug,
			SessionState:        statusActive,
			DeviceInfo:          map[string]any{paramLoginMethod: "faceid"},
			AuthenticationLevel: loginMethodFido2,
			IPAddress:           strings.TrimSpace(command.IPAddress),
			UserAgent:           strings.TrimSpace(command.UserAgent),
			ExpiresAt:           now.Add(sessionTTL),
			CreatedAt:           now,
			LastSeenAt:          now,
			UpdatedAt:           now,
			Revision:            1,
		}
		if application != nil {
			sess.ApplicationID = application.ID
			sess.ApplicationSlug = application.Slug
		}
		if _, err := sessiondomain.IssueCredential(sess); err != nil {
			return err
		}
		if err := tx.Sessions().Create(ctx, sess); err != nil {
			return err
		}
		sessionCredential := sess.CredentialPlaintext

		if err := s.embedAuditOutboxPlain(
			tx,
			ctx,
			"",
			"",
			"",
			sess.OrganizationID,
			sess.UserID,
			"session.created",
			"session",
			sess.ID,
			"session",
			"session.created",
			map[string]any{},
		); err != nil {
			return err
		}
		// S9: revoke old session carried by request (session fixation prevention)
		if strings.TrimSpace(command.PreviousSessionID) != "" {
			if err := revokePreviousSessionForRotation(ctx, tx.Sessions(), command.PreviousSessionID, now); err != nil {
				return err
			}

			if err := s.embedAuditOutboxPlain(
				tx,
				ctx,
				"",
				"",
				"",
				"",
				"",
				"session.revoked",
				"session",
				command.PreviousSessionID,
				"session",
				"session.revoked",
				map[string]any{},
			); err != nil {
				return err
			}
		}

		// 登录方式无关的会话策略与 signin 统计（排他登录 / 并发上限 / LastSignin*）。
		if err := s.applyLoginSessionPolicies(ctx, tx, user, application, organization.ID, sess, now); err != nil {
			return err
		}
		// 异常登录检测只记录告警，不阻断登录。
		s.warnAnomalousLogin(ctx, tx, user.ID, sess.IPAddress)

		loginResponse, err := s.handleLoggedIn(ctx, tx, loginCmd, organization, application, user, sid, now)
		if err != nil {
			return err
		}

		// 登录成功收口：审计 Record + Outbox 事件同事务（设计 3.2）。事件名用注册表
		// 已登记的 user.login_succeeded，payload.method=faceid 区分通道；不新造未登记
		// 事件，也不写入任何人脸/身份明文。
		if err := s.embedAuditOutboxPlain(
			tx,
			ctx,
			strings.TrimSpace(command.IPAddress),
			strings.TrimSpace(command.UserAgent),
			"",
			organization.ID,
			user.ID,
			"user.login_succeeded",
			"user",
			user.ID,
			"user",
			"user.login_succeeded",
			map[string]any{"method": "faceid", "sessionId": sess.ID},
		); err != nil {
			return err
		}

		result = &LoginResult{SessionID: sessionID, SessionCredential: sessionCredential, Response: *loginResponse}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

// faceIDChallengeProof is the current-schema representation of a completed,
// challenge-bound Face ID verification (no dedicated proof column exists in
// contracts/schema/50_protocol.yaml): the persisted random challenge plus the
// two result booleans, all of which only an adjudicated Verify may set.
func faceIDChallengeProof(session *faceiddomain.Session) bool {
	return session != nil && session.Verified && session.LivenessOK &&
		strings.TrimSpace(session.Challenge) != ""
}

// sanitizeFaceIDProviderError keeps the stable application/domain status while
// preventing provider responses, credentials, or infrastructure details from
// crossing the authentication API boundary.
func sanitizeFaceIDProviderError(err error, message string) error {
	return apperrors.New(apperrors.FromError(err).Code, message)
}

func resolveFaceIdProvider(ctx context.Context, uow appuow.AuthUoW, orgID string) (*faceidproviders.FaceIdProvider, error) {
	isEnabled := true
	providers, _, err := uow.FaceIdProviders().List(ctx, faceidproviders.ListQuery{
		OrganizationID: orgID,
		IsEnabled:      &isEnabled,
		Page:           1,
		PageSize:       1,
	})
	if err != nil {
		// Repository/app errors already carry a stable code; the caller sanitizes
		// their text before crossing the provider boundary.
		return nil, err
	}

	if len(providers) == 0 {
		return nil, apperrors.NewUnimplemented("no enabled face id provider for organization")
	}

	return providers[0], nil
}

// faceTemplateReader is a narrow capability interface: appuow.UnitOfWork does
// not declare FaceTemplates(), so the concrete postgres/mysql UoW is reached by
// type assertion without expanding the shared interface and every fake.
type faceTemplateReader interface {
	FaceTemplates() userdomain.FaceTemplateRepository
}

// getFaceTemplate resolves the stored底图 reference used for 1:1 comparison.
// It prefers the authoritative encrypted user_face_templates row (decrypted to
// the base64 reference the provider compares against) and falls back to the
// legacy face_ids JSONB image URL for pre-migration rows. A decryption failure
// is surfaced, never silently downgraded to a legacy plaintext value.
func (s *Service) getFaceTemplate(ctx context.Context, user *userdomain.User) (string, error) {
	if p, ok := s.UOW.(faceTemplateReader); ok {
		if repo := p.FaceTemplates(); repo != nil {
			template, err := repo.GetActiveByUser(ctx, user.OrganizationID, user.ID)
			if err == nil {
				if template.TemplateRef != "" {
					return template.TemplateRef, nil
				}
			} else if apperrors.FromError(err).Code != apperrors.CodeNotFound {
				return "", err
			}
		}
	}
	for _, faceID := range user.FaceIds {
		if faceID.ImageUrl != "" {
			return faceID.ImageUrl, nil
		}
	}
	return "", apperrors.NewNotFound("no face template registered for user")
}

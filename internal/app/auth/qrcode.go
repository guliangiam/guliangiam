package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"strings"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	applications "github.com/guliangiam/guliangiam/internal/domain/applications"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	qrcodedomain "github.com/guliangiam/guliangiam/internal/domain/qrcodesessions"
	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

const (
	qrCodeLength       = 32
	qrCodeTTL          = 5 * time.Minute
	qrCodePollInterval = 3 * time.Second
)

type qrCodeTenantResolver interface {
	GetOrganizationIDByCodePublic(ctx context.Context, code string) (string, error)
	GetOrganizationIDByCodeIDPublic(ctx context.Context, codeID string) (string, error)
}

type applicationTenantResolver interface {
	GetOrganizationIDByIDPublic(ctx context.Context, applicationID string) (string, error)
}

func (s *Service) qrCodeTenantContext(ctx context.Context, code, codeID string) (context.Context, string, error) {
	resolver, ok := s.UOW.QRCodeSessions().(qrCodeTenantResolver)
	if !ok {
		return ctx, "", apperrors.NewUnavailable("qr code tenant resolution is unavailable")
	}
	var organizationID string
	var err error
	if code != "" {
		organizationID, err = resolver.GetOrganizationIDByCodePublic(ctx, code)
	} else {
		organizationID, err = resolver.GetOrganizationIDByCodeIDPublic(ctx, codeID)
	}
	if err != nil {
		return ctx, "", err
	}
	if organizationID == "" {
		return ctx, "", apperrors.NewNotFound("qr code session not found")
	}
	return tenantctx.WithTenantScope(ctx, organizationID, organizationID, tenantctx.TenantFilterStrict), organizationID, nil
}

// CreateQRCodeCommand contains parameters for creating a QR code login session.
type CreateQRCodeCommand struct {
	OrganizationID string
	ApplicationID  string
}

// CreateQRCodeResult contains the generated QR code data.
type CreateQRCodeResult struct {
	CodeID    string `json:"codeId"`
	Code      string `json:"code"`
	ExpiresIn int64  `json:"expiresIn"`
	Interval  int64  `json:"interval"`
}

// ScanQRCodeCommand contains parameters for scanning a QR code.
//
// 扫码者身份有两条互斥来源（OPEN-API-15 的修法）：
//   - 已认证调用方：身份只取自会话，ScannerUsername/ScannerOrganizationID 由传输层
//     从 SessionContext 注入，请求体里的身份字段一概不读；
//   - 匿名调用方：只允许自动注册一个尚不存在的账号（Username/DisplayName），
//     命中既有账号一律拒绝——「自报身份 + 绑定既有账号」就是冒充。
type ScanQRCodeCommand struct {
	// Code is the QR payload (the opaque code the scanning device read).
	Code string
	// Username/DisplayName are the anonymous registration input.
	Username    string
	DisplayName string
	// ScannerUsername/ScannerOrganizationID come from the caller's session.
	ScannerUsername       string
	ScannerOrganizationID string
	IPAddress             string
	UserAgent             string
}

// ScanQRCodeResult reports the outcome of a scan.
type ScanQRCodeResult struct {
	// IsNewUser is true when an anonymous scanner was auto-registered.
	IsNewUser bool `json:"isNewUser"`
}

// ConfirmQRCodeCommand contains parameters for confirming a QR code login.
type ConfirmQRCodeCommand struct {
	// Code is the QR payload the scanning device read.
	Code string
	// ScannerUsername/ScannerOrganizationID come from the confirming session;
	// 确认者必须就是扫码绑定的那个人。
	ScannerUsername       string
	ScannerOrganizationID string
	Approved              bool
}

// PollQRCodeResult contains the QR code status for polling.
type PollQRCodeResult struct {
	Status    string `json:"status"` // "pending", "scanned", "confirmed", "expired"
	CodeID    string `json:"codeId"`
	ExpiresIn int64  `json:"expiresIn,omitempty"`
}

// CreateQRCode generates a new QR code for login and persists it to the database.
func (s *Service) CreateQRCode(ctx context.Context, command CreateQRCodeCommand) (*CreateQRCodeResult, error) {
	organizationID := strings.TrimSpace(command.OrganizationID)
	applicationID := strings.TrimSpace(command.ApplicationID)
	if organizationID == "" {
		return nil, apperrors.NewInvalidArgument("organizationId is required")
	}
	if applicationID == "" {
		return nil, apperrors.NewInvalidArgument("applicationId is required")
	}
	// 创建是匿名端点：应用 ID 是定位凭据，组织归属只能由服务端解析结果决定。
	// 调用方自报的 organizationId 仅用于一致性校验，不能扩大或改变租户作用域。
	resolver, ok := s.UOW.Applications().(applicationTenantResolver)
	if !ok {
		return nil, apperrors.NewUnavailable("application tenant resolution is unavailable")
	}
	resolvedOrganizationID, err := resolver.GetOrganizationIDByIDPublic(ctx, applicationID)
	if err != nil {
		return nil, apperrors.NewInvalidArgument("application not found")
	}
	if resolvedOrganizationID != organizationID {
		return nil, apperrors.NewInvalidArgument("application does not belong to organization")
	}
	organizationID = resolvedOrganizationID
	ctx = tenantctx.WithTenantScope(ctx, organizationID, organizationID, tenantctx.TenantFilterStrict)

	codeBytes := make([]byte, qrCodeLength)
	if _, err := rand.Read(codeBytes); err != nil {
		return nil, apperrors.NewInternal("generate qr code")
	}
	code := base64.RawURLEncoding.EncodeToString(codeBytes)

	codeID, err := s.UUIDGenerator.NewString()
	if err != nil {
		return nil, apperrors.NewInternal("generate qr code id")
	}

	now := s.Clock.Now()

	session := &qrcodedomain.Session{
		ID:             codeID,
		CodeID:         codeID,
		Code:           code,
		OrganizationID: organizationID,
		ApplicationID:  applicationID,
		ExpiresAt:      now.Add(qrCodeTTL),
		Status:         "pending",
		CreatedAt:      now,
		UpdatedAt:      now,
		Revision:       1,
	}

	// RLS 的租户 GUC 只在 UOW 事务内注入（uow.setTenantContext），
	// 仓储直连池不会应用 TenantScope，因此 INSERT 必须走事务。
	if err := s.UOW.WithinTransaction(ctx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		application, err := tx.Applications().GetByID(txCtx, applicationID)
		if err != nil || application.OrganizationID != organizationID {
			return apperrors.NewInvalidArgument("application not found")
		}
		return tx.QRCodeSessions().Create(txCtx, session)
	}); err != nil {
		return nil, err
	}

	return &CreateQRCodeResult{
		CodeID:    codeID,
		Code:      code,
		ExpiresIn: int64(qrCodeTTL / time.Second),
		Interval:  int64(qrCodePollInterval / time.Second),
	}, nil
}

// ScanQRCode binds the scanning subject to a pending QR code session.
//
// 返回的 sessionID 只在「匿名扫码 → 自动注册」路径非空：扫码端此时本来没有会话，
// 不签发它就永远走不到 confirm（confirm 需要会话），传输层据此设置会话 cookie。
func (s *Service) ScanQRCode(ctx context.Context, command ScanQRCodeCommand) (*ScanQRCodeResult, string, error) {
	code := strings.TrimSpace(command.Code)
	if code == "" {
		return nil, "", apperrors.NewInvalidArgument("code is required")
	}

	var result *ScanQRCodeResult
	var issuedSessionID string
	// ADR-029 post_registration 在事务提交后触发（fail-open），先记住
	// 匿名扫码注册出的账号事实。
	var registeredUser *userdomain.User
	var registeredAppID string

	resolvedCtx, resolvedOrganizationID, err := s.qrCodeTenantContext(ctx, code, "")
	if err != nil {
		return nil, "", apperrors.NewInvalidArgument("invalid qr code")
	}
	ctx = resolvedCtx

	err = s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		session, err := tx.QRCodeSessions().GetByCode(ctx, code)
		if err != nil {
			return apperrors.NewInvalidArgument("invalid qr code")
		}
		if session.OrganizationID != resolvedOrganizationID {
			return apperrors.NewInvalidArgument("invalid qr code")
		}

		now := s.Clock.Now()
		if now.After(session.ExpiresAt) {
			_ = tx.QRCodeSessions().DeleteByCodeID(ctx, session.CodeID)
			return apperrors.NewInvalidArgument("qr code has expired")
		}

		if session.Status != "pending" {
			return apperrors.NewConflict("qr code already scanned")
		}

		user, isNewUser, scannerSessionID, err := s.resolveQrScanner(ctx, tx, session, command, now)
		if err != nil {
			return err
		}

		session.Status = "scanned"
		session.UserID = user.ID
		session.Username = user.Username
		session.OrganizationID = user.OrganizationID
		session.IPAddress = strings.TrimSpace(command.IPAddress)
		session.UserAgent = strings.TrimSpace(command.UserAgent)
		session.UpdatedAt = now

		if err := tx.QRCodeSessions().UpdateStatus(ctx, session); err != nil {
			return err
		}

		result = &ScanQRCodeResult{IsNewUser: isNewUser}
		issuedSessionID = scannerSessionID
		if isNewUser {
			registeredUser = user
			registeredAppID = session.ApplicationID
		}
		return nil
	})
	if err != nil {
		var rejection *uncommittedActionsRejection
		if errors.As(err, &rejection) {
			s.recordActionsOutcome(ctx, rejection.event, rejection.orgID, rejection.actorID, rejection.input, rejection.result, rejection.dispatchErr)
			return nil, "", rejection.denyErr
		}
		return nil, "", err
	}

	if registeredUser != nil {
		s.dispatchPostRegistration(ctx, registeredUser.OrganizationID, registeredUser.ID, registeredUser.Username,
			registeredAppID, "QR Code Scan")
	}

	return result, issuedSessionID, nil
}

// resolveQrScanner decides whose identity the scan binds.
//
// 已认证调用方：身份取自会话，并在绑定前复核 common admission、付费权益与风险；
// 请求体里的身份字段被完全忽略。匿名调用方：按组织与应用开关自动注册新账号，
// 风险门通过后才建号；若同名账号已存在则拒绝——这正是 OPEN-API-15 关闭的位置。
func (s *Service) resolveQrScanner(ctx context.Context, tx appuow.UnitOfWork, qrSession *qrcodedomain.Session, command ScanQRCodeCommand, now time.Time) (scanner *userdomain.User, created bool, message string, err error) {
	scannerUsername := strings.TrimSpace(command.ScannerUsername)
	if scannerUsername != "" {
		organizationID := strings.TrimSpace(command.ScannerOrganizationID)
		if organizationID == "" {
			return nil, false, "", apperrors.NewUnauthorized("authentication required")
		}
		if qrSession.OrganizationID == "" || organizationID != qrSession.OrganizationID {
			return nil, false, "", apperrors.NewUnauthorized("account does not belong to the application organization")
		}

		user, err := tx.Users().GetByUsername(ctx, organizationID, scannerUsername)
		if err != nil || user == nil {
			return nil, false, "", apperrors.NewUnauthorized("scanning account not found")
		}
		if user.OrganizationID != qrSession.OrganizationID {
			return nil, false, "", apperrors.NewUnauthorized("account does not belong to the application organization")
		}
		organization, application, err := s.loadQrScanAdmissionContext(ctx, tx, qrSession)
		if err != nil {
			return nil, false, "", err
		}
		if err := checkLoginAdmission(ctx, tx, organization, application, user, now); err != nil {
			return nil, false, "", err
		}
		if err := checkPaidUserSubscription(ctx, tx, user, now); err != nil {
			return nil, false, "", err
		}
		if err := s.gateQrScanRisk(ctx, tx, organization.ID, &user.ID, command); err != nil {
			return nil, false, "", err
		}
		return user, false, "", nil
	}

	username := strings.TrimSpace(command.Username)
	if username == "" {
		return nil, false, "", apperrors.NewInvalidArgument("username is required for anonymous scan")
	}
	if qrSession.OrganizationID == "" {
		return nil, false, "", apperrors.NewForbidden("qr session has no organization; anonymous registration is unavailable")
	}

	organization, application, err := s.loadQrScanAdmissionContext(ctx, tx, qrSession)
	if err != nil {
		return nil, false, "", err
	}
	if organization.DisableSignup {
		return nil, false, "", apperrors.NewForbidden("organization does not allow sign-up")
	}
	if organization.DisableSignin {
		return nil, false, "", apperrors.NewUnauthorized("organization has sign-in disabled")
	}
	if application.DisableSignin {
		return nil, false, "", apperrors.NewUnauthorized("application has sign-in disabled")
	}
	if len(application.Tags) > 0 {
		return nil, false, "", apperrors.NewUnauthorized("application is restricted to tagged users")
	}

	// 关键：匿名扫码只能创建新账号，不能绑定既有账号。
	if existing, err := tx.Users().GetByUsername(ctx, organization.ID, username); err == nil && existing != nil {
		return nil, false, "", apperrors.NewForbidden("account already exists; sign in before scanning")
	}

	if err := s.gateQrScanRisk(ctx, tx, organization.ID, nil, command); err != nil {
		return nil, false, "", err
	}

	user, err := s.autoRegisterQrScanUser(ctx, tx, organization, qrSession, username, command.DisplayName, now)
	if err != nil {
		return nil, false, "", err
	}

	scannerSessionID, err := s.issueQrScannerSession(ctx, tx, organization, qrSession, user, command, now)
	if err != nil {
		return nil, false, "", err
	}

	return user, true, scannerSessionID, nil
}

func (s Service) loadQrScanAdmissionContext(ctx context.Context, tx appuow.UnitOfWork, qrSession *qrcodedomain.Session) (*orgdomain.Organization, *applications.Application, error) {
	organization, err := tx.Organizations().GetByID(ctx, qrSession.OrganizationID)
	if err != nil {
		return nil, nil, apperrors.NewInvalidArgument("organization not found")
	}
	application, err := tx.Applications().GetByID(ctx, qrSession.ApplicationID)
	if err != nil {
		return nil, nil, apperrors.NewInvalidArgument("application not found")
	}
	if application.OrganizationID != organization.ID {
		return nil, nil, apperrors.NewUnauthorized("application does not belong to organization")
	}
	return organization, application, nil
}

func (s Service) gateQrScanRisk(ctx context.Context, tx appuow.UnitOfWork, organizationID string, userID *string, command ScanQRCodeCommand) error {
	if evalErr := s.evaluateLoginRisk(ctx, tx, "qrcode", organizationID, userID,
		strings.TrimSpace(command.IPAddress), strings.TrimSpace(command.UserAgent), "",
		map[string]any{fieldCode: strings.TrimSpace(command.Code)}); evalErr != nil {
		switch evalErr.(type) {
		case *RiskDeniedError, *RiskChallengeError:
			return apperrors.NewUnauthorized("access denied by risk assessment")
		default:
			return evalErr
		}
	}
	return nil
}

// autoRegisterQrScanUser creates the account an anonymous scan registers.
// 门控（组织/应用开关与标签限制、风险）由调用方先行校验，字段口径对齐 Signup 与
// autoRegisterSocialUser：无密码凭据，register_type/register_source 记录来源。
func (s *Service) autoRegisterQrScanUser(ctx context.Context, tx appuow.UnitOfWork, organization *orgdomain.Organization, qrSession *qrcodedomain.Session, username, displayName string, now time.Time) (*userdomain.User, error) {
	userID, err := s.UUIDGenerator.NewString()
	if err != nil {
		return nil, apperrors.NewInternal("generate user id")
	}

	user := &userdomain.User{
		ID:             userID,
		OrganizationID: organization.ID,
		Username:       username,
		// 访客账号：匿名扫码只能自动注册轻量账号，联系方式与密码由本人后续在账号页
		// 绑定/设置（绑定时要求验证码），因此这里显式落 user_type=guest 便于治理与筛选。
		UserType:            "guest",
		Status:              statusActive,
		SignupApplicationID: qrSession.ApplicationID,
		RegisterType:        "QR Code Scan",
		RegisterSource:      organization.Slug + "/" + qrSession.ApplicationID,
		Score:               organization.InitScore,
		Profile: userdomain.UserProfile{
			UserID:      userID,
			DisplayName: firstNonEmpty(strings.TrimSpace(displayName), username),
			AvatarURL:   organization.DefaultAvatar,
		},
		CreatedAt: now,
		UpdatedAt: now,
		Revision:  1,
	}
	if err := tx.Users().Create(ctx, user); err != nil {
		return nil, err
	}

	if err := s.embedAuditOutboxPlain(
		tx,
		ctx,
		"",
		"",
		"",
		user.OrganizationID,
		user.ID,
		"user.created",
		"user",
		user.ID,
		"user",
		"user.created",
		map[string]any{"registerType": "QR Code Scan"},
	); err != nil {
		return nil, err
	}

	return user, nil
}

// issueQrScannerSession logs the freshly registered scanner in.
//
// 没有这一步，匿名扫码注册出来的账号无法 confirm（confirm 要求会话）。这个会话同时
// 就是「设备记忆」：sessionTTL 为 30 天，同一设备下次扫码时 scan 走已认证路径、
// 身份取自会话，直接复用同一账号，不会重复建号（回归见 qrcode_test.go 的复用用例）。
func (s *Service) issueQrScannerSession(ctx context.Context, tx appuow.UnitOfWork, organization *orgdomain.Organization, qrSession *qrcodedomain.Session, user *userdomain.User, command ScanQRCodeCommand, now time.Time) (string, error) {
	// ADR-029 pre_login (qrcode channel): fail-closed policy gate before
	// the scanner session is committed.
	if err := s.enforceActionsPreLoginUncommitted(ctx, "qrcode", organization.ID, user.ID, user.Username,
		qrSession.ApplicationID, command.IPAddress, command.UserAgent); err != nil {
		return "", err
	}

	sessionID, err := s.UUIDGenerator.NewString()
	if err != nil {
		return "", apperrors.NewInternal("generate session id")
	}

	sid, err := newSessionSid()
	if err != nil {
		return "", err
	}

	sess := &sessiondomain.Session{
		ID:               sessionID,
		Sid:              sid,
		UserID:           user.ID,
		Username:         user.Username,
		OrganizationID:   organization.ID,
		OrganizationSlug: organization.Slug,
		ApplicationID:    qrSession.ApplicationID,
		SessionState:     statusActive,
		DeviceInfo:       map[string]any{paramLoginMethod: "qrcode", "registration": "anonymous-scan"},
		IPAddress:        strings.TrimSpace(command.IPAddress),
		UserAgent:        strings.TrimSpace(command.UserAgent),
		ExpiresAt:        now.Add(sessionTTL),
		CreatedAt:        now,
		LastSeenAt:       now,
		UpdatedAt:        now,
		Revision:         1,
	}
	if err := tx.Sessions().Create(ctx, sess); err != nil {
		return "", err
	}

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
		return "", err
	}

	return sessionID, nil
}

// ConfirmQRCode confirms or rejects a QR code login from the scanning device.
func (s *Service) ConfirmQRCode(ctx context.Context, command ConfirmQRCodeCommand) error {
	code := strings.TrimSpace(command.Code)
	if code == "" {
		return apperrors.NewInvalidArgument("code is required")
	}

	return s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		session, err := tx.QRCodeSessions().GetByCode(ctx, code)
		if err != nil {
			return apperrors.NewInvalidArgument("invalid qr code")
		}

		now := s.Clock.Now()
		if now.After(session.ExpiresAt) {
			return tx.QRCodeSessions().DeleteByCodeID(ctx, session.CodeID)
		}

		if session.Status != "scanned" {
			return apperrors.NewConflict("qr code has not been scanned yet")
		}

		// 只有扫码绑定的人能确认：否则任何拿到二维码载荷的人都能把别人的会话推进到
		// confirmed，进而让 PC 端换到那个人的令牌。
		if strings.TrimSpace(command.ScannerUsername) != session.Username ||
			(strings.TrimSpace(command.ScannerOrganizationID) != "" &&
				session.OrganizationID != "" &&
				strings.TrimSpace(command.ScannerOrganizationID) != session.OrganizationID) {
			return apperrors.NewForbidden("only the scanning account can confirm")
		}

		if command.Approved {
			session.Status = "confirmed"
			session.UpdatedAt = now
			return tx.QRCodeSessions().UpdateStatus(ctx, session)
		}

		// Rejected - remove the entry.
		return tx.QRCodeSessions().DeleteByCodeID(ctx, session.CodeID)
	})
}

// PollQRCodeStatus returns the current status of a QR code login session.
func (s *Service) PollQRCodeStatus(ctx context.Context, codeID string) (*PollQRCodeResult, error) {
	if strings.TrimSpace(codeID) == "" {
		return nil, apperrors.NewInvalidArgument("codeId is required")
	}

	resolvedCtx, resolvedOrganizationID, err := s.qrCodeTenantContext(ctx, "", codeID)
	if err != nil {
		slog.DebugContext(ctx, "qr code tenant lookup failed; reporting expired", "error", err)
		return &PollQRCodeResult{Status: "expired", CodeID: codeID}, nil
	}
	ctx = resolvedCtx

	var session *qrcodedomain.Session
	if err := s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		var lookupErr error
		session, lookupErr = tx.QRCodeSessions().GetByCodeID(ctx, codeID)
		if lookupErr != nil {
			return lookupErr
		}
		if session.OrganizationID != resolvedOrganizationID {
			return apperrors.NewNotFound("qr code session not found")
		}
		if s.Clock.Now().After(session.ExpiresAt) {
			_ = tx.QRCodeSessions().DeleteByCodeID(ctx, codeID)
		}
		return nil
	}); err != nil {
		// Unknown or already-consumed code is reported as expired; log the miss
		// so genuine storage failures remain diagnosable.
		slog.DebugContext(ctx, "qr code session lookup failed; reporting expired", "error", err)
		return &PollQRCodeResult{Status: "expired", CodeID: codeID}, nil
	}

	now := s.Clock.Now()
	if now.After(session.ExpiresAt) {
		return &PollQRCodeResult{Status: "expired", CodeID: codeID}, nil
	}

	remaining := int64(session.ExpiresAt.Sub(now) / time.Second)
	return &PollQRCodeResult{
		Status:    session.Status,
		CodeID:    codeID,
		ExpiresIn: remaining,
	}, nil
}

// ExchangeQRCodeCommand contains parameters for exchanging a confirmed QR code for
// the initiating device's session and login result.
type ExchangeQRCodeCommand struct {
	CodeID string
	// PreviousSessionID 是发起端自带的旧会话（请求 cookie），成功后在事务内撤销
	// （S9 会话固定防护）；匿名发起端通常为空。
	PreviousSessionID string

	// 协议上下文（可选）：与 /faceid/complete 同义。授权页上的扫码登录靠它拿回授权码
	// 或回调地址；普通控制台登录留空即可（OPEN-API-17）。
	ResponseType string
	RedirectURI  string
	State        string
	Nonce        string
	Scope        []string

	// 会话元数据：由传输层从连接与请求头解析，不是客户端可自报的字段
	// （LastSigninIP 与异常登录检测都依赖它）。
	IPAddress string
	UserAgent string
}

// ExchangeQRCode exchanges a confirmed QR code for the initiating device's session
// and — like /faceid/complete — returns a login result carrying the protocol outcome.
//
// 会话在 exchange 签发：发起端是匿名 PC，没有既有会话可复用。协议上下文（responseType/
// redirectUri/state/nonce/scope）透传给 handleLoggedIn，因此授权页上的扫码登录也能拿到
// 授权码/回调地址，而不是只落一个会话（OPEN-API-17）。返回的 sessionID 由传输层写成 cookie。
func (s *Service) ExchangeQRCode(ctx context.Context, command ExchangeQRCodeCommand) (*LoginResult, string, error) {
	if strings.TrimSpace(command.CodeID) == "" {
		return nil, "", apperrors.NewInvalidArgument("codeId is required")
	}

	resolvedCtx, resolvedOrganizationID, err := s.qrCodeTenantContext(ctx, "", strings.TrimSpace(command.CodeID))
	if err != nil {
		return nil, "", apperrors.NewInvalidArgument("invalid qr code")
	}
	ctx = resolvedCtx

	var result *LoginResult
	var issuedSessionID string
	err = s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		now := s.Clock.Now()
		session, err := tx.QRCodeSessions().GetByCodeID(ctx, command.CodeID)
		if err != nil {
			return apperrors.NewInvalidArgument("invalid qr code")
		}
		if session.OrganizationID != resolvedOrganizationID {
			return apperrors.NewInvalidArgument("invalid qr code")
		}
		if now.After(session.ExpiresAt) {
			_ = tx.QRCodeSessions().DeleteByCodeID(ctx, command.CodeID)
			return apperrors.NewInvalidArgument("qr code has expired")
		}
		if session.Status != "confirmed" {
			return apperrors.NewUnauthorized("qr code not confirmed")
		}
		if session.UserID == "" {
			return apperrors.NewUnauthorized("qr code has no associated user")
		}
		// 在同一 caller 事务内抢占一次性状态；后续准入、风控或签发失败会整体回滚，
		// 并发 exchange 则通过 revision 条件更新保证只有一个提交成功。
		session.Status = "exchanged"
		session.UpdatedAt = now
		if err := tx.QRCodeSessions().UpdateStatus(ctx, session); err != nil {
			return err
		}

		user, err := tx.Users().GetByID(ctx, session.UserID)
		if err != nil {
			return err
		}

		organizationID := session.OrganizationID
		if organizationID == "" {
			organizationID = user.OrganizationID
		}
		organization, err := tx.Organizations().GetByID(ctx, organizationID)
		if err != nil {
			return err
		}

		var application *applications.Application
		if session.ApplicationID != "" {
			application, err = tx.Applications().GetByID(ctx, session.ApplicationID)
			if err != nil {
				return err
			}
			if application == nil || application.OrganizationID != organization.ID {
				return apperrors.NewUnauthorized("qr code application does not belong to the user organization")
			}
		}
		if err := checkLoginAdmission(ctx, tx, organization, application, user, now); err != nil {
			return err
		}
		if err := checkPaidUserSubscription(ctx, tx, user, now); err != nil {
			return err
		}

		uid := user.ID
		if evalErr := s.evaluateLoginRisk(ctx, tx, "qrcode", organization.ID, &uid,
			command.IPAddress, command.UserAgent, "",
			map[string]any{"code_id": command.CodeID}); evalErr != nil {
			switch evalErr.(type) {
			case *RiskDeniedError, *RiskChallengeError:
				return apperrors.NewUnauthorized("access denied by risk assessment")
			default:
				return evalErr
			}
		}

		if err := s.enforceActionsPreLogin(
			ctx,
			"qrcode_exchange",
			organization.ID,
			user.ID,
			user.Username,
			session.ApplicationID,
			command.IPAddress,
			command.UserAgent,
		); err != nil {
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
		loginSession := &sessiondomain.Session{
			ID:               sessionID,
			Sid:              sid,
			UserID:           user.ID,
			Username:         user.Username,
			OrganizationID:   organization.ID,
			OrganizationSlug: organization.Slug,
			ApplicationID:    session.ApplicationID,
			SessionState:     statusActive,
			DeviceInfo:       map[string]any{paramLoginMethod: "qrcode"},
			IPAddress:        strings.TrimSpace(command.IPAddress),
			UserAgent:        strings.TrimSpace(command.UserAgent),
			ExpiresAt:        now.Add(sessionTTL),
			CreatedAt:        now,
			LastSeenAt:       now,
			UpdatedAt:        now,
			Revision:         1,
		}
		if application != nil {
			loginSession.ApplicationSlug = application.Slug
		}
		if err := tx.Sessions().Create(ctx, loginSession); err != nil {
			return err
		}
		if err := s.embedAuditOutboxPlain(
			tx,
			ctx,
			"",
			"",
			"",
			loginSession.OrganizationID,
			loginSession.UserID,
			"session.created",
			"session",
			loginSession.ID,
			"session",
			"session.created",
			map[string]any{},
		); err != nil {
			return err
		}
		// S9: revoke old session carried by request (session fixation prevention)
		if strings.TrimSpace(command.PreviousSessionID) != "" {
			// Not best-effort: a failed revoke rolls the whole login back instead of
			// leaving the old session alive next to the freshly issued one.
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

		// 登录方式无关的会话策略与 signin 统计（排他登录 / 并发上限 / LastSignin*）：
		// 匿名 PC 的扫码登录与密码登录受同一套租户策略约束。
		if err := s.applyLoginSessionPolicies(ctx, tx, user, application, organization.ID, loginSession, now); err != nil {
			return err
		}
		// 异常登录检测只记录告警，不阻断登录。
		s.warnAnomalousLogin(ctx, tx, user.ID, loginSession.IPAddress)

		loginResponse, err := s.handleLoggedIn(ctx, tx, LoginCommand{
			OrganizationSlug: organization.Slug,
			Username:         user.Username,
			ApplicationID:    session.ApplicationID,
			ResponseType:     command.ResponseType,
			RedirectURI:      command.RedirectURI,
			State:            command.State,
			Nonce:            command.Nonce,
			Scope:            command.Scope,
		}, organization, application, user, sid, now)
		if err != nil {
			return err
		}

		result = &LoginResult{SessionID: sessionID, Response: *loginResponse}
		issuedSessionID = sessionID
		return tx.QRCodeSessions().DeleteByCodeID(ctx, command.CodeID)
	})
	if err != nil {
		return nil, "", s.settleActionsRejection(ctx, err)
	}

	return result, issuedSessionID, nil
}

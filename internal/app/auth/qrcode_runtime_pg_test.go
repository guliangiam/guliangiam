package auth_test

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	actionsapp "github.com/guliangiam/guliangiam/internal/app/actions"
	authapp "github.com/guliangiam/guliangiam/internal/app/auth"
	apprisk "github.com/guliangiam/guliangiam/internal/app/risk"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	qrcodedomain "github.com/guliangiam/guliangiam/internal/domain/qrcodesessions"
	riskdomain "github.com/guliangiam/guliangiam/internal/domain/risk"
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func openQRRuntimePools(t *testing.T, ctx context.Context) (*pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is required for the QR runtime test")
	}
	adminDSN := os.Getenv("GIAM_TEST_PG_ADMIN_DSN")
	if adminDSN == "" {
		t.Skip("GIAM_TEST_PG_ADMIN_DSN is required for QR runtime fixtures and assertions")
	}
	appPool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(appPool.Close)
	adminPool, err := pgxpool.New(ctx, adminDSN)
	require.NoError(t, err)
	t.Cleanup(adminPool.Close)

	var superuser, bypassRLS bool
	require.NoError(t, appPool.QueryRow(ctx, `
		SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&superuser, &bypassRLS))
	require.False(t, superuser, "GIAM_TEST_PG_DSN must use a non-superuser role")
	require.False(t, bypassRLS, "GIAM_TEST_PG_DSN must use a non-BYPASSRLS role")

	var hiddenOrganizationID string
	err = appPool.QueryRow(ctx, `
		SELECT id::text FROM guliangiam.organizations WHERE slug = 'built-in'`).Scan(&hiddenOrganizationID)
	require.ErrorIs(t, err, pgx.ErrNoRows, "tenant tables must be invisible without a transaction tenant context")
	return appPool, adminPool
}

func cleanupQRRuntimeOrganization(t *testing.T, pool *pgxpool.Pool, organizationID, applicationID string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	queries := []string{
		`DELETE FROM guliangiam.user_notifications WHERE organization_id = $1::uuid`,
		`DELETE FROM guliangiam.session_governance WHERE organization_id = $1::uuid`,
		`DELETE FROM guliangiam.risk_decisions WHERE organization_id = $1::uuid`,
		`DELETE FROM guliangiam.records WHERE organization_id = $1::uuid`,
		`DELETE FROM guliangiam.outbox WHERE organization_id = $1::uuid`,
		`DELETE FROM guliangiam.sessions USING guliangiam.users WHERE users.id = sessions.user_id AND users.organization_id = $1::uuid`,
		`DELETE FROM guliangiam.qr_code_sessions WHERE organization_id = $1::uuid`,
		`DELETE FROM guliangiam.users WHERE organization_id = $1::uuid`,
		`DELETE FROM guliangiam.applications WHERE id = $2::uuid AND organization_id = $1::uuid`,
		`DELETE FROM guliangiam.organizations WHERE id = $1::uuid`,
	}
	for _, query := range queries {
		args := []any{organizationID}
		if strings.Contains(query, "$2") {
			args = append(args, applicationID)
		}
		_, err := pool.Exec(ctx, query, args...)
		require.NoError(t, err, query)
	}
	var remaining int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.organizations WHERE id = $1::uuid`, organizationID).Scan(&remaining))
	require.Zero(t, remaining)
	for _, table := range []string{"user_notifications", "session_governance", "risk_decisions", "records", "outbox", "qr_code_sessions", "users", "applications"} {
		require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.`+table+` WHERE organization_id = $1::uuid`, organizationID).Scan(&remaining), table)
		require.Zero(t, remaining, table+" must not leak runtime fixtures")
	}
}

type denyingPreLoginDispatcher struct{}

func (denyingPreLoginDispatcher) DispatchPreLogin(context.Context, string, json.RawMessage) (*actionsapp.DispatchResult, error) {
	return &actionsapp.DispatchResult{Allow: false, Reasons: []string{"blocked by runtime policy"}, ActionIDs: []string{"runtime-policy"}}, nil
}
func (denyingPreLoginDispatcher) DispatchPreToken(context.Context, string, json.RawMessage) (*actionsapp.DispatchResult, error) {
	return &actionsapp.DispatchResult{Allow: true}, nil
}
func (denyingPreLoginDispatcher) DispatchPostRegistration(context.Context, string, json.RawMessage) (*actionsapp.DispatchResult, error) {
	return &actionsapp.DispatchResult{Allow: true}, nil
}
func (denyingPreLoginDispatcher) DispatchConsent(context.Context, string, json.RawMessage) (*actionsapp.DispatchResult, error) {
	return &actionsapp.DispatchResult{Allow: true}, nil
}
func (denyingPreLoginDispatcher) DispatchMFA(context.Context, string, json.RawMessage) (*actionsapp.DispatchResult, error) {
	return &actionsapp.DispatchResult{Allow: true}, nil
}

func TestAnonymousQRCodeLifecyclePostgres(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY_CURRENT", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, adminPool := openQRRuntimePools(t, ctx)

	orgID, appID := uuid.NewString(), uuid.NewString()
	slug := "qr-runtime-" + uuid.NewString()
	_, err := adminPool.Exec(ctx, `
		INSERT INTO guliangiam.organizations (id, slug, display_name)
		VALUES ($1::uuid, $2, $2)`, orgID, slug)
	require.NoError(t, err)
	t.Cleanup(func() { cleanupQRRuntimeOrganization(t, adminPool, orgID, appID) })
	_, err = adminPool.Exec(ctx, `
		INSERT INTO guliangiam.applications (id, organization_id, slug, display_name, client_id)
		VALUES ($1::uuid, $2::uuid, $3, $3, $3)`, appID, orgID, slug)
	require.NoError(t, err)

	svc := authapp.Service{Clock: clock.SystemClock{}, UUIDGenerator: platformuuid.V7Generator{}, UOW: postgresuow.New(pool, pool)}
	anonymousCtx := tenantctx.WithTenantScope(ctx, "built-in", "built-in", tenantctx.TenantFilterOptional)
	resolver := svc.UOW.Applications().(interface {
		GetOrganizationIDByIDPublic(context.Context, string) (string, error)
	})
	resolvedOrganizationID, err := resolver.GetOrganizationIDByIDPublic(anonymousCtx, appID)
	require.NoError(t, err)
	require.Equal(t, orgID, resolvedOrganizationID)

	created, err := svc.CreateQRCode(anonymousCtx, authapp.CreateQRCodeCommand{OrganizationID: orgID, ApplicationID: appID})
	require.NoError(t, err, "anonymous creation must resolve the application organization instead of using built-in RLS")
	require.NotEmpty(t, created.Code)
	scannerCtx := tenantctx.WithTenantScope(anonymousCtx, orgID, orgID, tenantctx.TenantFilterStrict)

	otherOrgID, otherAppID := uuid.NewString(), uuid.NewString()
	otherSlug := "qr-runtime-other-" + uuid.NewString()
	_, err = adminPool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1::uuid, $2, $2)`, otherOrgID, otherSlug)
	require.NoError(t, err)
	t.Cleanup(func() { cleanupQRRuntimeOrganization(t, adminPool, otherOrgID, otherAppID) })
	_, err = adminPool.Exec(ctx, `INSERT INTO guliangiam.applications (id, organization_id, slug, display_name, client_id) VALUES ($1::uuid, $2::uuid, $3, $3, $3)`, otherAppID, otherOrgID, otherSlug)
	require.NoError(t, err)
	otherCreated, err := svc.CreateQRCode(anonymousCtx, authapp.CreateQRCodeCommand{OrganizationID: otherOrgID, ApplicationID: otherAppID})
	require.NoError(t, err)
	require.NoError(t, svc.UOW.WithinTransaction(scannerCtx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		_, err := tx.QRCodeSessions().GetByCodeID(ctx, otherCreated.CodeID)
		require.Error(t, err)
		require.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code, "strict tenant A must not read tenant B's QR session")
		return nil
	}))
	var visibleRows int
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.qr_code_sessions WHERE code_id = $1`, otherCreated.CodeID).Scan(&visibleRows))
	require.Equal(t, 1, visibleRows, "the negative assertion must prove RLS hiding rather than a missing fixture")

	// Read the generated code without exposing it in test output.
	var generatedCode string
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT code FROM guliangiam.qr_code_sessions WHERE code_id = $1`, created.CodeID).Scan(&generatedCode))
	qrResolver := svc.UOW.QRCodeSessions().(interface {
		GetOrganizationIDByCodePublic(context.Context, string) (string, error)
	})
	resolvedOrganizationID, err = qrResolver.GetOrganizationIDByCodePublic(anonymousCtx, generatedCode)
	require.NoError(t, err)
	require.Equal(t, orgID, resolvedOrganizationID)
	require.NoError(t, svc.UOW.WithinTransaction(scannerCtx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		_, err := tx.QRCodeSessions().GetByCode(ctx, generatedCode)
		return err
	}))
	result, scannerSessionID, err := svc.ScanQRCode(anonymousCtx, authapp.ScanQRCodeCommand{Code: generatedCode, Username: "qr-runtime-guest"})
	require.NoError(t, err, "anonymous scan must resolve the QR organization before entering the transaction")
	require.True(t, result.IsNewUser)
	require.NotEmpty(t, scannerSessionID)

	polled, err := svc.PollQRCodeStatus(anonymousCtx, created.CodeID)
	require.NoError(t, err)
	require.Equal(t, "scanned", polled.Status)

	var scannerUsername string
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT username FROM guliangiam.qr_code_sessions WHERE code_id = $1`, created.CodeID).Scan(&scannerUsername))
	require.NoError(t, svc.ConfirmQRCode(scannerCtx, authapp.ConfirmQRCodeCommand{
		Code: generatedCode, ScannerUsername: scannerUsername, ScannerOrganizationID: orgID, Approved: true,
	}))

	login, issuedSessionID, err := svc.ExchangeQRCode(anonymousCtx, authapp.ExchangeQRCodeCommand{CodeID: created.CodeID})
	require.NoError(t, err, "anonymous exchange must resolve the QR organization before entering the transaction")
	require.NotEmpty(t, login.SessionID)
	require.NotEmpty(t, issuedSessionID)
	require.NotEqual(t, scannerSessionID, issuedSessionID)
}

func TestQRCodeStatusUpdateRequiresMatchingRevisionPostgres(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY_CURRENT", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, adminPool := openQRRuntimePools(t, ctx)

	orgID, appID := uuid.NewString(), uuid.NewString()
	slug := "qr-revision-" + uuid.NewString()
	_, err := adminPool.Exec(ctx, `
		INSERT INTO guliangiam.organizations (id, slug, display_name)
		VALUES ($1::uuid, $2, $2)`, orgID, slug)
	require.NoError(t, err)
	t.Cleanup(func() { cleanupQRRuntimeOrganization(t, adminPool, orgID, appID) })
	_, err = adminPool.Exec(ctx, `
		INSERT INTO guliangiam.applications (id, organization_id, slug, display_name, client_id)
		VALUES ($1::uuid, $2::uuid, $3, $3, $3)`, appID, orgID, slug)
	require.NoError(t, err)

	svc := authapp.Service{Clock: clock.SystemClock{}, UUIDGenerator: platformuuid.V7Generator{}, UOW: postgresuow.New(pool, pool)}
	anonymousCtx := tenantctx.WithTenantScope(ctx, "built-in", "built-in", tenantctx.TenantFilterOptional)
	created, err := svc.CreateQRCode(anonymousCtx, authapp.CreateQRCodeCommand{OrganizationID: orgID, ApplicationID: appID})
	require.NoError(t, err)
	var code string
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT code FROM guliangiam.qr_code_sessions WHERE code_id = $1`, created.CodeID).Scan(&code))
	_, _, err = svc.ScanQRCode(anonymousCtx, authapp.ScanQRCodeCommand{Code: code, Username: "qr-revision-guest"})
	require.NoError(t, err)
	scannerCtx := tenantctx.WithTenantScope(anonymousCtx, orgID, orgID, tenantctx.TenantFilterStrict)

	var originalRevision, updatedRevision int64
	require.NoError(t, svc.UOW.WithinTransaction(scannerCtx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		current, err := tx.QRCodeSessions().GetByCodeID(ctx, created.CodeID)
		if err != nil {
			return err
		}
		originalRevision = current.Revision
		stale := *current
		stale.Status = "exchanged"
		stale.Revision--
		stale.UpdatedAt = time.Now()
		err = tx.QRCodeSessions().UpdateStatus(ctx, &stale)
		require.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code, "a stale revision must not consume the QR code: %v", err)

		fresh := *current
		fresh.Status = "exchanged"
		fresh.UpdatedAt = time.Now()
		if err := tx.QRCodeSessions().UpdateStatus(ctx, &fresh); err != nil {
			return err
		}
		updated, err := tx.QRCodeSessions().GetByCodeID(ctx, created.CodeID)
		if err != nil {
			return err
		}
		updatedRevision = updated.Revision
		require.Equal(t, "exchanged", updated.Status)
		return nil
	}))
	require.Equal(t, originalRevision+1, updatedRevision)
}

type runtimeDenyingRiskEvaluator struct {
	service apprisk.Service
}

func (e runtimeDenyingRiskEvaluator) EvaluateAndRecordLoginRisk(ctx context.Context, tx riskdomain.LoginRiskTx, command riskdomain.LoginRiskCommand) (riskdomain.LoginRiskResult, error) {
	if _, exchange := command.Signals["code_id"]; exchange {
		command.Signals = map[string]any{"is_tor": true, "is_vpn": true}
	}
	return e.service.EvaluateAndRecordLoginRisk(ctx, tx, command)
}

func TestAnonymousQRCodeExchangeRiskDenialPreservesConfirmedCodePostgres(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY_CURRENT", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, adminPool := openQRRuntimePools(t, ctx)

	orgID, appID := uuid.NewString(), uuid.NewString()
	slug := "qr-risk-rollback-" + uuid.NewString()
	_, err := adminPool.Exec(ctx, `
		INSERT INTO guliangiam.organizations (id, slug, display_name)
		VALUES ($1::uuid, $2, $2)`, orgID, slug)
	require.NoError(t, err)
	t.Cleanup(func() { cleanupQRRuntimeOrganization(t, adminPool, orgID, appID) })
	_, err = adminPool.Exec(ctx, `
		INSERT INTO guliangiam.applications (id, organization_id, slug, display_name, client_id)
		VALUES ($1::uuid, $2::uuid, $3, $3, $3)`, appID, orgID, slug)
	require.NoError(t, err)

	uow := postgresuow.New(pool, pool)
	svc := authapp.Service{
		Clock: clock.SystemClock{}, UUIDGenerator: platformuuid.V7Generator{}, UOW: uow,
		RiskEvaluator: runtimeDenyingRiskEvaluator{service: apprisk.NewService(uow)},
	}
	anonymousCtx := tenantctx.WithTenantScope(ctx, "built-in", "built-in", tenantctx.TenantFilterOptional)
	created, err := svc.CreateQRCode(anonymousCtx, authapp.CreateQRCodeCommand{OrganizationID: orgID, ApplicationID: appID})
	require.NoError(t, err)
	var code string
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT code FROM guliangiam.qr_code_sessions WHERE code_id = $1`, created.CodeID).Scan(&code))
	scan, _, err := svc.ScanQRCode(anonymousCtx, authapp.ScanQRCodeCommand{Code: code, Username: "qr-risk-guest"})
	require.NoError(t, err)
	require.True(t, scan.IsNewUser)
	var username string
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT username FROM guliangiam.qr_code_sessions WHERE code_id = $1`, created.CodeID).Scan(&username))
	require.NoError(t, svc.ConfirmQRCode(tenantctx.WithTenantScope(anonymousCtx, orgID, orgID, tenantctx.TenantFilterStrict), authapp.ConfirmQRCodeCommand{
		Code: code, ScannerUsername: username, ScannerOrganizationID: orgID, Approved: true,
	}))

	_, sessionID, err := svc.ExchangeQRCode(anonymousCtx, authapp.ExchangeQRCodeCommand{CodeID: created.CodeID})
	require.Error(t, err)
	require.Empty(t, sessionID)
	var status string
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT status FROM guliangiam.qr_code_sessions WHERE code_id = $1`, created.CodeID).Scan(&status),
		"risk rejection must roll back the one-time code consumption so the user can retry")
	require.Equal(t, "confirmed", status)
	var decisions int
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.risk_decisions WHERE organization_id = $1::uuid AND decision = 'deny'`, orgID).Scan(&decisions))
	require.Equal(t, 1, decisions, "independent denial evidence must survive the caller rollback")
}

type exchangeReadBarrierUOW struct {
	appuow.AuthUoW
	reads   chan struct{}
	release chan struct{}
}

func (u *exchangeReadBarrierUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return u.AuthUoW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		return fn(ctx, &exchangeReadBarrierTx{UnitOfWork: tx, reads: u.reads, release: u.release})
	})
}

type exchangeReadBarrierTx struct {
	appuow.UnitOfWork
	reads   chan struct{}
	release chan struct{}
}

func (tx *exchangeReadBarrierTx) QRCodeSessions() qrcodedomain.Repository {
	return &exchangeReadBarrierQRRepository{Repository: tx.UnitOfWork.QRCodeSessions(), reads: tx.reads, release: tx.release}
}

type exchangeReadBarrierQRRepository struct {
	qrcodedomain.Repository
	reads   chan struct{}
	release chan struct{}
}

func (r *exchangeReadBarrierQRRepository) GetByCodeID(ctx context.Context, codeID string) (*qrcodedomain.Session, error) {
	session, err := r.Repository.GetByCodeID(ctx, codeID)
	if err != nil {
		return nil, err
	}
	r.reads <- struct{}{}
	select {
	case <-r.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return session, nil
}

func TestAnonymousQRCodeConcurrentExchangeSingleWinnerPostgres(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY_CURRENT", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, adminPool := openQRRuntimePools(t, ctx)

	orgID, appID := uuid.NewString(), uuid.NewString()
	slug := "qr-concurrent-" + uuid.NewString()
	_, err := adminPool.Exec(ctx, `
		INSERT INTO guliangiam.organizations (id, slug, display_name)
		VALUES ($1::uuid, $2, $2)`, orgID, slug)
	require.NoError(t, err)
	t.Cleanup(func() { cleanupQRRuntimeOrganization(t, adminPool, orgID, appID) })
	_, err = adminPool.Exec(ctx, `
		INSERT INTO guliangiam.applications (id, organization_id, slug, display_name, client_id)
		VALUES ($1::uuid, $2::uuid, $3, $3, $3)`, appID, orgID, slug)
	require.NoError(t, err)

	svc := authapp.Service{Clock: clock.SystemClock{}, UUIDGenerator: platformuuid.V7Generator{}, UOW: postgresuow.New(pool, pool)}
	anonymousCtx := tenantctx.WithTenantScope(ctx, "built-in", "built-in", tenantctx.TenantFilterOptional)
	created, err := svc.CreateQRCode(anonymousCtx, authapp.CreateQRCodeCommand{OrganizationID: orgID, ApplicationID: appID})
	require.NoError(t, err)
	var code string
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT code FROM guliangiam.qr_code_sessions WHERE code_id = $1`, created.CodeID).Scan(&code))
	scan, scannerSessionID, err := svc.ScanQRCode(anonymousCtx, authapp.ScanQRCodeCommand{Code: code, Username: "qr-concurrent-guest"})
	require.NoError(t, err)
	require.True(t, scan.IsNewUser)
	require.NotEmpty(t, scannerSessionID)
	var baselineSessionCount int
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.sessions s JOIN guliangiam.users u ON u.id = s.user_id WHERE u.organization_id = $1::uuid`, orgID).Scan(&baselineSessionCount))
	var username string
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT username FROM guliangiam.qr_code_sessions WHERE code_id = $1`, created.CodeID).Scan(&username))
	require.NoError(t, svc.ConfirmQRCode(tenantctx.WithTenantScope(anonymousCtx, orgID, orgID, tenantctx.TenantFilterStrict), authapp.ConfirmQRCodeCommand{
		Code: code, ScannerUsername: username, ScannerOrganizationID: orgID, Approved: true,
	}))

	reads := make(chan struct{}, 2)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseBarrier := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseBarrier)
	svc.UOW = &exchangeReadBarrierUOW{AuthUoW: svc.UOW, reads: reads, release: release}

	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, _, exchangeErr := svc.ExchangeQRCode(anonymousCtx, authapp.ExchangeQRCodeCommand{CodeID: created.CodeID})
			results <- exchangeErr
		}()
	}
	close(start)
	for range 2 {
		select {
		case <-reads:
		case <-time.After(5 * time.Second):
			releaseBarrier()
			t.Fatal("both exchanges must read the same confirmed revision before either attempts the conditional update")
		}
	}
	releaseBarrier()
	successes := 0
	for range 2 {
		if exchangeErr := <-results; exchangeErr == nil {
			successes++
		}
	}
	require.Equal(t, 1, successes, "only one concurrent exchange may commit")
	var sessionCount, qrCount int
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.sessions s JOIN guliangiam.users u ON u.id = s.user_id WHERE u.organization_id = $1::uuid`, orgID).Scan(&sessionCount))
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.qr_code_sessions WHERE code_id = $1`, created.CodeID).Scan(&qrCount))
	require.Equal(t, baselineSessionCount+1, sessionCount, "the losing exchange must not create another initiator session")
	require.Zero(t, qrCount)
}

func TestAnonymousQRCodePolicyDenialAuditPostgres(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY_CURRENT", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, adminPool := openQRRuntimePools(t, ctx)

	orgID, appID := uuid.NewString(), uuid.NewString()
	slug := "qr-deny-" + uuid.NewString()
	_, err := adminPool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1::uuid, $2, $2)`, orgID, slug)
	require.NoError(t, err)
	_, err = adminPool.Exec(ctx, `INSERT INTO guliangiam.applications (id, organization_id, slug, display_name, client_id) VALUES ($1::uuid, $2::uuid, $3, $3, $3)`, appID, orgID, slug)
	require.NoError(t, err)
	t.Cleanup(func() { cleanupQRRuntimeOrganization(t, adminPool, orgID, appID) })

	svc := authapp.Service{
		Clock: clock.SystemClock{}, UUIDGenerator: platformuuid.V7Generator{}, UOW: postgresuow.New(pool, pool),
		Actions: denyingPreLoginDispatcher{},
	}
	anonymousCtx := tenantctx.WithTenantScope(ctx, "built-in", "built-in", tenantctx.TenantFilterOptional)
	created, err := svc.CreateQRCode(anonymousCtx, authapp.CreateQRCodeCommand{OrganizationID: orgID, ApplicationID: appID})
	require.NoError(t, err)
	var code string
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT code FROM guliangiam.qr_code_sessions WHERE code_id = $1`, created.CodeID).Scan(&code))

	_, sessionID, err := svc.ScanQRCode(anonymousCtx, authapp.ScanQRCodeCommand{Code: code, Username: "qr-denied-guest"})
	require.Error(t, err)
	require.Empty(t, sessionID)
	var userCount, sessionCount int
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.users WHERE organization_id = $1::uuid`, orgID).Scan(&userCount))
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.sessions s JOIN guliangiam.users u ON u.id = s.user_id WHERE u.organization_id = $1::uuid`, orgID).Scan(&sessionCount))
	require.Zero(t, userCount, "policy denial must roll back the guest account")
	require.Zero(t, sessionCount, "policy denial must not issue a scanner session")

	var actorID sql.NullString
	var deniedUserID string
	require.NoError(t, adminPool.QueryRow(ctx, `
		SELECT actor_id::text, metadata->'input'->>'user_id'
		FROM guliangiam.records
		WHERE organization_id = $1::uuid AND action = 'actions.pre_login.denied'`, orgID).
		Scan(&actorID, &deniedUserID))
	require.False(t, actorID.Valid, "independent audit cannot reference an uncommitted user")
	require.NotEmpty(t, deniedUserID)
	var outboxCount int
	require.NoError(t, adminPool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.outbox WHERE aggregate_id = $1 AND event_type = 'actions.pre_login.denied'`, orgID).Scan(&outboxCount))
	require.Equal(t, 1, outboxCount)
}

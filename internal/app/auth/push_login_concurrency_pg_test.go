package auth

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

type pushLoginPGFixture struct {
	orgID       string
	appID       string
	userID      string
	username    string
	challengeID string
	rawToken    string
	pendingIDs  []string
}

func newPushLoginPGPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	t.Setenv("ENCRYPTION_KEY_CURRENT", "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is not set; skipping real PostgreSQL Push MFA test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	config, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SELECT set_config('app.current_role', 'super_admin', false)`)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	require.NoError(t, pool.Ping(ctx))
	t.Cleanup(pool.Close)
	return pool
}

func seedPushLoginPGFixture(t *testing.T, pool *pgxpool.Pool) pushLoginPGFixture {
	t.Helper()
	fixture := pushLoginPGFixture{
		orgID: uuid.NewString(), appID: uuid.NewString(), userID: uuid.NewString(),
		challengeID: uuid.NewString(), rawToken: "gl_pat_" + strings.ReplaceAll(uuid.NewString(), "-", ""),
		pendingIDs: []string{uuid.NewString(), uuid.NewString()},
	}
	suffix := strings.ReplaceAll(fixture.orgID[:8], "-", "")
	fixture.username = "push-login-" + suffix
	now := time.Now().UTC()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `SELECT set_config('app.current_role', 'super_admin', true)`)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1::uuid, $2, $3)`,
		fixture.orgID, "push-login-"+suffix, "Push login fixture")
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.applications (id, organization_id, slug, display_name) VALUES ($1::uuid, $2::uuid, $3, $4)`,
		fixture.appID, fixture.orgID, "push-login-app-"+suffix, "Push login app")
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1::uuid, $2::uuid, $3)`,
		fixture.userID, fixture.orgID, fixture.username)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.user_mfa_config (user_id, preferred_mfa_type, mfa_push_receiver, mfa_push_provider, mfa_push_enabled) VALUES ($1::uuid, 'push', 'receiver', 'provider', true)`,
		fixture.userID)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.user_mfa_methods (id, user_id, method_type, enabled, verified) VALUES ($1::uuid, $2::uuid, 'push', true, true)`,
		uuid.NewString(), fixture.userID)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.login_challenges (id, organization_id, user_id, application_id, status, method_type, verified_at, expires_at) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'approved', 'push', $5, $6)`,
		fixture.challengeID, fixture.orgID, fixture.userID, fixture.appID, now, now.Add(time.Hour))
	require.NoError(t, err)
	for _, challengeID := range fixture.pendingIDs {
		_, err = tx.Exec(ctx, `INSERT INTO guliangiam.login_challenges (id, organization_id, user_id, application_id, status, method_type, expires_at) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'push_pending', 'push', $5)`,
			challengeID, fixture.orgID, fixture.userID, fixture.appID, now.Add(time.Hour))
		require.NoError(t, err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.access_tokens (id, user_id, application_id, token_hash, token_prefix, scopes, audience, expires_at, created_at, updated_at) VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 'gl_pat_', $5, $6, $7, $8, $8)`,
		uuid.NewString(), fixture.userID, fixture.appID, platformcrypto.HashTokenValue(fixture.rawToken), []string{"openid"}, []string{"push-login"}, now.Add(time.Hour), now)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		cleanupTx, beginErr := pool.Begin(cleanupCtx)
		if beginErr != nil {
			return
		}
		defer cleanupTx.Rollback(cleanupCtx)
		_, _ = cleanupTx.Exec(cleanupCtx, `SELECT set_config('app.current_role', 'super_admin', true)`)
		_, _ = cleanupTx.Exec(cleanupCtx, `DELETE FROM guliangiam.records WHERE actor_id = $1 OR resource_id = $2 OR resource_id = ANY($3::uuid[])`, fixture.userID, fixture.challengeID, fixture.pendingIDs)
		_, _ = cleanupTx.Exec(cleanupCtx, `DELETE FROM guliangiam.outbox WHERE aggregate_id = $1 OR aggregate_id = $2 OR aggregate_id = ANY($3::uuid[])`, fixture.userID, fixture.challengeID, fixture.pendingIDs)
		_, _ = cleanupTx.Exec(cleanupCtx, `DELETE FROM guliangiam.users WHERE id = $1`, fixture.userID)
		_, _ = cleanupTx.Exec(cleanupCtx, `DELETE FROM guliangiam.applications WHERE id = $1`, fixture.appID)
		_, _ = cleanupTx.Exec(cleanupCtx, `DELETE FROM guliangiam.organizations WHERE id = $1`, fixture.orgID)
		_ = cleanupTx.Commit(cleanupCtx)
	})
	return fixture
}

func newPushLoginPGService(pool *pgxpool.Pool) *Service {
	return &Service{Clock: clock.SystemClock{}, UUIDGenerator: platformuuid.V7Generator{}, UOW: postgresuow.New(pool)}
}

func TestPushLoginConcurrentConsumeCommitsOneSessionAndAuditPair(t *testing.T) {
	pool := newPushLoginPGPool(t)
	fixture := seedPushLoginPGFixture(t, pool)
	svc := newPushLoginPGService(pool)
	const attempts = 8
	start := make(chan struct{})
	errs := make([]error, attempts)
	sessionIDs := make([]string, attempts)
	var wg sync.WaitGroup
	for i := range attempts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			result, err := svc.Login(context.Background(), LoginCommand{
				OrganizationSlug: "push-login-" + strings.ReplaceAll(fixture.orgID[:8], "-", ""),
				Username:         fixture.username, ApplicationID: fixture.appID,
				ChallengeID: fixture.challengeID, MfaType: mfaTypePush,
			})
			errs[i] = err
			if result != nil {
				sessionIDs[i] = result.SessionID
			}
		}(i)
	}
	close(start)
	wg.Wait()
	succeeded := 0
	for i, err := range errs {
		if err == nil {
			succeeded++
			require.NotEmpty(t, sessionIDs[i])
			continue
		}
		require.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code, "attempt %d: %v", i, err)
	}
	require.Equal(t, 1, succeeded, "exactly one concurrent Push login must succeed")
	ctx := context.Background()
	var challengeCount, sessionCount, auditCount, outboxCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.login_challenges WHERE id = $1`, fixture.challengeID).Scan(&challengeCount))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.sessions WHERE user_id = $1 AND application_id = $2`, fixture.userID, fixture.appID).Scan(&sessionCount))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.records WHERE resource_id = $1 AND action = 'mfa.challenge.deleted'`, fixture.challengeID).Scan(&auditCount))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.outbox WHERE aggregate_id = $1 AND event_type = 'mfa.challenge.deleted'`, fixture.challengeID).Scan(&outboxCount))
	require.Zero(t, challengeCount)
	require.Equal(t, 1, sessionCount)
	require.Equal(t, 1, auditCount)
	require.Equal(t, 1, outboxCount)
}

func TestPushMfaOpaqueBearerBindsRealTokenToChallenge(t *testing.T) {
	pool := newPushLoginPGPool(t)
	fixture := seedPushLoginPGFixture(t, pool)
	svc := newPushLoginPGService(pool)
	ctx := context.Background()
	session, err := svc.ResolvePushMfaBearerSession(ctx, fixture.rawToken, time.Now())
	require.NoError(t, err)
	require.Equal(t, fixture.userID, session.UserID)
	require.Equal(t, fixture.orgID, session.OrganizationID)
	require.Equal(t, fixture.appID, session.ApplicationID)
	_, err = svc.ApproveLoginChallenge(ctx, LoginChallengeCommand{
		ChallengeID: fixture.challengeID, SessionUserID: session.UserID,
		SessionOrganizationID: session.OrganizationID, SessionAccessToken: fixture.rawToken,
	})
	require.Error(t, err)
	require.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code)
	challenge, err := svc.GetLoginChallenge(ctx, LoginChallengeCommand{
		ChallengeID: fixture.challengeID, SessionUserID: session.UserID,
		SessionOrganizationID: session.OrganizationID, SessionAccessToken: fixture.rawToken,
	})
	require.NoError(t, err)
	require.Equal(t, "approved", challenge.State)

	command := LoginChallengeCommand{SessionUserID: session.UserID, SessionOrganizationID: session.OrganizationID, SessionAccessToken: fixture.rawToken}
	command.ChallengeID = fixture.pendingIDs[0]
	_, err = svc.GetLoginChallenge(ctx, command)
	require.NoError(t, err)
	_, err = svc.RejectLoginChallenge(ctx, command)
	require.NoError(t, err)
	_, err = svc.Login(ctx, LoginCommand{
		OrganizationSlug: session.OrganizationSlug, Username: session.Username,
		ApplicationID: session.ApplicationID, ChallengeID: command.ChallengeID, MfaType: mfaTypePush,
	})
	require.Error(t, err)
	require.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code)

	command.ChallengeID = fixture.pendingIDs[1]
	_, err = svc.ApproveLoginChallenge(ctx, command)
	require.NoError(t, err)
	challenge, err = svc.GetLoginChallenge(ctx, command)
	require.NoError(t, err)
	require.Equal(t, "approved", challenge.State)
	result, err := svc.Login(ctx, LoginCommand{
		OrganizationSlug: session.OrganizationSlug, Username: session.Username,
		ApplicationID: session.ApplicationID, ChallengeID: command.ChallengeID, MfaType: mfaTypePush,
	})
	require.NoError(t, err)
	require.NotEmpty(t, result.SessionID)
	var sessionCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.sessions WHERE user_id = $1 AND application_id = $2`, fixture.userID, fixture.appID).Scan(&sessionCount))
	require.Equal(t, 1, sessionCount)
}

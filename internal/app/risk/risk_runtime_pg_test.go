package risk_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apprisk "github.com/guliangiam/guliangiam/internal/app/risk"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainrisk "github.com/guliangiam/guliangiam/internal/domain/risk"
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

// TestAnonymousRiskRejectionEvidencePostgres proves denial/challenge evidence
// survives the caller rollback without referencing an uncommitted user.
func TestAnonymousRiskRejectionEvidencePostgres(t *testing.T) {
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is required for the risk runtime test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	orgID := uuid.NewString()
	slug := "risk-anonymous-" + uuid.NewString()
	_, err = pool.Exec(ctx, `
		INSERT INTO guliangiam.organizations (id, slug, display_name)
		VALUES ($1::uuid, $2, $2)`, orgID, slug)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		for _, query := range []string{
			`DELETE FROM guliangiam.user_notifications WHERE organization_id = $1::uuid`,
			`DELETE FROM guliangiam.risk_decisions WHERE organization_id = $1::uuid`,
			`DELETE FROM guliangiam.records WHERE organization_id = $1::uuid`,
			`DELETE FROM guliangiam.outbox WHERE organization_id = $1::uuid`,
			`DELETE FROM guliangiam.organizations WHERE id = $1::uuid`,
		} {
			_, cleanupErr := pool.Exec(cleanupCtx, query, orgID)
			require.NoError(t, cleanupErr, query)
		}
	})
	uow := postgresuow.New(pool)
	svc := apprisk.NewService(uow)
	systemCtx := tenantctx.System(ctx)
	ip := "203.0.113.44"

	for _, tc := range []struct {
		decision string
		signals  map[string]any
	}{
		{decision: "challenge", signals: map[string]any{"is_tor": true}},
		{decision: "deny", signals: map[string]any{"is_tor": true, "is_vpn": true}},
	} {
		t.Run(tc.decision, func(t *testing.T) {
			var decisionID string
			err := uow.WithinTransaction(systemCtx, func(ctx context.Context, tx appuow.UnitOfWork) error {
				result, err := svc.EvaluateAndRecordLoginRisk(ctx, tx, domainrisk.LoginRiskCommand{
					OrganizationID: orgID,
					LoginChannel:   "qrcode",
					IP:             &ip,
					UserAgent:      "anonymous-qr-runtime-test",
					Signals:        tc.signals,
				})
				if err != nil {
					return err
				}
				decisionID = result.DecisionID
				return errors.New("channel rejects before account creation")
			})
			require.ErrorContains(t, err, "channel rejects before account creation")
			require.NotEmpty(t, decisionID)

			var storedUserID sql.NullString
			var storedDecision string
			require.NoError(t, pool.QueryRow(ctx, `
				SELECT user_id::text, decision FROM guliangiam.risk_decisions WHERE id = $1`, decisionID).
				Scan(&storedUserID, &storedDecision))
			assert.False(t, storedUserID.Valid, "anonymous rejection evidence cannot reference an uncommitted user")
			assert.Equal(t, tc.decision, storedDecision)

			var outboxCount int
			require.NoError(t, pool.QueryRow(ctx, `
				SELECT COUNT(*) FROM guliangiam.outbox
				WHERE aggregate_id = $1 AND event_type = 'risk.evaluation.completed'`, decisionID).Scan(&outboxCount))
			assert.Equal(t, 1, outboxCount, "rejection audit evidence must survive the caller rollback")
		})
	}
}

func TestRiskDecisionAppealAuditPostgres(t *testing.T) {
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is required for the risk runtime test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	var orgID, userID string
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT u.organization_id::text, u.id::text
		FROM guliangiam.users u JOIN guliangiam.organizations o ON o.id = u.organization_id
		WHERE u.username = 'admin' AND o.slug = 'built-in' LIMIT 1`).Scan(&orgID, &userID))

	uow := postgresuow.New(pool)
	svc := apprisk.NewService(uow)
	systemCtx := tenantctx.System(ctx)
	ip := "203.0.113.10"

	var decisionID, decision string
	require.NoError(t, uow.WithinTransaction(systemCtx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		result, err := svc.EvaluateAndRecordLoginRisk(ctx, tx, domainrisk.LoginRiskCommand{
			OrganizationID: orgID,
			UserID:         &userID,
			LoginChannel:   "password",
			IP:             &ip,
			UserAgent:      "curl/8.4.0",
			Signals:        map[string]any{"new_device": true, "impossible_travel": true},
		})
		if err != nil {
			return err
		}
		decisionID = result.DecisionID
		decision = result.Decision
		return nil
	}))
	require.NotEmpty(t, decisionID)

	current, err := svc.GetDecision(systemCtx, orgID, decisionID)
	require.NoError(t, err)
	require.Equal(t, decision, current.Decision)

	metadata := apprisk.CommandMetadata{
		ActorID: userID, IPAddress: "203.0.113.10", UserAgent: "risk-runtime-test",
		Surface: "test", RequestID: "risk-runtime-1", TraceID: "risk-trace-1",
	}
	reviewRevision := current.Revision
	reviewed, err := svc.ReviewDecision(systemCtx, apprisk.ReviewDecisionCommand{
		OrganizationID: orgID, DecisionID: decisionID, NewDecision: domainrisk.DecisionDeny,
		Reason: "confirmed anomalous login", ExpectedRevision: &reviewRevision, Metadata: metadata,
	})
	require.NoError(t, err)
	require.Equal(t, string(domainrisk.DecisionDeny), reviewed.Decision)

	appealRevision := reviewed.Revision
	submitted, err := svc.SubmitAppeal(systemCtx, apprisk.SubmitAppealCommand{
		OrganizationID: orgID, DecisionID: decisionID,
		Reason: "the anomalous network was a corporate VPN", ExpectedRevision: &appealRevision, Metadata: metadata,
	})
	require.NoError(t, err)
	require.Equal(t, string(domainrisk.AppealPending), string(submitted.Workflow.Appeal.Status))

	resolveRevision := submitted.Revision
	resolved, err := svc.ResolveAppeal(systemCtx, apprisk.ResolveAppealCommand{
		OrganizationID: orgID, DecisionID: decisionID, Resolution: domainrisk.AppealAccepted,
		Reason: "VPN evidence verified", ExpectedRevision: &resolveRevision, Metadata: metadata,
	})
	require.NoError(t, err)
	require.Equal(t, string(apprisk.AppealAccepted), string(resolved.Workflow.Appeal.Status))
	require.Equal(t, string(domainrisk.DecisionDeny), resolved.Decision, "appeal acceptance must not bypass enforcement")

	// The audit chain written with decision + review + appeal must verify.
	integrity, err := svc.VerifyAuditIntegrity(systemCtx, apprisk.AuditIntegrityQuery{OrganizationID: orgID})
	require.NoError(t, err)
	require.NotNil(t, integrity)
	require.True(t, integrity.Valid)
	require.GreaterOrEqual(t, integrity.TotalCount, 3)
}

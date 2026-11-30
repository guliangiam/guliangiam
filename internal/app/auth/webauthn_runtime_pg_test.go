package auth

import (
	"context"
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
	platformwebauthn "github.com/guliangiam/guliangiam/internal/platform/webauthn"
)

func openWebAuthnRuntimePools(t *testing.T, ctx context.Context) (*pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is required for the WebAuthn runtime test")
	}
	adminDSN := os.Getenv("GIAM_TEST_PG_ADMIN_DSN")
	if adminDSN == "" {
		t.Skip("GIAM_TEST_PG_ADMIN_DSN is required for WebAuthn fixtures and assertions")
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

func cleanupWebAuthnRuntimeOrganization(t *testing.T, pool *pgxpool.Pool, organizationID, applicationID string) {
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
		`DELETE FROM guliangiam.webauthn_challenges WHERE organization_id = $1::uuid`,
		`DELETE FROM guliangiam.webauthn_credentials WHERE user_id IN (SELECT id FROM guliangiam.users WHERE organization_id = $1::uuid)`,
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
}

func TestWebAuthnAuthenticationLifecyclePostgres(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY_CURRENT", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://login.example.com")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	appPool, adminPool := openWebAuthnRuntimePools(t, ctx)

	suffix := uuid.NewString()
	organizationID := uuid.NewString()
	applicationID := uuid.NewString()
	userID := uuid.NewString()
	credentialRowID := uuid.NewString()
	credentialID := []byte("webauthn-runtime-" + suffix)
	organizationSlug := "wa-runtime-" + suffix
	username := "wa-runtime-user-" + suffix

	_, err := adminPool.Exec(ctx, `
		INSERT INTO guliangiam.organizations (id, slug, display_name)
		VALUES ($1::uuid, $2, $2)`, organizationID, organizationSlug)
	require.NoError(t, err)
	t.Cleanup(func() { cleanupWebAuthnRuntimeOrganization(t, adminPool, organizationID, applicationID) })
	_, err = adminPool.Exec(ctx, `
		INSERT INTO guliangiam.applications (id, organization_id, slug, display_name, client_id)
		VALUES ($1::uuid, $2::uuid, $3, $3, $3)`, applicationID, organizationID, organizationSlug)
	require.NoError(t, err)
	_, err = adminPool.Exec(ctx, `
		INSERT INTO guliangiam.users (id, organization_id, username)
		VALUES ($1::uuid, $2::uuid, $3)`, userID, organizationID, username)
	require.NoError(t, err)
	_, err = adminPool.Exec(ctx, `
		INSERT INTO guliangiam.webauthn_credentials
			(id, user_id, credential_id, public_key, attestation_type, transport, sign_count, name, status)
		VALUES ($1::uuid, $2::uuid, $3, $4, 'none', '{}', 0, 'Runtime passkey', 'active')`,
		credentialRowID, userID, credentialID, []byte{1, 2, 3})
	require.NoError(t, err)

	service := Service{
		Clock: clock.SystemClock{}, UUIDGenerator: platformuuid.V7Generator{},
		UOW: postgresuow.New(appPool, appPool), WebAuthnAllowedOrigins: []string{"https://login.example.com"},
	}
	begin, err := service.WebAuthnAuthenticationBegin(ctx, WebAuthnAuthenticationBeginCommand{
		OrganizationSlug: organizationSlug,
		Username:         username,
	})
	require.NoError(t, err, "begin must read tenant data through the restricted role with an active transaction scope")
	require.NotEmpty(t, begin.ChallengeID)
	require.Equal(t, []string{base64.RawURLEncoding.EncodeToString(credentialID)}, begin.AllowedCredentialIDs)

	clientData, authenticatorData, signature, publicKey := signWebAuthnAssertionWithOrigin(
		t, begin.RelyingPartyID, begin.Challenge, "https://login.example.com", 1,
	)
	_, err = adminPool.Exec(ctx, `
		UPDATE guliangiam.webauthn_credentials SET public_key = $2 WHERE id = $1::uuid`,
		credentialRowID, publicKey)
	require.NoError(t, err)
	var storedPublicKey []byte
	require.NoError(t, adminPool.QueryRow(ctx, `
		SELECT public_key FROM guliangiam.webauthn_credentials WHERE id = $1::uuid`,
		credentialRowID).Scan(&storedPublicKey))
	require.Equal(t, publicKey, storedPublicKey)
	_, err = platformwebauthn.VerifyAssertion(
		begin.Challenge, begin.RelyingPartyID, clientData, authenticatorData, signature,
		storedPublicKey, 0, []string{"https://login.example.com"}, false,
	)
	require.NoError(t, err, "the persisted credential and generated assertion must verify independently")
	result, sessionID, err := service.WebAuthnAuthenticationFinish(ctx, WebAuthnAuthenticationFinishCommand{
		OrganizationSlug:  organizationSlug,
		Username:          username,
		ApplicationID:     applicationID,
		ChallengeID:       begin.ChallengeID,
		Challenge:         begin.Challenge,
		CredentialID:      base64.RawURLEncoding.EncodeToString(credentialID),
		ClientDataJSON:    clientData,
		AuthenticatorData: authenticatorData,
		Signature:         signature,
	})
	require.NoError(t, err, "finish must consume the challenge and issue a session under FORCE RLS")
	require.NotNil(t, result)
	require.NotEmpty(t, sessionID)
	require.Equal(t, sessionID, result.SessionID)

	var consumed bool
	var signCount int64
	var sessionCount int
	require.NoError(t, adminPool.QueryRow(ctx, `
		SELECT consumed_at IS NOT NULL FROM guliangiam.webauthn_challenges WHERE id = $1::uuid`,
		begin.ChallengeID).Scan(&consumed))
	require.True(t, consumed)
	require.NoError(t, adminPool.QueryRow(ctx, `
		SELECT sign_count FROM guliangiam.webauthn_credentials WHERE id = $1::uuid`,
		credentialRowID).Scan(&signCount))
	require.EqualValues(t, 1, signCount)
	require.NoError(t, adminPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM guliangiam.sessions WHERE id = $1::uuid AND user_id = $2::uuid`,
		sessionID, userID).Scan(&sessionCount))
	require.Equal(t, 1, sessionCount)

	_, replaySessionID, err := service.WebAuthnAuthenticationFinish(ctx, WebAuthnAuthenticationFinishCommand{
		OrganizationSlug:  organizationSlug,
		Username:          username,
		ApplicationID:     applicationID,
		ChallengeID:       begin.ChallengeID,
		Challenge:         begin.Challenge,
		CredentialID:      base64.RawURLEncoding.EncodeToString(credentialID),
		ClientDataJSON:    clientData,
		AuthenticatorData: authenticatorData,
		Signature:         signature,
	})
	require.Error(t, err)
	require.Empty(t, replaySessionID)
	require.NoError(t, adminPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM guliangiam.sessions WHERE user_id = $1::uuid`, userID).Scan(&sessionCount))
	require.Equal(t, 1, sessionCount)
}

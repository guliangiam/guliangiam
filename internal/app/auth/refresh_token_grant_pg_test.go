package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	apptokens "github.com/guliangiam/guliangiam/internal/app/tokens"
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

type pgRefreshExchanger struct{ tokens apptokens.Service }

func (a pgRefreshExchanger) ExchangeRefreshToken(ctx context.Context, request RefreshTokenExchangeRequest) (RefreshTokenExchangeResult, error) {
	issued, err := a.tokens.RefreshAccessToken(ctx, apptokens.RefreshAccessTokenCommand{
		OrganizationID: request.OrganizationID,
		ApplicationID:  request.ApplicationID,
		RefreshToken:   request.RefreshToken,
	})
	if err != nil {
		return RefreshTokenExchangeResult{}, err
	}
	return RefreshTokenExchangeResult{
		AccessToken: issued.TokenValue, RefreshToken: issued.RefreshToken,
		ExpiresAt: issued.ExpiresAt, Scopes: issued.Scopes, TokenType: "Bearer",
	}, nil
}

func tokenHashForTest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// TestExchangeRefreshTokenPostgres is the real-PostgreSQL evidence for
// OPEN-API-63: the refresh_token grant authenticates the client, rotates the
// token pair and revokes the old refresh token.
func TestExchangeRefreshTokenPostgres(t *testing.T) {
	pool := newPushLoginPGPool(t)
	fixture := seedPushLoginPGFixture(t, pool)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	clientID := uuid.NewString()
	_, err := pool.Exec(ctx, "UPDATE guliangiam.applications SET client_id = $1 WHERE id = $2::uuid", clientID, fixture.appID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "INSERT INTO guliangiam.app_oauth_config (application_id, grant_types) VALUES ($1::uuid, $2)", fixture.appID, []string{"refresh_token"})
	require.NoError(t, err)

	accessID, refreshID := uuid.NewString(), uuid.NewString()
	oldAccess, oldRefresh := "gl_pat_pg_"+uuid.NewString(), "gl_prt_pg_"+uuid.NewString()
	now := time.Now().UTC()
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, query, args...)
		require.NoError(t, err)
	}
	exec("DELETE FROM guliangiam.refresh_tokens WHERE token_hash = $1", tokenHashForTest(oldRefresh))
	exec("DELETE FROM guliangiam.access_tokens WHERE token_hash = $1", tokenHashForTest(oldAccess))
	exec("INSERT INTO guliangiam.access_tokens (id, user_id, application_id, token_hash, token_prefix, scopes, audience, expires_at, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$8,$8)",
		accessID, fixture.userID, fixture.appID, tokenHashForTest(oldAccess), "gl_pat", []string{"openid", "profile"}, []string{"api"}, now.Add(time.Hour))
	exec("INSERT INTO guliangiam.refresh_tokens (id, user_id, application_id, token_hash, token_prefix, scopes, audience, access_token_id, family_id, expires_at, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$1,$9,$9,$9)",
		refreshID, fixture.userID, fixture.appID, tokenHashForTest(oldRefresh), "gl_prt", []string{"openid", "profile"}, []string{"api"}, accessID, now.Add(24*time.Hour))
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM guliangiam.refresh_tokens WHERE id = $1", refreshID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM guliangiam.access_tokens WHERE id = $1", accessID)
	})

	uow := postgresuow.New(pool)
	tokensService := apptokens.NewService(clock.SystemClock{}, platformuuid.V7Generator{}, uow)
	svc := &Service{
		Clock:         clock.SystemClock{},
		UUIDGenerator: platformuuid.V7Generator{},
		UOW:           uow,
		RefreshTokens: pgRefreshExchanger{tokens: tokensService},
	}

	response, err := svc.ExchangeRefreshToken(tenantctx.System(ctx), ExchangeRefreshTokenCommand{
		RefreshToken: oldRefresh,
		ClientID:     clientID,
	})
	require.NoError(t, err)
	require.NotEmpty(t, response.AccessToken)
	require.NotEmpty(t, response.RefreshToken)
	require.Equal(t, "Bearer", response.TokenType)

	var revoked *time.Time
	require.NoError(t, pool.QueryRow(ctx, "SELECT revoked_at FROM guliangiam.refresh_tokens WHERE id = $1", refreshID).Scan(&revoked))
	require.NotNil(t, revoked, "old refresh token must be revoked after rotation")
}

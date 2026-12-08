package mfachallenges

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestIntegration_ConcurrentConsumeAllowsOneWinner(t *testing.T) {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_DSN not set; skipping PostgreSQL login challenge integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(ctx))

	now := time.Now().UTC().Truncate(time.Second)
	orgID, appID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err = pool.Exec(ctx, "INSERT INTO guliangiam.organizations (id, slug, display_name, status) VALUES ($1::uuid, $1, 'Concurrent Consume', 'active')", orgID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "INSERT INTO guliangiam.applications (id, organization_id, slug, display_name, tags) VALUES ($1::uuid, $2::uuid, $1, 'Concurrent App', '{}')", appID, orgID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "INSERT INTO guliangiam.users (id, organization_id, username, user_type, status) VALUES ($1::uuid, $2::uuid, $1, 'user', 'active')", userID, orgID)
	require.NoError(t, err)
	challenge := &domain.Challenge{
		ID: uuid.NewString(), OrganizationID: orgID, UserID: userID, ApplicationID: appID,
		State: domain.StateApproved, MethodType: "push",
		ExpiresAt: now.Add(5 * time.Minute), CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	repo := NewRepository(pool)
	require.NoError(t, repo.Create(ctx, challenge))

	const contenders = 16
	start := make(chan struct{})
	results := make(chan error, contenders)
	var wg sync.WaitGroup
	for range contenders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			snapshot := *challenge
			results <- repo.Consume(ctx, &snapshot)
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	conflicts := 0
	for err := range results {
		if err == nil {
			successes++
			continue
		}
		var appErr *apperrors.Error
		require.True(t, errors.As(err, &appErr), "unexpected consume error: %v", err)
		require.Equal(t, apperrors.CodeConflict, appErr.Code)
		conflicts++
	}
	require.Equal(t, 1, successes)
	require.Equal(t, contenders-1, conflicts)
	_, err = repo.GetByID(ctx, challenge.ID)
	require.Error(t, err)
}

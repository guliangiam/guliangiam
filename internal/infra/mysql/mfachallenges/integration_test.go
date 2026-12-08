package mfachallenges

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
)

func openChallengeIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN not set; skipping MySQL login challenge integration test")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx), "MYSQL_DSN must point at a database loaded with the generated MySQL schema")
	return db
}

func TestIntegration_ConcurrentConsumeAllowsOneWinner(t *testing.T) {
	db := openChallengeIntegrationDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	orgID, appID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err := db.ExecContext(ctx, "INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, ?, 'active')", orgID, orgID, "Concurrent Consume")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO applications (id, organization_id, slug, display_name, tags) VALUES (?, ?, ?, ?, '{}')", appID, orgID, appID, "Concurrent App")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'user', 'active')", userID, orgID, userID)
	require.NoError(t, err)
	challenge := &domain.Challenge{
		ID: uuid.NewString(), OrganizationID: orgID, UserID: userID, ApplicationID: appID,
		State: domain.StateApproved, MethodType: "push",
		ExpiresAt: now.Add(5 * time.Minute), CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	repo := NewRepository(db)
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

func TestIntegration_ChallengeRoundTripAndAtomicConsume(t *testing.T) {
	db := openChallengeIntegrationDB(t)
	ctx := context.Background()
	orgID := uuid.NewString()
	appID := uuid.NewString()
	userID := uuid.NewString()
	_, err := db.ExecContext(ctx, "INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, ?, 'active')", orgID, orgID, "Challenge Integration")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO applications (id, organization_id, slug, display_name, tags) VALUES (?, ?, ?, ?, '{}')", appID, orgID, appID, "Challenge App")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'user', 'active')", userID, orgID, userID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.Exec("DELETE FROM login_challenges WHERE organization_id = ?", orgID)
		_, _ = db.Exec("DELETE FROM users WHERE id = ?", userID)
		_, _ = db.Exec("DELETE FROM applications WHERE id = ?", appID)
		_, _ = db.Exec("DELETE FROM organizations WHERE id = ?", orgID)
	})

	now := time.Now().UTC().Truncate(time.Second)
	challenge := &domain.Challenge{
		ID:             uuid.NewString(),
		OrganizationID: orgID,
		UserID:         userID,
		ApplicationID:  appID,
		State:          domain.StatePending,
		MethodType:     "totp",
		Metadata:       map[string]any{"source": "integration"},
		ExpiresAt:      now.Add(5 * time.Minute),
		CreatedAt:      now,
		UpdatedAt:      now,
		Revision:       1,
	}
	repo := NewRepository(db)
	require.NoError(t, repo.Create(ctx, challenge))

	var deviceInfo string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT CAST(device_info AS CHAR) FROM login_challenges WHERE id = ?", challenge.ID).Scan(&deviceInfo))
	require.JSONEq(t, "{}", deviceInfo)

	got, err := repo.GetByID(ctx, challenge.ID)
	require.NoError(t, err)
	require.Equal(t, domain.StatePending, got.State)
	require.Equal(t, "totp", got.MethodType)
	require.Equal(t, "integration", got.Metadata["source"])
	require.Equal(t, int64(1), got.Revision)

	stale := *got
	stale.State = domain.StateApproved
	stale.Revision = got.Revision
	err = repo.Update(ctx, &stale)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr), "expected precondition failure, got %v", err)
	require.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	require.Equal(t, int64(1), appErr.Meta["revision"])
	unchanged, err := repo.GetByID(ctx, challenge.ID)
	require.NoError(t, err)
	require.Equal(t, domain.StatePending, unchanged.State)
	require.Equal(t, int64(1), unchanged.Revision)

	verifiedAt := now.Add(time.Minute)
	got.State = domain.StateApproved
	got.VerifiedAt = &verifiedAt
	got.UpdatedAt = verifiedAt
	got.Revision++
	require.NoError(t, repo.Update(ctx, got))
	require.Equal(t, int64(2), got.Revision)

	wrongState := *got
	wrongState.State = domain.StateRejected
	err = repo.Consume(ctx, &wrongState)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, apperrors.CodeConflict, appErr.Code)
	_, err = repo.GetByID(ctx, challenge.ID)
	require.NoError(t, err, "a mismatched state must not consume the challenge")

	require.NoError(t, repo.Consume(ctx, got))
	_, err = repo.GetByID(ctx, challenge.ID)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)
	err = repo.Consume(ctx, got)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, apperrors.CodeConflict, appErr.Code, "a second consume must report the race")
}

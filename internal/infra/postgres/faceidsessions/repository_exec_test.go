package faceidsessions

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/faceidsessions"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFaceidsessions_RecordFailedAttempt_AtomicEligibility(t *testing.T) {
	for _, tc := range []struct {
		name     string
		affected int64
		want     bool
	}{
		{name: "reserved", affected: 1, want: true},
		{name: "exhausted_expired_verified_or_missing", affected: 0, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 11, 29, 3, 0, 0, 0, time.UTC)
			var capturedSQL string
			var capturedArgs []any
			db := &shared.MockDBTX{ExecFn: func(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
				capturedSQL, capturedArgs = query, args
				return pgconn.NewCommandTag(fmt.Sprintf("UPDATE %d", tc.affected)), nil
			}}
			repo := NewRepository(db)
			counter, ok := any(repo).(interface {
				RecordFailedAttempt(context.Context, string, time.Time, int) (bool, error)
			})
			require.True(t, ok, "repository must expose an atomic failed-attempt reservation")
			got, err := counter.RecordFailedAttempt(t.Context(), "session-1", now, 3)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			normalized := strings.Join(strings.Fields(capturedSQL), " ")
			assert.Contains(t, normalized, "attempt_count = attempt_count + 1")
			assert.Contains(t, normalized, "verified = false")
			assert.Contains(t, normalized, "expires_at >")
			assert.Contains(t, normalized, "attempt_count <")
			assert.Equal(t, []any{"session-1", now, 3}, capturedArgs)
		})
	}
}

// TestFaceidsessionsPostgres_ConcurrentFailuresRespectLimit is the real-database
// concurrency gate for the guarded increment. It runs only against an explicitly
// supplied, already-migrated disposable PostgreSQL database.
func TestFaceidsessionsPostgres_ConcurrentFailuresRespectLimit(t *testing.T) {
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN not set; skipping real PostgreSQL FaceID concurrency test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	config, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SELECT set_config('app.current_role', 'super_admin', false)`)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, pool.Ping(ctx))

	orgID, userID := uuid.NewString(), uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1::uuid, $1, 'FaceID concurrency fixture')`, orgID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1::uuid, $2::uuid, $1)`, userID, orgID)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.users WHERE id = $1::uuid`, userID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.organizations WHERE id = $1::uuid`, orgID)
	})

	now := time.Now().UTC()
	sessionID := uuid.NewString()
	repo := NewRepository(pool)
	require.NoError(t, repo.Create(ctx, &domain.Session{
		ID: uuid.NewString(), SessionID: sessionID, Challenge: "synthetic", UserID: userID,
		ExpiresAt: now.Add(time.Minute), CreatedAt: now, UpdatedAt: now, Revision: 1,
	}))

	const contenders = 16
	const maxAttempts = 3
	start := make(chan struct{})
	results := make(chan bool, contenders)
	errs := make(chan error, contenders)
	var wg sync.WaitGroup
	for range contenders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			reserved, err := repo.RecordFailedAttempt(ctx, sessionID, now, maxAttempts)
			results <- reserved
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	reservedCount := 0
	for reserved := range results {
		if reserved {
			reservedCount++
		}
	}
	require.Equal(t, maxAttempts, reservedCount)
	stored, err := repo.GetBySessionID(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, maxAttempts, stored.AttemptCount)
}

func TestFaceidsessions_RecordFailedAttempt_StorageError(t *testing.T) {
	db := &shared.MockDBTX{ExecFn: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
		return pgconn.CommandTag{}, assert.AnError
	}}
	repo := NewRepository(db)
	counter, ok := any(repo).(interface {
		RecordFailedAttempt(context.Context, string, time.Time, int) (bool, error)
	})
	require.True(t, ok)
	reserved, err := counter.RecordFailedAttempt(t.Context(), "session-1", time.Now(), 3)
	assert.ErrorIs(t, err, assert.AnError)
	assert.False(t, reserved)
}

func TestFaceidsessions_NewRepository(t *testing.T) {
	db := &shared.MockDBTX{}
	repo := NewRepository(db)
	assert.NotNil(t, repo)
}

func TestFaceidsessions_Create(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.Session{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "INSERT")
}

func TestFaceidsessions_Create_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Session{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	assert.Error(t, err)
}

func TestFaceidsessions_Update(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.Session{ID: "test-1"}
	err := repo.Update(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "UPDATE")
}

func TestFaceidsessions_Update_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Session{ID: "test-1"}
	err := repo.Update(t.Context(), item)
	assert.Error(t, err)
}

func TestFaceidsessions_DeleteBySessionID(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.DeleteBySessionID(t.Context(), "test-1")
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
}

func TestFaceidsessions_DeleteBySessionID_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	err := repo.DeleteBySessionID(t.Context(), "test-1")
	assert.Error(t, err)
}

func TestFaceidsessions_DeleteExpired(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}
	repo := NewRepository(db)

	_, err := repo.DeleteExpired(t.Context())
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
}

func TestFaceidsessions_DeleteExpired_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	_, err := repo.DeleteExpired(t.Context())
	assert.Error(t, err)
}

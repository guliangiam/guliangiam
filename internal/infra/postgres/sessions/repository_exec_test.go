package sessions

import (
	"context"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessions_NewRepository(t *testing.T) {
	db := &shared.MockDBTX{}
	repo := NewRepository(db)
	assert.NotNil(t, repo)
}

func TestSessions_Create(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.Session{ID: "test-1", TokenHash: "test-token-hash"}
	err := repo.Create(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "INSERT")
}

func TestSessions_Create_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Session{ID: "test-1", TokenHash: "test-token-hash"}
	err := repo.Create(t.Context(), item)
	assert.Error(t, err)
}

func TestSessions_Delete(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "test-1")
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
}

func TestSessions_Delete_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "test-1")
	assert.Error(t, err)
}

func TestSessions_Update(t *testing.T) {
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

func TestSessions_Update_Error(t *testing.T) {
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

// sessionRowScanValues returns values in the exact Scan order of
// Repository.queryByID / List. Keeping this helper next to the repository makes
// a missing/extra column fail the new regression tests loudly.
func sessionRowScanValues(id, tokenHash string) []any {
	now := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	var sid *string
	var revokedAt *time.Time
	return []any{
		id, "user-1", "alice", "org-1", "built-in", "app-1", "console",
		"active", sid, []byte(`{}`), "127.0.0.1", "test-agent",
		now.Add(time.Hour), revokedAt, now, now, now, int64(1),
		"password", "standard", false, "lifecycle-1", "", tokenHash,
	}
}

// 回归（ADR-040 审查 B）：DB 回源（GetByID 与 GetByTokenHash 共用扫描路径）
// 必须把 session_credentials.token_hash 填回领域对象，否则缓存索引在未命中后
// 永远无法重建，PERF-01 快速路径会持续失效。
func TestSessions_GetByID_PopulatesTokenHash(t *testing.T) {
	const hash = "a" + "b" // deterministic non-empty sentinel
	db := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, query string, _ ...any) pgx.Row {
			assert.Contains(t, query, "LEFT JOIN guliangiam.session_credentials c")
			return shared.NewMockRow(sessionRowScanValues("session-1", hash), nil)
		},
	}
	repo := NewRepository(db)

	item, err := repo.GetByID(t.Context(), "session-1")
	require.NoError(t, err)
	assert.Equal(t, "session-1", item.ID)
	assert.Equal(t, hash, item.TokenHash)
}

type activityRow struct {
	id        string
	state     string
	expiresAt time.Time
	revokedAt *time.Time
	lastSeen  time.Time
	revision  int64
}

// Scan implements pgx.Row directly because shared.MockRow intentionally only
// supports basic scalar types, not *time.Time/**time.Time destinations.
func (r activityRow) Scan(dest ...any) error {
	*(dest[0].(*string)) = r.id
	*(dest[1].(*string)) = r.state
	*(dest[2].(*time.Time)) = r.expiresAt
	*(dest[3].(**time.Time)) = r.revokedAt
	*(dest[4].(*time.Time)) = r.lastSeen
	*(dest[5].(*int64)) = r.revision
	return nil
}

func TestSessions_GetActivity_ScansAuthoritativeTerminalState(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	revokedAt := now.Add(-time.Minute)
	db := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, query string, args ...any) pgx.Row {
			assert.Contains(t, query, "SELECT id, session_state, expires_at, revoked_at, last_seen_at, revision")
			assert.Equal(t, []any{"session-1"}, args)
			return activityRow{
				id: "session-1", state: "revoked", expiresAt: now.Add(time.Hour),
				revokedAt: &revokedAt, lastSeen: now, revision: 7,
			}
		},
	}
	repo := NewRepository(db)

	activity, err := repo.GetActivity(t.Context(), "session-1")
	require.NoError(t, err)
	assert.Equal(t, domain.StateRevoked, activity.SessionState)
	require.NotNil(t, activity.RevokedAt)
	assert.Equal(t, revokedAt, *activity.RevokedAt)
	assert.Equal(t, int64(7), activity.Revision)
}

func TestSessions_GetByTokenHash_UsesCredentialJoinAndPopulatesID(t *testing.T) {
	const hash = "credential-hash"
	var capturedQuery string
	var capturedArgs []any
	db := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, query string, args ...any) pgx.Row {
			capturedQuery = query
			capturedArgs = args
			return shared.NewMockRow(sessionRowScanValues("internal-session-id", hash), nil)
		},
	}
	repo := NewRepository(db)

	item, err := repo.GetByTokenHash(t.Context(), hash)
	require.NoError(t, err)
	assert.Contains(t, capturedQuery, "FROM guliangiam.sessions s")
	assert.Contains(t, capturedQuery, "JOIN guliangiam.session_credentials c ON c.session_id = s.id")
	assert.Equal(t, []any{hash}, capturedArgs)
	assert.Equal(t, "internal-session-id", item.ID)
	assert.Equal(t, hash, item.TokenHash)
}

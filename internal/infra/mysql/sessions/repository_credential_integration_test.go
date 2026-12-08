package sessions

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSessionCredentialRepositoryMySQL runs against the generated MySQL DDL.
// It is skipped unless MYSQL_DSN points at an isolated test database.
func TestSessionCredentialRepositoryMySQL(t *testing.T) {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN is required")
	}
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	orgID, userID, appID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	sessionID := uuid.NewString()
	now := time.Now().UTC().Truncate(time.Second)

	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name) VALUES (?, ?, ?)`, orgID, "f2-"+orgID, "F2 MySQL")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sessions WHERE id = ?`, sessionID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM applications WHERE id = ?`, appID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE id = ?`, userID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})
	_, err = db.ExecContext(ctx, `INSERT INTO users (id, organization_id, username) VALUES (?, ?, ?)`, userID, orgID, "f2-user-"+userID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO applications (id, organization_id, slug, display_name) VALUES (?, ?, ?, ?)`, appID, orgID, "f2-app-"+appID, "F2 App")
	require.NoError(t, err)

	repo := NewRepository(db)
	session := &domain.Session{
		ID: sessionID, UserID: userID, ApplicationID: appID,
		SessionState: domain.StateActive, DeviceInfo: map[string]any{},
		ExpiresAt: now.Add(time.Hour), CreatedAt: now, LastSeenAt: now, UpdatedAt: now,
		Revision: 1, AuthenticationLevel: "password",
	}
	plaintext, err := domain.IssueCredential(session)
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, session))

	var storedHash string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT token_hash FROM session_credentials WHERE session_id = ?`, sessionID).Scan(&storedHash))
	assert.Equal(t, session.TokenHash, storedHash)
	assert.NotEqual(t, plaintext, storedHash)

	byHash, err := repo.GetByTokenHash(ctx, storedHash)
	require.NoError(t, err)
	assert.Equal(t, sessionID, byHash.ID)
	assert.Equal(t, storedHash, byHash.TokenHash)

	byID, err := repo.GetByID(ctx, sessionID)
	require.NoError(t, err)
	assert.Equal(t, storedHash, byID.TokenHash)

	_, err = repo.GetByTokenHash(ctx, domain.HashCredential("gl_sess_unknown"))
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)

	require.NoError(t, repo.Revoke(ctx, sessionID, now.Add(time.Minute)))
	activity, err := repo.GetActivity(ctx, sessionID)
	require.NoError(t, err)
	assert.Equal(t, domain.StateRevoked, activity.SessionState)
	require.NotNil(t, activity.RevokedAt)
}

func TestSessionCredentialCreateMySQLRollsBackWithSession(t *testing.T) {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN is required")
	}
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	orgID, userID, appID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	now := time.Now().UTC().Truncate(time.Second)
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name) VALUES (?, ?, ?)`, orgID, "f2-"+orgID, "F2 MySQL Rollback")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM applications WHERE id = ?`, appID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE id = ?`, userID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})
	_, err = db.ExecContext(ctx, `INSERT INTO users (id, organization_id, username) VALUES (?, ?, ?)`, userID, orgID, "f2-user-"+userID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO applications (id, organization_id, slug, display_name) VALUES (?, ?, ?, ?)`, appID, orgID, "f2-app-"+appID, "F2 App")
	require.NoError(t, err)

	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	session := &domain.Session{
		ID: sessionID, UserID: userID, ApplicationID: appID,
		SessionState: domain.StateActive, DeviceInfo: map[string]any{},
		ExpiresAt: now.Add(time.Hour), CreatedAt: now, LastSeenAt: now, UpdatedAt: now,
		Revision: 1, AuthenticationLevel: "password",
	}
	_, err = domain.IssueCredential(session)
	require.NoError(t, err)
	require.NoError(t, NewRepository(tx).Create(ctx, session))
	require.NoError(t, tx.Rollback())

	var sessionCount, credentialCount int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions WHERE id = ?`, sessionID).Scan(&sessionCount))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_credentials WHERE session_id = ?`, sessionID).Scan(&credentialCount))
	assert.Zero(t, sessionCount, "session insert must roll back")
	assert.Zero(t, credentialCount, "credential insert must roll back with the same transaction")
}

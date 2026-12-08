package records

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/records"
	"github.com/stretchr/testify/require"
)

// TestCreateMySQLPendingRecordsDoNotCollide runs against the generated MySQL
// DDL. Every non-chained record used to write chain_id=” / chain_seq=0, so
// the second record in an organization violated uq_records_chain_seq and
// rolled back the caller's business transaction (notably login).
func TestCreateMySQLPendingRecordsDoNotCollide(t *testing.T) {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN is required")
	}
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	orgID := uuid.NewString()
	_, err = db.ExecContext(ctx,
		`INSERT INTO organizations (id, slug, display_name) VALUES (?, ?, ?)`,
		orgID, "records-"+orgID, "Records Integration")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM records WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})

	repo := NewRepository(db)
	for i := 0; i < 2; i++ {
		record := &domain.Record{
			ID: uuid.NewString(), OrganizationID: orgID,
			Action: "test.pending", ResourceType: "test", ResourceID: uuid.NewString(),
			Surface: "system", Metadata: map[string]any{}, CreatedAt: time.Now().UTC(),
		}
		require.NoError(t, repo.Create(ctx, record))
	}

	var count int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM records WHERE organization_id = ? AND chain_status = 'pending' AND entry_hash IS NULL`,
		orgID).Scan(&count))
	require.Equal(t, 2, count)
}

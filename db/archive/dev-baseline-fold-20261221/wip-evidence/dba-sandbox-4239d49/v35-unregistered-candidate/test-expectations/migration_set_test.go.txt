package db_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/bootstrap"
	"github.com/guliangiam/guliangiam/internal/platform/db"
)

// TestEmbeddedMigrationSetPlansCleanly is the database-free half of the
// migration pre-flight: it proves the embedded chain is ordered, non-destructive
// and analysable. Applying it still requires an isolated PostgreSQL instance.
func TestEmbeddedMigrationSetPlansCleanly(t *testing.T) {
	migrations := bootstrap.Migrations()
	require.NotEmpty(t, migrations)

	planned, err := db.Plan(migrations)
	require.NoError(t, err)
	require.Len(t, planned, len(migrations))

	structure, data := 0, 0
	for _, entry := range planned {
		switch entry.Kind {
		case db.KindStructure:
			structure++
		case db.KindData:
			data++
		}
		require.NotEmpty(t, entry.Name, "V%d", entry.Version)
		require.NotEmpty(t, entry.Checksum, "V%d", entry.Version)
		require.False(t, entry.Destructive, "forward migration V%d must not drop or truncate", entry.Version)
		require.Greater(t, entry.StatementCount, 0, "V%d has no statements", entry.Version)
	}
	require.Equal(t, 35, structure, "structure chain is V1..V35 after the notification index hardening migration")
	require.Equal(t, 2, data, "data chain is the seed plus the frozen enrich version")

	issues := db.VerifyMigrationSet(migrations)
	require.Empty(t, issues)
}

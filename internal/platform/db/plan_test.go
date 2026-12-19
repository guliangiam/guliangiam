package db

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSplitSQLStatementsRespectsQuotesCommentsAndDollarBodies(t *testing.T) {
	script := `
BEGIN;
-- a comment with ; inside
CREATE TABLE guliangiam.alpha (id UUID);
INSERT INTO guliangiam.alpha VALUES ('a;b');
/* block ; comment */
CREATE OR REPLACE FUNCTION guliangiam.f() RETURNS trigger AS $body$
BEGIN
  NEW.id := gen_random_uuid();
  RETURN NEW;
END;
$body$ LANGUAGE plpgsql;
COMMIT;
`
	statements := splitSQLStatements(script)
	require.Len(t, statements, 3, "BEGIN/COMMIT are dropped, the function body is one statement")
	require.True(t, strings.HasPrefix(statements[0], "CREATE TABLE"))
	require.True(t, strings.HasPrefix(statements[1], "INSERT"))
	require.Contains(t, statements[2], "$body$")
	require.Contains(t, statements[2], "RETURN NEW;")
}

func TestSplitSQLStatementsKeepsEmptyDoubleQuotedString(t *testing.T) {
	statements := splitSQLStatements(`UPDATE t SET a = '' WHERE b = 'x';`)
	require.Len(t, statements, 1)
	require.Contains(t, statements[0], "''")
}

func TestAnalyzeMigrationClassifiesLocks(t *testing.T) {
	planned := AnalyzeMigration(Migration{
		Kind:    KindStructure,
		Version: 33,
		Name:    "fk_supporting_indexes",
		SQL: `
CREATE INDEX IF NOT EXISTS idx_users_signup_application ON guliangiam.users (signup_application_id);
ALTER TABLE guliangiam.user_profiles ADD COLUMN IF NOT EXISTS organization_id UUID;
INSERT INTO guliangiam.casbin_rules (id) VALUES (gen_random_uuid());
ALTER TABLE guliangiam.users ADD CONSTRAINT ck_x CHECK (score >= 0);
CREATE INDEX IF NOT EXISTS idx_org_slug ON guliangiam.organizations (slug);
`,
	})
	require.Equal(t, 5, planned.StatementCount)
	require.False(t, planned.Destructive)
	require.NotEmpty(t, planned.Checksum)
	require.Len(t, planned.Locks, 4, "two statements on the same table merge into one entry")

	byObject := map[string]LockEstimate{}
	for _, lock := range planned.Locks {
		byObject[lock.Object] = lock
	}
	require.Equal(t, LockAccessExclusive, byObject["guliangiam.users"].Level, "strongest lock wins")
	require.True(t, byObject["guliangiam.users"].BlocksWrites)
	require.Contains(t, byObject["guliangiam.users"].Reason, "CREATE INDEX")
	require.Equal(t, LockAccessExclusive, byObject["guliangiam.user_profiles"].Level)
	require.Equal(t, LockRowExclusive, byObject["guliangiam.casbin_rules"].Level)
	require.Equal(t, LockShare, byObject["guliangiam.organizations"].Level)
}

func TestAnalyzeMigrationFlagsDestructiveStatements(t *testing.T) {
	planned := AnalyzeMigration(Migration{
		Kind:    KindStructure,
		Version: 9,
		Name:    "hand_edited",
		SQL:     `DROP TABLE guliangiam.legacy;`,
	})
	require.True(t, planned.Destructive)
}

func TestVerifyMigrationSetDetectsGaps(t *testing.T) {
	migrations := []Migration{
		{Kind: KindStructure, Version: 1, Name: "a", SQL: "SELECT 1;"},
		{Kind: KindStructure, Version: 3, Name: "c", SQL: "SELECT 3;"},
	}
	issues := VerifyMigrationSet(migrations)
	require.NotEmpty(t, issues)
	require.True(t, issues[0].Error)
	require.Contains(t, issues[0].Detail, "contiguous")
}

func TestVerifyLedgerDetectsDriftUnknownAndGaps(t *testing.T) {
	migrations := []Migration{
		{Kind: KindStructure, Version: 1, Name: "a", SQL: "SELECT 1;"},
		{Kind: KindStructure, Version: 2, Name: "b", SQL: "SELECT 2;"},
		{Kind: KindStructure, Version: 3, Name: "c", SQL: "SELECT 3;"},
	}
	applied := []AppliedMigration{
		{Kind: KindStructure, Version: 1, Name: "a", Checksum: contentSHA256("SELECT 1;")},
		{Kind: KindStructure, Version: 3, Name: "renamed", Checksum: contentSHA256("SELECT 3;")},
		{Kind: KindStructure, Version: 4, Name: "future", Checksum: "deadbeef"},
	}
	issues := VerifyLedger(migrations, applied)
	var details []string
	for _, issue := range issues {
		details = append(details, issue.Detail)
	}
	joined := strings.Join(details, "\n")
	require.Contains(t, joined, "database is newer than the binary")
	require.Contains(t, joined, "ledger gap")
	require.Contains(t, joined, "name drift")

	// Checksum drift is reported when applied content differs.
	drifted := []AppliedMigration{
		{Kind: KindStructure, Version: 1, Name: "a", Checksum: "stale"},
	}
	issues = VerifyLedger(migrations[:1], drifted)
	require.Len(t, issues, 1)
	require.Contains(t, issues[0].Detail, "checksum drift")
}

func TestPendingFiltersAppliedVersions(t *testing.T) {
	migrations := []Migration{
		{Kind: KindStructure, Version: 1, Name: "a", SQL: "SELECT 1;"},
		{Kind: KindStructure, Version: 2, Name: "b", SQL: "SELECT 2;"},
		{Kind: KindData, Version: 1, Name: "seed", SQL: "SELECT 3;"},
	}
	applied := []AppliedMigration{
		{Kind: KindStructure, Version: 1, Name: "a", Checksum: contentSHA256("SELECT 1;")},
	}
	pending := Pending(migrations, applied)
	require.Len(t, pending, 2)
	require.Equal(t, int64(2), pending[0].Version)
	require.Equal(t, KindData, pending[1].Kind)
}

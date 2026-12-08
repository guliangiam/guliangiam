//go:build integration

package ldapsync

import (
	"context"
	"testing"

	"github.com/guliangiam/guliangiam/internal/domain/ldaps"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// FULLCHAIN-BE-054: a directory-wide failure is terminal for that run, not for
// the enabled schedule. Once its next_sync_at arrives, the same config must be
// selectable and allowed to transition from failed back to running.
func TestRepositoryFailedSyncRetriesAtNextScheduledCycle(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx := context.Background()
	tc := testutil.SetupPostgres(ctx, t)
	defer tc.Cleanup(ctx)
	pool := tc.ConnectPool(ctx, t)
	defer pool.Close()

	require.NoError(t, testutil.TruncateAllAndSeedOrganization(ctx, pool))
	const (
		organizationID = testutil.TestOrganizationID
		ldapID         = "01900000-0000-7000-8000-000000000401"
		configID       = "01900000-0000-7000-8000-000000000402"
	)
	_, err := pool.Exec(ctx, `
		INSERT INTO guliangiam.ldaps (id, organization_id, name)
		VALUES ($1::uuid, $2::uuid, 'retry-directory')
	`, ldapID, organizationID)
	require.NoError(t, err)

	repo := NewRepository(pool)
	config := &ldaps.LdapSyncConfig{
		ID:                  configID,
		OrganizationID:      organizationID,
		LdapID:              ldapID,
		SyncIntervalMinutes: 15,
		BaseDN:              "dc=example,dc=com",
		Enabled:             true,
	}
	require.NoError(t, repo.CreateSyncConfig(ctx, config))
	require.NoError(t, repo.MarkSyncRunning(ctx, config.ID))
	require.NoError(t, repo.MarkSyncComplete(ctx, config.ID, "directory unavailable"))

	failed, err := repo.GetSyncConfigByID(ctx, config.ID)
	require.NoError(t, err)
	assert.Equal(t, "failed", failed.SyncStatus)
	assert.Equal(t, "directory unavailable", failed.SyncError)
	assert.NotNil(t, failed.LastSyncAt)
	assert.NotNil(t, failed.NextSyncAt)

	dueBeforeNextCycle, err := repo.ListDueSyncConfigs(ctx)
	require.NoError(t, err)
	assert.Empty(t, dueBeforeNextCycle, "failure must not bypass the persisted next schedule time")

	// Advance the isolated fixture to the already-persisted next schedule slot;
	// no wall-clock wait is needed to exercise the scheduler's due query.
	_, err = pool.Exec(ctx, `
		UPDATE guliangiam.ldap_sync_configs
		SET next_sync_at = NOW()
		WHERE id = $1::uuid
	`, config.ID)
	require.NoError(t, err)

	due, err := repo.ListDueSyncConfigs(ctx)
	require.NoError(t, err)
	require.Len(t, due, 1, "a due failed config must remain eligible for automatic retry")
	assert.Equal(t, config.ID, due[0].ID)
	assert.Equal(t, "failed", due[0].SyncStatus)

	require.NoError(t, repo.MarkSyncRunning(ctx, config.ID), "a due failed config must be startable")
	running, err := repo.GetSyncConfigByID(ctx, config.ID)
	require.NoError(t, err)
	assert.Equal(t, "running", running.SyncStatus)

	dueWhileRunning, err := repo.ListDueSyncConfigs(ctx)
	require.NoError(t, err)
	assert.Empty(t, dueWhileRunning, "an in-flight retry must not be selected again")
	require.Error(t, repo.MarkSyncRunning(ctx, config.ID), "the atomic status guard must reject overlapping starts")

	require.NoError(t, repo.MarkSyncComplete(ctx, config.ID, ""))
	recovered, err := repo.GetSyncConfigByID(ctx, config.ID)
	require.NoError(t, err)
	assert.Equal(t, "idle", recovered.SyncStatus)
	assert.Empty(t, recovered.SyncError)
	assert.NotNil(t, recovered.NextSyncAt)
}

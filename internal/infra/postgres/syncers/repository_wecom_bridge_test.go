package syncers

import (
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/syncers"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSyncerSecretsForWrite_WeComBridgePasswordEncrypted pins the zero-migration
// credential bridge storage contract: for a wecom syncer the corpsecret lives
// in the generic password column, which DB-058 requires to be an AES-GCM v2
// envelope. The corpid (username column) is an identifier and stays as-is.
//
// This exercises the real field encryptor configured by TestMain
// (cryptotest.Configure); no database is required. The full INSERT/SELECT
// round trip against PostgreSQL remains covered by the package's PG
// integration harness when POSTGRES_TEST_DSN is provided.
func TestSyncerSecretsForWrite_WeComBridgePasswordEncrypted(t *testing.T) {
	syncer := &domain.Syncer{
		ID:             "sync-wecom-bridge-1",
		OrganizationID: "org-1",
		Type:           domain.SyncerTypeWeCom,
		Username:       "ww-corp-id",
		Password:       "corp-secret-plaintext",
	}

	encryptedPassword, encryptedSSHPassword, err := syncerSecretsForWrite(syncer)
	require.NoError(t, err)
	require.True(t, syncerEncryptedMapper.IsEnabled(), "DB-058 test key must enable the field encryptor")

	// The persisted password is ciphertext, never the plaintext secret.
	assert.NotEmpty(t, encryptedPassword)
	assert.NotEqual(t, "corp-secret-plaintext", encryptedPassword)
	assert.NotContains(t, encryptedPassword, "corp-secret-plaintext")

	// Write mapping must not mutate the domain object held by the caller.
	assert.Equal(t, "corp-secret-plaintext", syncer.Password)
	assert.Equal(t, "ww-corp-id", syncer.Username)

	// Read path: the envelope decrypts back to the exact corpsecret.
	stored := &domain.Syncer{
		ID:          syncer.ID,
		Password:    encryptedPassword,
		SshPassword: encryptedSSHPassword,
	}
	require.NoError(t, decryptSyncerSecrets(stored))
	assert.Equal(t, "corp-secret-plaintext", stored.Password)

	// AAD binding: a ciphertext sealed for one syncer id cannot be opened under
	// another row's id (table/column/PK AAD).
	wrongRow := &domain.Syncer{ID: "sync-wecom-other", Password: encryptedPassword}
	assert.Error(t, decryptSyncerSecrets(wrongRow))
}

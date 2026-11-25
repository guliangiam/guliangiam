package crypto

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/platform/crypto/cryptotest"
)

// newRotationEncryptor returns a v0-only encryptor and a rotating one (v0+v1).
func newRotationEncryptor(t *testing.T) (legacy, rotating *FieldEncryptor) {
	t.Helper()
	previous := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x5a}, 32))
	t.Setenv("ENCRYPTION_KEY", previous)
	t.Setenv("ENCRYPTION_KEY_CURRENT", "")
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", "")
	legacy = NewFieldEncryptor()
	t.Setenv("ENCRYPTION_KEY", "")
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", previous)
	return legacy, NewFieldEncryptor()
}

// GM-G2: rotation scans user_mfa_config keyed by user_id and counts its rows.
func TestReencryptJob_RunFor_MFAStats(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	legacy, rotating := newRotationEncryptor(t)
	// #nosec G101 -- deterministic fixtures, not real credentials.
	token1, err := legacy.EncryptField("JBSWY3DPEHPK3PXP")
	require.NoError(t, err)
	token2, err := legacy.EncryptField("KRSXG5CTMVRXEZLU")
	require.NoError(t, err)

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).
			AddRow("user-1", token1).
			AddRow("user-2", token2))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "JBSWY3DPEHPK3PXP", encryptor: rotating, table: tableUserMfaConfig, column: "totp_secret", pk: "user-1"}, "user-1", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "KRSXG5CTMVRXEZLU", encryptor: rotating, table: tableUserMfaConfig, column: "totp_secret", pk: "user-2"}, "user-2", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config WHERE user_id > \\$1").
		WithArgs("user-2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}))

	job := NewReencryptJob(db, rotating, "")
	job.batchSize = 2
	stats, err := job.RunFor(context.Background(), MFASecretColumns)
	require.NoError(t, err)
	assert.Equal(t, int64(2), stats.Scanned)
	assert.Equal(t, int64(2), stats.Updated)
	assert.True(t, stats.Completed)
	require.NoError(t, mock.ExpectationsWereMet())
}

// The row budget must be consumed by processing, not fetching. The cursor must
// name the last processed row so a restarted job cannot skip the next row.
func TestReencryptJob_RunFor_BudgetResumesAfterLastProcessedRow(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	legacy, rotating := newRotationEncryptor(t)
	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	first, err := legacy.EncryptField("first-secret")
	require.NoError(t, err)
	second, err := legacy.EncryptField("second-secret")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "reencrypt.checkpoint")

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).
			AddRow("user-1", first).
			AddRow("user-2", second))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "first-secret", encryptor: rotating, table: tableUserMfaConfig, column: "totp_secret", pk: "user-1"}, "user-1", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	job := NewReencryptJob(db, rotating, path)
	job.SetBatchSize(2)
	job.SetMaxRowsPerRun(1)
	stats, err := job.RunFor(context.Background(), []EncryptedColumn{col})
	require.NoError(t, err)
	assert.Equal(t, int64(1), stats.Scanned)
	assert.Equal(t, int64(1), stats.Updated)
	assert.Zero(t, stats.Errors)
	assert.False(t, stats.Completed, "reaching the budget does not prove the target is exhausted")
	assert.Contains(t, readCheckpoint(t, path), "guliangiam.user_mfa_config.totp_secret=user-1")

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config WHERE user_id > \\$1").
		WithArgs("user-1").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).AddRow("user-2", second))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "second-secret", encryptor: rotating, table: tableUserMfaConfig, column: "totp_secret", pk: "user-2"}, "user-2", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config WHERE user_id > \\$1").
		WithArgs("user-2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}))

	restarted := NewReencryptJob(db, rotating, path)
	restarted.SetBatchSize(2)
	restarted.SetMaxRowsPerRun(1)
	secondStats, err := restarted.RunFor(context.Background(), []EncryptedColumn{col})
	require.NoError(t, err)
	assert.Equal(t, int64(1), secondStats.Scanned)
	assert.Equal(t, int64(1), secondStats.Updated)
	assert.True(t, secondStats.Completed)
	assert.Contains(t, readCheckpoint(t, path), "guliangiam.user_mfa_config.totp_secret=user-2")
	require.NoError(t, mock.ExpectationsWereMet())
}

// A current token consumes budget even though it needs no UPDATE.
func TestReencryptJob_RunFor_BudgetCountsSkippedRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	_, rotating := newRotationEncryptor(t)
	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	current, err := rotating.EncryptColumn(col.AAD("user-1"), "current-secret")
	require.NoError(t, err)
	legacy, err := rotating.EncryptField("legacy-secret")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "reencrypt.checkpoint")

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).
			AddRow("user-1", current).
			AddRow("user-2", legacy))

	job := NewReencryptJob(db, rotating, path)
	job.SetBatchSize(2)
	job.SetMaxRowsPerRun(1)
	stats, err := job.RunFor(context.Background(), []EncryptedColumn{col})
	require.NoError(t, err)
	assert.Equal(t, int64(1), stats.Scanned)
	assert.Equal(t, int64(1), stats.Skipped)
	assert.Zero(t, stats.Updated)
	assert.False(t, stats.Completed)
	assert.Contains(t, readCheckpoint(t, path), "guliangiam.user_mfa_config.totp_secret=user-1")
	require.NoError(t, mock.ExpectationsWereMet(), "the second row must wait for the next run")
}

// Exhausting the shared budget in one target leaves every later target pending.
func TestReencryptJob_RunFor_BudgetDoesNotCompleteLaterTargets(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	legacy, rotating := newRotationEncryptor(t)
	firstColumn := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	secondColumn := EncryptedColumn{Table: "guliangiam.webhooks", Column: "secret", PKColumn: "id"}
	first, err := legacy.EncryptField("first-secret")
	require.NoError(t, err)
	second, err := legacy.EncryptField("second-secret")
	require.NoError(t, err)

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).
			AddRow("user-1", first).
			AddRow("user-2", second))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "first-secret", encryptor: rotating, table: tableUserMfaConfig, column: "totp_secret", pk: "user-1"}, "user-1", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "second-secret", encryptor: rotating, table: tableUserMfaConfig, column: "totp_secret", pk: "user-2"}, "user-2", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	job := NewReencryptJob(db, rotating, "")
	job.SetBatchSize(2)
	job.SetMaxRowsPerRun(2)
	stats, err := job.RunFor(context.Background(), []EncryptedColumn{firstColumn, secondColumn})
	require.NoError(t, err)
	assert.Equal(t, int64(2), stats.Scanned)
	assert.Equal(t, int64(2), stats.Updated)
	assert.False(t, stats.Completed, "the second target has not been scanned")
	require.NoError(t, mock.ExpectationsWereMet(), "the second target must not be queried after the budget is spent")
}

// One worker tick shares one budget across column and sealed-payload registries.
func TestReencryptJob_RunForTickSharesBudget(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	legacy, rotating := newRotationEncryptor(t)
	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	value, err := legacy.EncryptField("first-secret")
	require.NoError(t, err)

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).AddRow("user-1", value))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "first-secret", encryptor: rotating, table: col.Table, column: col.Column, pk: "user-1"}, "user-1", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config WHERE user_id > \\$1").
		WithArgs("user-1").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}))

	job := NewReencryptJob(db, rotating, "")
	job.SetBatchSize(2)
	job.SetMaxRowsPerRun(1)
	stats, err := job.RunForTick(context.Background(), []EncryptedColumn{col}, SealedPayloadColumns)
	require.NoError(t, err)
	assert.Equal(t, int64(1), stats.Scanned)
	assert.Equal(t, int64(1), stats.Updated)
	assert.False(t, stats.Completed)
	require.NoError(t, mock.ExpectationsWereMet(), "sealed targets must not receive a reset budget")
}

// Empty values are not work items, but their PKs still occupy database pages.
// Stopping on the filtered row count would skip encrypted rows in later pages.
func TestReencryptJob_RunFor_EmptyValuesDoNotEndPaginationEarly(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	legacy, rotating := newRotationEncryptor(t)
	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	second, err := legacy.EncryptField("second-secret")
	require.NoError(t, err)
	third, err := legacy.EncryptField("third-secret")
	require.NoError(t, err)

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).
			AddRow("user-1", nil).
			AddRow("user-2", second))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "second-secret", encryptor: rotating, table: tableUserMfaConfig, column: "totp_secret", pk: "user-2"}, "user-2", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config WHERE user_id > \\$1").
		WithArgs("user-2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).AddRow("user-3", third))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "third-secret", encryptor: rotating, table: tableUserMfaConfig, column: "totp_secret", pk: "user-3"}, "user-3", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config WHERE user_id > \\$1").
		WithArgs("user-3").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}))

	job := NewReencryptJob(db, rotating, "")
	job.SetBatchSize(2)
	stats, err := job.RunFor(context.Background(), []EncryptedColumn{col})
	require.NoError(t, err)
	assert.Equal(t, int64(2), stats.Scanned)
	assert.Equal(t, int64(2), stats.Updated)
	assert.Zero(t, stats.Errors)
	assert.True(t, stats.Completed)
	require.NoError(t, mock.ExpectationsWereMet())
}

// A bounded Run is not a successful full rotation and must retain its resume file.
func TestReencryptJob_Run_BudgetRetainsCheckpoint(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	legacy, rotating := newRotationEncryptor(t)
	col := DefaultEncryptedColumns[0]
	token, err := legacy.EncryptField("first-secret")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "reencrypt.checkpoint")

	mock.ExpectQuery("SELECT organization_id, master_password FROM guliangiam.organization_auth_config ORDER BY organization_id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"organization_id", "master_password"}).AddRow("org-1", token))
	mock.ExpectExec("UPDATE guliangiam.organization_auth_config SET master_password").
		WithArgs(encryptedValueArg{plaintext: "first-secret", encryptor: rotating, table: col.Table, column: col.Column, pk: "org-1"}, "org-1", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT organization_id, master_password FROM guliangiam.organization_auth_config WHERE organization_id > \\$1").
		WithArgs("org-1").
		WillReturnRows(sqlmock.NewRows([]string{"organization_id", "master_password"}))

	job := NewReencryptJob(db, rotating, path)
	job.SetBatchSize(2)
	job.SetMaxRowsPerRun(1)
	stats, err := job.Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(1), stats.Updated)
	assert.False(t, stats.Completed)
	assert.FileExists(t, path)
	require.NoError(t, mock.ExpectationsWereMet())
}

// A v2 token already bound to the same row/KEK/algorithm is skipped, so a
// second RunFor pass produces no UPDATE.
func TestReencryptJob_RunFor_V2TokenIsCurrent(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	_, rotating := newRotationEncryptor(t)
	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	token, err := rotating.EncryptColumn(col.AAD("user-1"), "JBSWY3DPEHPK3PXP")
	require.NoError(t, err)
	require.True(t, isV2EnvelopeToken(token))

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 500").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).AddRow("user-1", token))
	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config WHERE user_id > \\$1").
		WithArgs("user-1").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}))

	job := NewReencryptJob(db, rotating, "")
	stats, err := job.RunFor(context.Background(), []EncryptedColumn{col})
	require.NoError(t, err)
	assert.Equal(t, int64(1), stats.Scanned)
	assert.Equal(t, int64(1), stats.Skipped)
	assert.Zero(t, stats.Updated, "no UPDATE is issued for a current v2 token")
	assert.True(t, stats.Completed)
	require.NoError(t, mock.ExpectationsWereMet())
}

// A PK that vanished between scan and update must be an error, not a silent skip.
func TestReencryptJob_UpdateRowZeroRowsIsError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs("sealed-value", "user-1", "original-ciphertext").
		WillReturnResult(sqlmock.NewResult(0, 0))

	job := &ReencryptJob{db: db}
	require.Error(t, job.updateRow(context.Background(), col, "user-1", "original-ciphertext", "sealed-value"))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestReencryptJob_UpdateRowUsesOriginalValueCAS(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	query := `UPDATE guliangiam.user_mfa_config SET totp_secret = $1 WHERE user_id = $2 AND totp_secret = $3`
	mock.ExpectExec(regexp.QuoteMeta(query)).
		WithArgs("sealed-value", "user-1", "original-ciphertext").
		WillReturnResult(sqlmock.NewResult(0, 1))

	job := &ReencryptJob{db: db}
	require.NoError(t, job.updateRow(context.Background(), col, "user-1", "original-ciphertext", "sealed-value"))
	require.NoError(t, mock.ExpectationsWereMet())
}

// Legacy checkpoints could point at a row the old job had fetched but never
// processed. The new job must restart that target instead of skipping the row.
func TestReencryptJob_RunFor_LegacyCheckpointRestartsTarget(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	legacy, rotating := newRotationEncryptor(t)
	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	token, err := legacy.EncryptField("unprocessed-secret")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "reencrypt.checkpoint")
	require.NoError(t, os.WriteFile(path, []byte(col.Table+"."+col.Column+"=user-1\n"), 0o600))

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).AddRow("user-1", token))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "unprocessed-secret", encryptor: rotating, table: col.Table, column: col.Column, pk: "user-1"}, "user-1", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config WHERE user_id > \\$1").
		WithArgs("user-1").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}))

	job := NewReencryptJob(db, rotating, path)
	job.SetBatchSize(2)
	stats, err := job.RunFor(context.Background(), []EncryptedColumn{col})
	require.NoError(t, err)
	assert.Equal(t, int64(1), stats.Updated)
	assert.True(t, stats.Completed)
	require.NoError(t, mock.ExpectationsWereMet())
}

// A checkpoint is valid only for the exact write algorithm and KEK set. Reusing
// it after changing the current key would skip rows still encrypted by that key.
func TestReencryptJob_RunFor_CheckpointRejectsDifferentRotation(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	legacyEncryptor, firstRotating := newRotationEncryptor(t)
	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	legacy, err := legacyEncryptor.EncryptField("legacy-secret")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "reencrypt.checkpoint")

	first := NewReencryptJob(db, firstRotating, path)
	first.SetBatchSize(2)
	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).
			AddRow("user-1", nil).
			AddRow("user-2", legacy))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "legacy-secret", encryptor: firstRotating, table: col.Table, column: col.Column, pk: "user-2"}, "user-2", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config WHERE user_id > \\$1").
		WithArgs("user-2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}))
	_, err = first.RunFor(context.Background(), []EncryptedColumn{col})
	require.NoError(t, err)

	t.Setenv("ENCRYPTION_ALGORITHM", "aes-256-gcm")
	t.Setenv("ENCRYPTION_KEY", "")
	t.Setenv("ENCRYPTION_KEY_CURRENT", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x6a}, 32)))
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x5a}, 32)))
	t.Setenv("ENCRYPTION_KEY_COMPAT", "")
	secondRotating := NewFieldEncryptor()

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).
			AddRow("user-1", nil).
			AddRow("user-2", legacy))
	mock.ExpectExec("UPDATE guliangiam.user_mfa_config SET totp_secret").
		WithArgs(encryptedValueArg{plaintext: "legacy-secret", encryptor: secondRotating, table: col.Table, column: col.Column, pk: "user-2"}, "user-2", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config WHERE user_id > \\$1").
		WithArgs("user-2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}))

	second := NewReencryptJob(db, secondRotating, path)
	second.SetBatchSize(2)
	stats, err := second.RunFor(context.Background(), []EncryptedColumn{col})
	require.NoError(t, err)
	assert.Equal(t, int64(1), stats.Updated)
	assert.True(t, stats.Completed)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestReencryptJob_RunFor_PreservesCheckpointWriteFailureOnCancellation(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	_, rotating := newRotationEncryptor(t)
	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: "user_id"}
	path := filepath.Join(t.TempDir(), "missing", "reencrypt.checkpoint")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	job := NewReencryptJob(db, rotating, path)
	completed, err := job.processTarget(ctx, job.columnTargets([]EncryptedColumn{col})[0])
	require.ErrorIs(t, err, context.Canceled)
	assert.Contains(t, err.Error(), "save re-encryption checkpoint")
	assert.False(t, completed)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestReencryptJob_RunFor_PreservesFetchAndCheckpointWriteFailures(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	_, rotating := newRotationEncryptor(t)
	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	path := filepath.Join(t.TempDir(), "missing", "reencrypt.checkpoint")
	fetchErr := errors.New("fetch failed")
	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 2").
		WillReturnError(fetchErr)

	job := NewReencryptJob(db, rotating, path)
	job.SetBatchSize(2)
	completed, err := job.processTarget(context.Background(), job.columnTargets([]EncryptedColumn{col})[0])
	require.ErrorIs(t, err, fetchErr)
	assert.Contains(t, err.Error(), "save re-encryption checkpoint")
	assert.False(t, completed)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestReencryptJob_RunFor_PreservesRetryAndCheckpointWriteFailures(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	_, rotating := newRotationEncryptor(t)
	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	target := rotationTarget{table: col.Table, column: col.Column, pkColumn: col.PKColumn}
	dir := t.TempDir()
	path := filepath.Join(dir, "reencrypt.checkpoint")
	job := NewReencryptJob(db, rotating, path)
	require.NoError(t, job.saveTargetState(target, targetCheckpointState{
		Cursor: "user-1", Pending: []string{"user-0"}, RetryNext: true,
	}))
	require.NoError(t, os.Chmod(path, 0o400))
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })

	retryErr := errors.New("retry failed")
	mock.ExpectQuery(`SELECT user_id, totp_secret FROM guliangiam.user_mfa_config WHERE user_id = \$1`).
		WithArgs("user-0").
		WillReturnError(retryErr)

	completed, err := job.processTarget(context.Background(), target)
	require.ErrorIs(t, err, retryErr)
	assert.Contains(t, err.Error(), "save re-encryption checkpoint")
	assert.False(t, completed)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestReencryptJob_RunFor_CheckpointWriteFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	_, rotating := newRotationEncryptor(t)
	col := EncryptedColumn{Table: tableUserMfaConfig, Column: "totp_secret", PKColumn: pkUserID}
	current, err := rotating.EncryptColumn(col.AAD("user-1"), "current-secret")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "missing", "reencrypt.checkpoint")

	mock.ExpectQuery("SELECT user_id, totp_secret FROM guliangiam.user_mfa_config ORDER BY user_id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "totp_secret"}).AddRow("user-1", current))

	job := NewReencryptJob(db, rotating, path)
	job.SetBatchSize(2)
	job.SetMaxRowsPerRun(1)
	stats, err := job.RunFor(context.Background(), []EncryptedColumn{col})
	require.Error(t, err)
	assert.False(t, stats.Completed)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// The cursor is keyed by the qualified table.column for resumable rotation.
func TestReencryptJob_MFACursorCheckpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reencrypt.checkpoint")
	job := &ReencryptJob{checkpoint: NewCheckpointStore(path)}
	job.saveCursor(MFASecretColumns[0], "user-1")
	assert.Equal(t, "user-1", job.loadCursor(MFASecretColumns[0]))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "guliangiam.user_mfa_config.totp_secret=user-1")
}

// The first rotation batch used to bind an empty string to `id > $1`; PostgreSQL
// infers uuid for that parameter and rejects "". The initial batch must omit the
// predicate so rotation can start on a UUID primary key.
func TestReencryptJob_FetchBatch_InitialCursorOmitsPredicate(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	job := &ReencryptJob{db: db, batchSize: 2}
	col := EncryptedColumn{Table: "guliangiam.webhooks", Column: "secret", PKColumn: "id"}

	mock.ExpectQuery("SELECT id, secret FROM guliangiam.webhooks ORDER BY id ASC LIMIT 2").
		WillReturnRows(sqlmock.NewRows([]string{"id", "secret"}).
			AddRow("pk-1", "token-1").
			AddRow("pk-2", ""))
	rows, err := job.fetchTargetBatch(context.Background(), col.Table, col.Column, col.PKColumn, "")
	require.NoError(t, err)
	require.Len(t, rows, 2, "empty values retain their PK for pagination")
	assert.Equal(t, "pk-1", rows[0].pk)
	assert.Equal(t, "token-1", rows[0].value)
	assert.Equal(t, "pk-2", rows[1].pk)
	assert.Empty(t, rows[1].value)

	mock.ExpectQuery("SELECT id, secret FROM guliangiam.webhooks WHERE id > \\$1").
		WithArgs("pk-2").
		WillReturnRows(sqlmock.NewRows([]string{"id", "secret"}))
	rows, err = job.fetchTargetBatch(context.Background(), col.Table, col.Column, col.PKColumn, "pk-2")
	require.NoError(t, err)
	assert.Empty(t, rows)
	require.NoError(t, mock.ExpectationsWereMet())
}

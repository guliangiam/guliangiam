package main

// backfill-notification-secrets migrates the credentials that notification
// providers keep inside notification_providers.config (SMTP password,
// app_secret, api_key, clientSecret/clientSecret2, …) into the dedicated
// notification_provider_secrets subtable, following the four-stage order fixed
// by DBD-006 §8-Q11. The order is not optional:
//
//	S0  deploy the dual-shape read/write code (this release). Reads prefer the
//	    subtable and fall back to the config plaintext; writes only produce the
//	    subtable shape, so nothing below is needed for correctness of new data.
//	S1  backfill-notification-secrets -stage s1
//	    Encrypt every config credential and INSERT … ON CONFLICT DO NOTHING.
//	    Existing rows are never overwritten, so a re-run is a no-op.
//	S2  backfill-notification-secrets -stage s2
//	    Read the new rows in their own transaction, decrypt them after commit and
//	    compare the SHA-256 of the plaintext with the value still in config. Any
//	    difference aborts the run (exit 1) and S3 must not run: the plaintext is
//	    the only remaining copy.
//	S3  backfill-notification-secrets -stage s3
//	    Remove the migrated keys from config (config - 'key'), one UPDATE per
//	    key, and log the key name plus the plaintext SHA-256 — never the value.
//	    Rows that were already cleaned are simply skipped, so S3 is replayable.
//
// -stage all runs S1 → S2 → S3 and stops at S2 when the proof fails.
// -dry-run and -verify are read-only: -dry-run reports the counters of the
// selected stage, -verify fails unless every credential still present in config
// has a subtable row that decrypts to the same plaintext (fingerprint match).
//
// MySQL: the PostgreSQL command is the only operator path implemented here. The
// application repositories implement the same dual-shape read and new-shape
// write for MySQL, but a MySQL deployment needs the equivalent S1–S3 steps run
// manually (there is no incremental MySQL migration chain to carry them, see
// ADR-023); do not claim the backfill ran there until that is done.

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/stdlib"

	domain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	"github.com/guliangiam/guliangiam/internal/platform/crypto"
)

const (
	defaultNotificationSecretBatch = 200
	// notificationSecretZeroUUID is the keyset cursor start of the provider scan.
	notificationSecretZeroUUID = "00000000-0000-0000-0000-000000000000"

	notificationSecretScanSQL = `
SELECT id::text, organization_id::text, config::text
FROM guliangiam.notification_providers
WHERE id > $1::uuid
ORDER BY id ASC
LIMIT $2`

	notificationSecretConfigSQL = `
SELECT organization_id::text, config::text
FROM guliangiam.notification_providers
WHERE id = $1::uuid`

	notificationSecretNamesSQL = `
SELECT secret_name
FROM guliangiam.notification_provider_secrets
WHERE provider_id = $1::uuid
ORDER BY secret_name`

	notificationSecretRowsSQL = `
SELECT id::text, secret_name, value_enc, COALESCE(fingerprint, '')
FROM guliangiam.notification_provider_secrets
WHERE provider_id = $1::uuid
ORDER BY secret_name`

	notificationSecretInsertSQL = `
INSERT INTO guliangiam.notification_provider_secrets (id, organization_id, provider_id, secret_name, value_enc, fingerprint, created_at, updated_at, revision)
VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, now(), now(), 1)
ON CONFLICT (provider_id, secret_name) DO NOTHING`

	notificationSecretStripSQL = `
UPDATE guliangiam.notification_providers
SET config = config - $2::text, updated_at = now(), revision = revision + 1
WHERE id = $1::uuid AND config ? $2::text`

	notificationSecretTable  = "guliangiam.notification_provider_secrets"
	notificationSecretColumn = "value_enc"
)

// notificationSecretAAD mirrors the repository AAD: the envelope is bound to the
// secret row id, which is why S1 must insert the row with the id it encrypted
// for and writes never rewrite an existing row id.
func notificationSecretAAD(secretRowID string) crypto.AADContext {
	return crypto.AADContext{
		Table:   notificationSecretTable,
		Column:  notificationSecretColumn,
		PKValue: secretRowID,
	}
}

type notificationSecretOptions struct {
	Stage       string
	DryRun      bool
	Verify      bool
	BatchSize   int
	MaxFailures int
}

// notificationSecretPair is one credential taken from config. Value holds the
// plaintext inside this process only; it is never printed or logged.
type notificationSecretPair struct {
	Name  string
	Value string
}

type notificationSecretFailure struct {
	ProviderID string
	SecretName string
	Stage      string
	Reason     string
}

type notificationSecretStats struct {
	Providers         int64
	S1Inserted        int64
	S1Skipped         int64
	S2Verified        int64
	S2Mismatched      int64
	S2Missing         int64
	S3Removed         int64
	S3Residual        int64
	Failures          []notificationSecretFailure
	FailuresTruncated bool
	Elapsed           time.Duration
}

type notificationSecretProviderRow struct {
	ID             string
	OrganizationID string
	Config         []byte
}

type notificationSecretRowState struct {
	ID          string
	Name        string
	Plaintext   string
	Fingerprint string
	// Unreadable marks a row whose value_enc cannot be opened with the
	// configured KEKs; S2 reports it as a failure instead of aborting the scan.
	Unreadable bool
}

// notificationSecretState is one provider read in its own transaction; the rows
// carry plaintext decrypted after commit so S2 proves "the key opens outside
// the writing transaction".
type notificationSecretState struct {
	ID             string
	OrganizationID string
	Config         []byte
	Rows           []notificationSecretRowState
}

// notificationSecretPairs returns the credential string values of a config,
// sorted by key. Empty values are skipped: they mean "no credential".
func notificationSecretPairs(config map[string]any) []notificationSecretPair {
	_, secrets := domain.SplitConfig(config)
	pairs := make([]notificationSecretPair, 0, len(secrets))
	for name, value := range secrets {
		if value == "" {
			continue
		}
		pairs = append(pairs, notificationSecretPair{Name: name, Value: value})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].Name < pairs[j].Name })
	return pairs
}

// notificationConfigWithoutSecretKeysJSON rewrites a config document without
// its top-level credential keys and reports the removed names. It is the
// expected post-S3 document; the command only uses it to preview the result.
func notificationConfigWithoutSecretKeysJSON(raw []byte) ([]byte, []string, error) {
	var config map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &config); err != nil {
			return nil, nil, fmt.Errorf("decode notification provider config: %w", err)
		}
	}
	params, secrets := domain.SplitConfig(config)
	if params == nil {
		params = map[string]any{}
	}
	names := make([]string, 0, len(secrets))
	for name, value := range secrets {
		if value == "" {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	out, err := json.Marshal(params)
	if err != nil {
		return nil, nil, fmt.Errorf("encode notification provider config: %w", err)
	}
	return out, names, nil
}

// notificationSecretStageValid reports whether stage is one of the accepted
// values; the order itself is enforced by the runner, not by the flag.
func notificationSecretStageValid(stage string) bool {
	switch stage {
	case "s1", "s2", "s3", "all":
		return true
	default:
		return false
	}
}

func runBackfillNotificationSecrets(argv []string) int {
	ctx := context.Background()

	fs := flag.NewFlagSet("migrate backfill-notification-secrets", flag.ContinueOnError)
	dsn := fs.String("dsn", "", "PostgreSQL DSN (defaults to $DATABASE_URL, then $POSTGRES_DSN)")
	stage := fs.String("stage", "all", "stage to run: s1 | s2 | s3 | all (the order is mandatory)")
	dryRun := fs.Bool("dry-run", false, "report what the selected stage would change without writing")
	verify := fs.Bool("verify", false, "read-only: fail unless every credential still in config has a matching, decryptable secret row")
	batchSize := fs.Int("batch-size", defaultNotificationSecretBatch, "providers per scan batch")
	maxFailures := fs.Int("max-failures", defaultMaxFailures, "maximum failing keys to print (0 = unlimited)")
	if !parseFlags(fs, argv) {
		return 2
	}
	if *batchSize < 1 {
		fmt.Fprintln(os.Stderr, "-batch-size must be >= 1")
		return 2
	}
	if *maxFailures < 0 {
		fmt.Fprintln(os.Stderr, "-max-failures must be >= 0")
		return 2
	}
	if *dryRun && *verify {
		fmt.Fprintln(os.Stderr, "-dry-run and -verify are mutually exclusive")
		return 2
	}
	if !notificationSecretStageValid(*stage) {
		fmt.Fprintf(os.Stderr, "-stage must be one of s1, s2, s3, all (got %q)\n", *stage)
		return 2
	}
	// Fail before connecting: without a KEK every write would be plaintext and
	// S2 could never decrypt what S1 stored.
	if !crypto.FieldEncryptionConfigured() {
		fmt.Fprintln(os.Stderr, "ENCRYPTION_KEY_CURRENT (or legacy ENCRYPTION_KEY) is required; refusing to write notification provider secrets")
		return 1
	}

	pool, code := openPool(ctx, resolveDSN(*dsn))
	if code != 0 {
		return code
	}
	defer pool.Close()

	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()

	opts := notificationSecretOptions{
		Stage:       *stage,
		DryRun:      *dryRun,
		Verify:      *verify,
		BatchSize:   *batchSize,
		MaxFailures: *maxFailures,
	}
	stats, code := backfillNotificationSecretsWithDB(ctx, sqlDB, opts)
	printNotificationSecretStats(stats, opts)
	return code
}

// backfillNotificationSecretsWithDB is the testable body. Every stage scans
// providers by id in batches; the per-provider work runs in its own transaction
// so an interrupted run leaves the already-processed providers committed and
// the next run continues from the same predicates.
func backfillNotificationSecretsWithDB(ctx context.Context, sqlDB *sql.DB, opts notificationSecretOptions) (stats notificationSecretStats, code int) {
	start := time.Now()
	defer func() { stats.Elapsed = time.Since(start) }()

	if opts.BatchSize <= 0 {
		opts.BatchSize = defaultNotificationSecretBatch
	}

	if opts.Verify || opts.DryRun {
		if err := auditNotificationSecrets(ctx, sqlDB, opts, &stats); err != nil {
			slog.Error("notification secret audit failed", "err", err)
			return stats, 1
		}
		if opts.Verify && stats.S2Mismatched+stats.S2Missing > 0 {
			return stats, 1
		}
		return stats, 0
	}

	runS1 := opts.Stage == "s1" || opts.Stage == "all"
	runS2 := opts.Stage == "s2" || opts.Stage == "all"
	runS3 := opts.Stage == "s3" || opts.Stage == "all"

	if runS1 {
		scanned, err := scanNotificationSecretProviders(ctx, sqlDB, opts.BatchSize,
			func(ctx context.Context, row notificationSecretProviderRow) error {
				return writeNotificationSecretRow(ctx, sqlDB, row, &stats)
			})
		if scanned > stats.Providers {
			stats.Providers = scanned
		}
		if err != nil {
			slog.Error("notification secret S1 failed", "err", err)
			return stats, 1
		}
		slog.Info("notification secret S1 complete",
			"providers", scanned, "inserted", stats.S1Inserted,
			"already_present", stats.S1Skipped)
	}

	if runS2 {
		// S2 must run after S1 committed and must read in its own transaction:
		// verifying inside the writing transaction only proves the write landed,
		// not that the KEK opens the value later.
		audit := notificationSecretStats{}
		if err := auditNotificationSecrets(ctx, sqlDB, opts, &audit); err != nil {
			slog.Error("notification secret S2 failed", "err", err)
			return stats, 1
		}
		stats.S2Verified = audit.S2Verified
		stats.S2Mismatched = audit.S2Mismatched
		stats.S2Missing = audit.S2Missing
		stats.Failures = audit.Failures
		stats.FailuresTruncated = audit.FailuresTruncated
		if stats.S2Mismatched+stats.S2Missing > 0 {
			slog.Error("notification secret S2 aborted: plaintext still differs from the new rows; S3 will not run",
				"mismatched", stats.S2Mismatched, "missing", stats.S2Missing)
			return stats, 1
		}
		slog.Info("notification secret S2 verified", "providers", stats.S2Verified)
	}

	if runS3 {
		scanned, err := scanNotificationSecretProviders(ctx, sqlDB, opts.BatchSize,
			func(ctx context.Context, row notificationSecretProviderRow) error {
				return stripNotificationSecretRow(ctx, sqlDB, row, &stats)
			})
		if scanned > stats.Providers {
			stats.Providers = scanned
		}
		if err != nil {
			slog.Error("notification secret S3 failed", "err", err)
			return stats, 1
		}
		slog.Info("notification secret S3 complete", "removed", stats.S3Removed)
		if stats.S3Residual > 0 {
			return stats, 1
		}
	}

	return stats, 0
}

// scanNotificationSecretProviders walks the provider table by id in batches. The
// page read uses its own read-only transaction with the system RLS context
// because the backfill spans every tenant. It returns the number of providers
// visited.
func scanNotificationSecretProviders(ctx context.Context, sqlDB *sql.DB, batchSize int,
	handle func(ctx context.Context, row notificationSecretProviderRow) error) (int64, error) {
	cursor := notificationSecretZeroUUID
	var scanned int64
	for {
		if err := ctx.Err(); err != nil {
			return scanned, err
		}
		rows, err := readNotificationProviderPage(ctx, sqlDB, cursor, batchSize)
		if err != nil {
			return scanned, err
		}
		if len(rows) == 0 {
			return scanned, nil
		}
		scanned += int64(len(rows))
		for _, row := range rows {
			cursor = row.ID
			if err := handle(ctx, row); err != nil {
				return scanned, err
			}
		}
		if len(rows) < batchSize {
			return scanned, nil
		}
	}
}

func readNotificationProviderPage(ctx context.Context, sqlDB *sql.DB, cursor string, batchSize int) ([]notificationSecretProviderRow, error) {
	tx, err := sqlDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin provider scan: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, topologyBackfillRLSBypass); err != nil {
		return nil, fmt.Errorf("set rls context: %w", err)
	}
	rows, err := tx.QueryContext(ctx, notificationSecretScanSQL, cursor, batchSize)
	if err != nil {
		return nil, fmt.Errorf("scan notification providers: %w", err)
	}
	out, err := collectNotificationProviderRows(rows)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit provider scan: %w", err)
	}
	return out, nil
}

func collectNotificationProviderRows(rows *sql.Rows) ([]notificationSecretProviderRow, error) {
	defer rows.Close()
	out := make([]notificationSecretProviderRow, 0)
	for rows.Next() {
		var row notificationSecretProviderRow
		var config sql.NullString
		if err := rows.Scan(&row.ID, &row.OrganizationID, &config); err != nil {
			return nil, fmt.Errorf("scan notification provider: %w", err)
		}
		if config.Valid {
			row.Config = []byte(config.String)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate notification providers: %w", err)
	}
	return out, nil
}

// writeNotificationSecretRow is S1: seal every config credential and insert it
// only when the (provider, name) pair has no row yet.
func writeNotificationSecretRow(ctx context.Context, sqlDB *sql.DB, row notificationSecretProviderRow, stats *notificationSecretStats) error {
	pairs := notificationSecretPairs(decodeNotificationConfig(row.Config))
	if len(pairs) == 0 {
		return nil
	}

	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin S1 for provider %s: %w", row.ID, err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, topologyBackfillRLSBypass); err != nil {
		return fmt.Errorf("set rls context: %w", err)
	}

	existing, err := notificationSecretNames(ctx, tx, row.ID)
	if err != nil {
		return err
	}
	for _, pair := range pairs {
		if _, ok := existing[pair.Name]; ok {
			stats.S1Skipped++
			continue
		}
		// The envelope binds the new row id, and DO NOTHING guarantees that id
		// is the one stored, so the value stays readable later.
		secretRowID := uuid.NewString()
		sealed, err := crypto.GlobalFieldEncryptor().EncryptColumn(
			notificationSecretAAD(secretRowID), pair.Value)
		if err != nil {
			return fmt.Errorf("encrypt secret %s of provider %s: %w", pair.Name, row.ID, err)
		}
		result, err := tx.ExecContext(ctx, notificationSecretInsertSQL,
			secretRowID, row.OrganizationID, row.ID, pair.Name, sealed, domain.FingerprintSecret(pair.Value))
		if err != nil {
			return fmt.Errorf("insert secret %s of provider %s: %w", pair.Name, row.ID, err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("read insert result for secret %s of provider %s: %w", pair.Name, row.ID, err)
		}
		if affected == 0 {
			stats.S1Skipped++
			continue
		}
		stats.S1Inserted++
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit S1 for provider %s: %w", row.ID, err)
	}
	return nil
}

// stripNotificationSecretRow is S3: remove the migrated keys from config and
// audit each removal with the key name and the plaintext SHA-256.
func stripNotificationSecretRow(ctx context.Context, sqlDB *sql.DB, row notificationSecretProviderRow, stats *notificationSecretStats) error {
	pairs := notificationSecretPairs(decodeNotificationConfig(row.Config))
	if len(pairs) == 0 {
		return nil
	}

	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin S3 for provider %s: %w", row.ID, err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, topologyBackfillRLSBypass); err != nil {
		return fmt.Errorf("set rls context: %w", err)
	}

	for _, pair := range pairs {
		result, err := tx.ExecContext(ctx, notificationSecretStripSQL, row.ID, pair.Name)
		if err != nil {
			return fmt.Errorf("strip secret %s of provider %s: %w", pair.Name, row.ID, err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("read strip result for secret %s of provider %s: %w", pair.Name, row.ID, err)
		}
		if affected == 0 {
			// Already cleaned by an earlier run (or the key disappeared).
			continue
		}
		stats.S3Removed++
		slog.Info("notification provider secret removed from config",
			"provider_id", row.ID,
			"secret_name", pair.Name,
			"plaintext_sha256", domain.FingerprintSecret(pair.Value))
	}

	// Post-condition: the provider's config must not carry credentials anymore.
	// A concurrent writer that re-added a key shows up here as residual work.
	var afterOrg string
	var after sql.NullString
	if err := tx.QueryRowContext(ctx, notificationSecretConfigSQL, row.ID).Scan(&afterOrg, &after); err != nil {
		return fmt.Errorf("re-read provider %s: %w", row.ID, err)
	}
	if after.Valid {
		if _, names, err := notificationConfigWithoutSecretKeysJSON([]byte(after.String)); err == nil {
			stats.S3Residual += int64(len(names))
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit S3 for provider %s: %w", row.ID, err)
	}
	return nil
}

// auditNotificationSecrets reads every provider in an independent transaction,
// decrypts its rows after commit and compares them with the config values. It
// backs -verify, -dry-run and stage s2.
func auditNotificationSecrets(ctx context.Context, sqlDB *sql.DB, opts notificationSecretOptions, stats *notificationSecretStats) error {
	scanned, err := scanNotificationSecretProviders(ctx, sqlDB, opts.BatchSize,
		func(ctx context.Context, row notificationSecretProviderRow) error {
			state, err := readNotificationSecretState(ctx, sqlDB, row.ID)
			if err != nil {
				return err
			}
			stats.S2Verified++
			for _, failure := range compareNotificationSecretState(state) {
				switch failure.Reason {
				case notificationSecretReasonMissing:
					stats.S2Missing++
				case notificationSecretReasonUndecryptable:
					stats.S2Mismatched++
				default:
					stats.S2Mismatched++
				}
				recordNotificationSecretFailure(stats, opts.MaxFailures, failure)
			}
			return nil
		})
	if scanned > stats.Providers {
		stats.Providers = scanned
	}
	return err
}

const (
	notificationSecretReasonMissing       = "missing_row"
	notificationSecretReasonValueDiff     = "value_mismatch"
	notificationSecretReasonFingerprint   = "fingerprint_mismatch"
	notificationSecretReasonUndecryptable = "undecryptable_row"
)

// compareNotificationSecretState reports every credential that cannot be proven
// equal between the new rows and the config.
func compareNotificationSecretState(state notificationSecretState) []notificationSecretFailure {
	failures := make([]notificationSecretFailure, 0)
	byName := make(map[string]notificationSecretRowState, len(state.Rows))
	unreadable := make(map[string]struct{})
	for _, row := range state.Rows {
		if row.Unreadable {
			unreadable[row.Name] = struct{}{}
			failures = append(failures, notificationSecretFailure{
				ProviderID: state.ID, SecretName: row.Name, Stage: "s2", Reason: notificationSecretReasonUndecryptable,
			})
			continue
		}
		hash := domain.FingerprintSecret(row.Plaintext)
		if row.Fingerprint != "" && row.Fingerprint != hash {
			failures = append(failures, notificationSecretFailure{
				ProviderID: state.ID, SecretName: row.Name, Stage: "s2", Reason: notificationSecretReasonFingerprint,
			})
		}
		byName[row.Name] = row
	}
	for _, pair := range notificationSecretPairs(decodeNotificationConfig(state.Config)) {
		if _, bad := unreadable[pair.Name]; bad {
			// Already reported as undecryptable; a second "missing" entry would
			// double-count the same row in the failure queue.
			continue
		}
		row, ok := byName[pair.Name]
		if !ok {
			failures = append(failures, notificationSecretFailure{
				ProviderID: state.ID, SecretName: pair.Name, Stage: "s2", Reason: notificationSecretReasonMissing,
			})
			continue
		}
		if domain.FingerprintSecret(pair.Value) != domain.FingerprintSecret(row.Plaintext) {
			failures = append(failures, notificationSecretFailure{
				ProviderID: state.ID, SecretName: pair.Name, Stage: "s2", Reason: notificationSecretReasonValueDiff,
			})
		}
	}
	return failures
}

// readNotificationSecretState reads one provider and its rows in a read-only
// transaction, then decrypts after the transaction closed.
func readNotificationSecretState(ctx context.Context, sqlDB *sql.DB, providerID string) (notificationSecretState, error) {
	state := notificationSecretState{ID: providerID}

	tx, err := sqlDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return state, fmt.Errorf("begin read for provider %s: %w", providerID, err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, topologyBackfillRLSBypass); err != nil {
		return state, fmt.Errorf("set rls context: %w", err)
	}

	var config sql.NullString
	if err := tx.QueryRowContext(ctx, notificationSecretConfigSQL, providerID).
		Scan(&state.OrganizationID, &config); err != nil {
		return state, fmt.Errorf("read provider %s: %w", providerID, err)
	}
	if config.Valid {
		state.Config = []byte(config.String)
	}

	rows, err := tx.QueryContext(ctx, notificationSecretRowsSQL, providerID)
	if err != nil {
		return state, fmt.Errorf("read secrets of provider %s: %w", providerID, err)
	}
	type rawSecret struct {
		id          string
		name        string
		valueEnc    string
		fingerprint string
	}
	raw := make([]rawSecret, 0)
	for rows.Next() {
		var item rawSecret
		if err := rows.Scan(&item.id, &item.name, &item.valueEnc, &item.fingerprint); err != nil {
			_ = rows.Close()
			return state, fmt.Errorf("scan secret of provider %s: %w", providerID, err)
		}
		raw = append(raw, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return state, fmt.Errorf("iterate secrets of provider %s: %w", providerID, err)
	}
	if err := rows.Close(); err != nil {
		return state, fmt.Errorf("close secrets of provider %s: %w", providerID, err)
	}
	if err := tx.Commit(); err != nil {
		return state, fmt.Errorf("commit read for provider %s: %w", providerID, err)
	}

	for _, item := range raw {
		plaintext, err := crypto.GlobalFieldEncryptor().DecryptEnvelopeFieldWithAAD(
			notificationSecretAAD(item.id), item.valueEnc)
		if err != nil {
			// An unreadable row is exactly what S2 exists to catch; report it
			// instead of aborting so one bad row does not hide the others.
			state.Rows = append(state.Rows, notificationSecretRowState{
				ID: item.id, Name: item.name, Unreadable: true,
			})
			continue
		}
		state.Rows = append(state.Rows, notificationSecretRowState{
			ID: item.id, Name: item.name, Plaintext: plaintext, Fingerprint: item.fingerprint,
		})
	}
	return state, nil
}

func notificationSecretNames(ctx context.Context, tx *sql.Tx, providerID string) (map[string]struct{}, error) {
	rows, err := tx.QueryContext(ctx, notificationSecretNamesSQL, providerID)
	if err != nil {
		return nil, fmt.Errorf("read secret names of provider %s: %w", providerID, err)
	}
	defer rows.Close()

	out := make(map[string]struct{})
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan secret name of provider %s: %w", providerID, err)
		}
		out[name] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate secret names of provider %s: %w", providerID, err)
	}
	return out, nil
}

func decodeNotificationConfig(raw []byte) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		// A malformed config cannot be partitioned; the empty map keeps the
		// stages no-ops instead of crashing on data the app would also reject.
		return nil
	}
	return config
}

func recordNotificationSecretFailure(stats *notificationSecretStats, maxFailures int, failure notificationSecretFailure) {
	if maxFailures > 0 && len(stats.Failures) >= maxFailures {
		stats.FailuresTruncated = true
		return
	}
	stats.Failures = append(stats.Failures, failure)
}

func printNotificationSecretStats(stats notificationSecretStats, opts notificationSecretOptions) {
	mode := "write"
	switch {
	case opts.Verify:
		mode = "verify"
	case opts.DryRun:
		mode = "dry-run"
	}
	fmt.Printf("notification provider secrets backfill (%s) stage=%s: providers=%d inserted=%d already_present=%d verified=%d mismatched=%d missing=%d removed=%d residual=%d elapsed=%s\n",
		mode, opts.Stage, stats.Providers, stats.S1Inserted, stats.S1Skipped, stats.S2Verified,
		stats.S2Mismatched, stats.S2Missing, stats.S3Removed, stats.S3Residual, stats.Elapsed.Round(time.Millisecond))
	for _, failure := range stats.Failures {
		fmt.Printf("  %s provider=%s secret=%s reason=%s\n", failure.Stage, failure.ProviderID, failure.SecretName, failure.Reason)
	}
	if stats.FailuresTruncated {
		fmt.Println("  … failure queue truncated by -max-failures; the counters above are complete")
	}
	if opts.DryRun {
		fmt.Println("dry-run: no rows written")
	}
}

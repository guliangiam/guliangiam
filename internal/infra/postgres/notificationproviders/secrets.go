package notificationproviders

// notification_provider_secrets holds the credentials that used to live inside
// notification_providers.config (SMTP password, app_secret, api_key, numbered
// clientSecret variants). The table stores one envelope per row, so the KEK
// rotation job can re-seal each value independently of the config JSONB.
//
// Reads are dual-shape during the migration window: rows of the subtable win
// over the same key in config, and a provider without rows keeps using its
// config plaintext. Writes only ever produce the new shape — config keeps the
// non-secret parameters and every credential becomes a row.

import (
	"context"
	"errors"
	"sort"

	"github.com/google/uuid"

	domain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	"github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	notificationProviderSecretTable  = "guliangiam.notification_provider_secrets"
	notificationProviderSecretColumn = "value_enc"
)

func notificationProviderSecretAAD(secretRowID string) crypto.AADContext {
	return crypto.AADContext{
		Table:   notificationProviderSecretTable,
		Column:  notificationProviderSecretColumn,
		PKValue: secretRowID,
	}
}

// loadProviderSecrets returns the decrypted credentials of the given providers,
// grouped by provider id. One query serves the whole page so List does not fan
// out into N+1 round trips.
func (r Repository) loadProviderSecrets(ctx context.Context, providerIDs []string) (map[string]map[string]string, error) {
	if len(providerIDs) == 0 || !notificationProviderEncryptedMapper.IsEnabled() {
		return nil, nil
	}

	rows, err := r.db.Query(ctx, queryListNotificationProviderSecrets, providerIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]map[string]string, len(providerIDs))
	for rows.Next() {
		var providerID, rowID, name, stored string
		if err := rows.Scan(&providerID, &rowID, &name, &stored); err != nil {
			return nil, err
		}
		plaintext, err := openProviderSecret(rowID, stored)
		if err != nil {
			return nil, err
		}
		if out[providerID] == nil {
			out[providerID] = make(map[string]string, 1)
		}
		out[providerID][name] = plaintext
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, rowsErr
	}
	return out, nil
}

// applyProviderSecrets merges the decrypted rows into the provider view: config
// receives every value (new table wins over a stale plaintext key) so the
// runtime readers — delivery factory and Push MFA — keep resolving credentials
// from the same map, and Secrets exposes the authoritative set for the write
// path.
func applyProviderSecrets(provider *domain.NotificationProvider, secrets map[string]string) {
	if len(secrets) == 0 {
		return
	}
	if provider.Config == nil {
		provider.Config = make(map[string]any, len(secrets))
	}
	for name, value := range secrets {
		provider.Config[name] = value
	}
	provider.Secrets = secrets
}

// applyPageSecrets decorates a page of providers with their credentials.
func (r Repository) applyPageSecrets(ctx context.Context, providers []*domain.NotificationProvider) error {
	if len(providers) == 0 {
		return nil
	}
	ids := make([]string, 0, len(providers))
	for _, provider := range providers {
		ids = append(ids, provider.ID)
	}
	byProvider, err := r.loadProviderSecrets(ctx, ids)
	if err != nil {
		return err
	}
	for _, provider := range providers {
		applyProviderSecrets(provider, byProvider[provider.ID])
	}
	return nil
}

// replaceProviderSecrets writes provider.Secrets as the complete credential set
// of the provider: every non-empty value is upserted, and rows the caller
// dropped are deleted. A nil map means "leave the stored rows untouched", which
// is what callers that only touched non-secret columns send.
func (r Repository) replaceProviderSecrets(ctx context.Context, provider *domain.NotificationProvider) error {
	if provider.Secrets == nil {
		return nil
	}
	existing, err := r.secretRowIDs(ctx, provider)
	if err != nil {
		return err
	}

	names := make([]string, 0, len(provider.Secrets))
	for name, plaintext := range provider.Secrets {
		if plaintext != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	for _, name := range names {
		// The envelope is bound to the row id, so an existing row keeps its id;
		// generating a new one would make the stored value unreadable.
		rowID := existing[name]
		if rowID == "" {
			rowID = uuid.NewString()
		}
		sealed, err := sealProviderSecret(rowID, provider.Secrets[name])
		if err != nil {
			return err
		}
		if _, err := r.db.Exec(ctx, queryUpsertNotificationProviderSecret,
			rowID, provider.OrganizationID, provider.ID, name, sealed,
			domain.FingerprintSecret(provider.Secrets[name]), provider.UpdatedAt,
		); err != nil {
			return err
		}
	}

	if _, err := r.db.Exec(ctx, queryDeleteNotificationProviderSecrets, provider.ID, provider.OrganizationID, names); err != nil {
		return err
	}
	return nil
}

// secretRowIDs maps secret_name to the stored row id so upserts keep the AAD
// binding of rows that already exist.
func (r Repository) secretRowIDs(ctx context.Context, provider *domain.NotificationProvider) (map[string]string, error) {
	rows, err := r.db.Query(ctx, queryListNotificationProviderSecretIDs, provider.ID, provider.OrganizationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]string, len(provider.Secrets))
	for rows.Next() {
		var name, rowID string
		if err := rows.Scan(&name, &rowID); err != nil {
			return nil, err
		}
		out[name] = rowID
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, rowsErr
	}
	return out, nil
}

func sealProviderSecret(secretRowID, plaintext string) (string, error) {
	sealed, err := notificationProviderEncryptedMapper.EncryptColumn(notificationProviderSecretAAD(secretRowID), plaintext)
	if err != nil {
		return "", apperrors.WrapInternalf(err, "encrypt %s.%s", notificationProviderSecretTable, notificationProviderSecretColumn)
	}
	return sealed, nil
}

// openProviderSecret decrypts a credential row. The column only ever holds
// envelopes, so a plaintext value is a data invariant violation and fails
// closed instead of being handed to a delivery adapter.
func openProviderSecret(secretRowID, stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	plaintext, err := notificationProviderEncryptedMapper.DecryptEnvelopeColumn(notificationProviderSecretAAD(secretRowID), stored)
	if err == nil {
		return plaintext, nil
	}
	if errors.Is(err, crypto.ErrNotEnvelope) {
		return "", apperrors.NewInternalf(
			"%s.%s for secret row %s is not envelope-encrypted; restore the row from backup",
			notificationProviderSecretTable, notificationProviderSecretColumn, secretRowID)
	}
	return "", apperrors.WrapInternalf(err, "decrypt %s.%s for secret row %s",
		notificationProviderSecretTable, notificationProviderSecretColumn, secretRowID)
}

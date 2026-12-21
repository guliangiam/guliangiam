package notificationproviders

import (
	domain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
)

// patchProviderSecrets applies the credentials submitted by a PATCH on top of
// the stored ones. Semantics match the console contract:
//
//   - a masked echo of the stored value keeps the stored value (the read
//     projection masks credentials, and echoing a mask must not overwrite it);
//   - an explicit empty string removes the secret (the console omits blank
//     editors, so an empty value is a deliberate clear);
//   - any other value replaces it.
//
// The result is the submitted set, so the repository can drop the rows the
// caller removed; it stays nil only when neither side has a credential.
func patchProviderSecrets(current map[string]string, patch map[string]string) map[string]string {
	if len(patch) == 0 {
		return current
	}
	out := make(map[string]string, len(current)+len(patch))
	for name, value := range current {
		out[name] = value
	}
	for name, value := range patch {
		if value == "" {
			delete(out, name)
			continue
		}
		if stored, ok := current[name]; ok && stored != "" && value == maskSecret(stored) {
			out[name] = stored
			continue
		}
		out[name] = value
	}
	if len(out) == 0 && len(current) == 0 {
		return nil
	}
	return out
}

// settleProviderSecrets strips credential keys from Config and folds their
// values into Secrets so a write never sends plaintext credentials back into
// the config JSONB.
//
// It matters because Update rewrites the whole config column: a provider whose
// config still carries legacy plaintext (the state before the S1 backfill) must
// have those values persisted to the secret rows in the same statement instead
// of being written back verbatim. Values read from the subtable already shadow
// the config ones, so the fold is idempotent.
func settleProviderSecrets(provider *domain.NotificationProvider) {
	params, fromConfig := domain.SplitConfig(provider.Config)
	if params == nil {
		params = map[string]any{}
	}
	provider.Config = params
	if len(fromConfig) == 0 {
		return
	}
	merged := make(map[string]string, len(provider.Secrets)+len(fromConfig))
	for name, value := range provider.Secrets {
		merged[name] = value
	}
	for name, value := range fromConfig {
		if _, ok := merged[name]; ok || value == "" {
			continue
		}
		merged[name] = value
	}
	if len(merged) == 0 {
		return
	}
	provider.Secrets = merged
}

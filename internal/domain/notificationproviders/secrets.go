package notificationproviders

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/guliangiam/guliangiam/internal/platform/redact"
)

// IsSecretKey reports whether a notification provider config key carries a
// credential. The platform vocabulary comes from redact; numbered variants such
// as clientSecret2 are recognized too because the canonical matcher does not
// treat a trailing digit as a suffix.
//
// This is the single definition shared by the app-layer read projection, the
// config/secret split and the operator backfill: a second matcher would drift
// and leave a credential in config that the other side no longer recognizes.
func IsSecretKey(key string) bool {
	return redact.IsSensitiveField(key) ||
		redact.IsSensitiveField(strings.TrimRight(key, "0123456789"))
}

// SplitConfig separates top-level credential values from non-secret parameters.
//
// A top-level string value whose key is a secret goes to secrets; everything
// else — nested maps, slices and non-string values — stays in params verbatim,
// so deep structures keep their shape and only the first level is partitioned.
// secrets is nil when the config holds no credential, which lets the write path
// tell "nothing to change" apart from "clear everything".
func SplitConfig(config map[string]any) (params map[string]any, secrets map[string]string) {
	if config == nil {
		return nil, nil
	}
	params = make(map[string]any, len(config))
	for key, value := range config {
		if text, ok := value.(string); ok && IsSecretKey(key) {
			if secrets == nil {
				secrets = make(map[string]string, 1)
			}
			secrets[key] = text
			continue
		}
		params[key] = value
	}
	return params, secrets
}

// SplitConfigJSON decodes a raw provider config JSON document and partitions it
// with SplitConfig. It is the raw-document entry point for the operator
// backfill, whose scan rows carry config as bytes. An empty document yields nil
// results without touching JSON; malformed JSON returns the decode error so the
// caller preserves its own failure semantics.
func SplitConfigJSON(raw []byte) (params map[string]any, secrets map[string]string, err error) {
	if len(raw) == 0 {
		return nil, nil, nil
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, nil, err
	}
	params, secrets = SplitConfig(config)
	return params, secrets, nil
}

// FingerprintSecret returns the lowercase hex SHA-256 of a plaintext secret.
//
// It is the comparison value the credential backfill stores and audits: a
// fingerprint proves "the new row holds the same plaintext as config" without
// keeping or printing the plaintext itself.
func FingerprintSecret(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

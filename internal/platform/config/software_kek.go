package config

import (
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// SoftwareKEKPolicy is the startup decision for the field-encryption root key
// (KEK) custody. It mirrors platformjwks.EphemeralSigningPolicy: Allowed reports
// whether startup may proceed with the selected key source, and Escaped reports
// that production explicitly opted in to a software KEK through
// ALLOW_SOFTWARE_KEK_IN_PROD. See docs/design/infrastructure/encryption.md.
type SoftwareKEKPolicy struct {
	Allowed bool
	Escaped bool
}

// ResolveSoftwareKEKPolicy is the single decision point for whether a production
// process may run with a software (environment-variable) KEK. A managed source
// (vault) is never gated by the switch; non-production environments keep the
// historical software-KEK behavior. Production fails closed unless the escape
// hatch is explicitly enabled, and an unparseable switch literal also fails
// closed rather than silently disabling the gate.
//
// The helper reads only the provider type and the switch literal, never key
// material, so it is safe to unit-test in an isolated process. Only "vault" is
// treated as managed; every other provider value (including unknown ones) is
// classified as software so the production gate cannot be bypassed by an
// unexpected provider name. InitKMSProvider rejects unknown values before this
// step runs in the real startup path.
func ResolveSoftwareKEKPolicy(isProduction bool, providerName, allowLiteral string) (SoftwareKEKPolicy, error) {
	if strings.EqualFold(strings.TrimSpace(providerName), "vault") {
		return SoftwareKEKPolicy{Allowed: true}, nil
	}
	if !isProduction {
		return SoftwareKEKPolicy{Allowed: true}, nil
	}

	value, ok := parseSoftwareKEKLiteral(allowLiteral)
	if !ok {
		return SoftwareKEKPolicy{}, apperrors.NewInvalidArgument(
			"ALLOW_SOFTWARE_KEK_IN_PROD must be a boolean (true/false/1/0/yes/no/on/off); " +
				"refusing to start with an unparseable value in production")
	}
	if value {
		return SoftwareKEKPolicy{Allowed: true, Escaped: true}, nil
	}
	return SoftwareKEKPolicy{}, apperrors.NewInvalidArgument(
		"Production requires KMS/HSM, or explicitly set ALLOW_SOFTWARE_KEK_IN_PROD=true")
}

// SoftwareKEKPosture is the process-level security posture published once at
// startup (before the listener is created) and read-only afterward by the ops
// and diagnostic surfaces. ProviderDescribe carries only the KeyProvider type
// name (KeyProvider.Describe()), never key material. The zero value means the
// escape hatch is not active, so projection fields stay omitted by default.
type SoftwareKEKPosture struct {
	Escaped          bool
	ProviderDescribe string
}

var softwareKEKPosture SoftwareKEKPosture

// SetSoftwareKEKPosture publishes the startup decision. It follows the same
// set-once-then-read contract as currentKeyProvider: bootstrap calls it before
// creating the listener, projection handlers read it afterward.
func SetSoftwareKEKPosture(p SoftwareKEKPosture) { softwareKEKPosture = p }

// CurrentSoftwareKEKPosture returns the published posture for projection.
func CurrentSoftwareKEKPosture() SoftwareKEKPosture { return softwareKEKPosture }

// parseSoftwareKEKLiteral parses the escape-hatch boolean. An empty literal is
// the default (false, ok=true); a non-empty unparseable literal returns ok=false
// so the caller fails closed. The truthy/falsy sets match the escape-hatch family
// (ALLOW_EPHEMERAL_SIGNING_KEYS) while keeping ADR-021 fail-close discipline.
func parseSoftwareKEKLiteral(raw string) (value, ok bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return false, true
	case "true", "1", "yes", "on":
		return true, true
	case "false", "0", "no", "off":
		return false, true
	default:
		return false, false
	}
}

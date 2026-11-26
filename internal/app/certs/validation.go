package certs

import (
	"slices"
	"strings"

	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// The closed sets below are the single source for both the accept/reject rule
// and the 422 `allowed` metadata.
var validScopes = []string{"JWT", certTypeSSL}
var validTypes = []string{"x509", certTypeSSL}
var validCryptoAlgorithms = []string{
	"RS256", "RS384", "RS512",
	"ES256", "ES384", "ES512",
	"PS256", "PS384", "PS512",
}

func validateCreateCertCommand(command CreateCertCommand) error {
	if strings.TrimSpace(command.OrganizationID) == "" {
		return apperrors.NewInvalidArgument("organizationId is required")
	}
	if strings.TrimSpace(command.Name) == "" {
		return apperrors.NewInvalidArgument("name is required")
	}
	if strings.TrimSpace(command.DisplayName) == "" {
		return apperrors.NewInvalidArgument("displayName is required")
	}
	if command.Scope != "" && !slices.Contains(validScopes, command.Scope) {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid scope, must be JWT or SSL", map[string]any{"field": "scope", "value": command.Scope, "allowed": append([]string{}, validScopes...)})
	}
	if command.Type != "" && !slices.Contains(validTypes, command.Type) {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid type, must be x509 or SSL", map[string]any{"field": "type", "value": command.Type, "allowed": append([]string{}, validTypes...)})
	}
	if command.CryptoAlgorithm != "" && !slices.Contains(validCryptoAlgorithms, command.CryptoAlgorithm) {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid cryptoAlgorithm", map[string]any{"field": "cryptoAlgorithm", "value": command.CryptoAlgorithm, "allowed": append([]string{}, validCryptoAlgorithms...)})
	}
	if command.Generate && command.Type == certTypeSSL {
		return apperrors.NewInvalidArgument("certificates of type SSL are issued via ACME or upload; server-side generation is not supported")
	}
	if err := validateMaterialFields(command.BitSize, command.ExpireInYears, command.Certificate, command.PrivateKey, command.Generate); err != nil {
		return err
	}
	return nil
}

func validatePatchCertCommand(command PatchCertCommand) error {
	if command.DisplayName != nil && strings.TrimSpace(*command.DisplayName) == "" {
		return apperrors.NewInvalidArgument("displayName must not be blank")
	}
	if command.Scope != nil && !slices.Contains(validScopes, *command.Scope) {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid scope, must be JWT or SSL", map[string]any{"field": "scope", "value": *command.Scope, "allowed": append([]string{}, validScopes...)})
	}
	if command.Type != nil && !slices.Contains(validTypes, *command.Type) {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid type, must be x509 or SSL", map[string]any{"field": "type", "value": *command.Type, "allowed": append([]string{}, validTypes...)})
	}
	if command.CryptoAlgorithm != nil && !slices.Contains(validCryptoAlgorithms, *command.CryptoAlgorithm) {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid cryptoAlgorithm", map[string]any{"field": "cryptoAlgorithm", "value": *command.CryptoAlgorithm, "allowed": append([]string{}, validCryptoAlgorithms...)})
	}
	bitSize, expireInYears, certificate, privateKey := 0, 0, "", ""
	if command.BitSize != nil {
		bitSize = *command.BitSize
	}
	if command.ExpireInYears != nil {
		expireInYears = *command.ExpireInYears
	}
	if command.Certificate != nil {
		certificate = *command.Certificate
	}
	if command.PrivateKey != nil {
		privateKey = *command.PrivateKey
	}
	if err := validateMaterialFields(bitSize, expireInYears, certificate, privateKey, false); err != nil {
		return err
	}
	return nil
}

// validateMaterialFields enforces the numeric parameter ranges and, for
// caller-supplied material, that certificate/privateKey parse as standard PEM
// and belong to the same key pair. Zero values for bitSize/expireInYears mean
// "unset" (defaults apply downstream). Skipped for generated material, which
// is produced by the trusted generator rather than parsed back for trust.
func validateMaterialFields(bitSize, expireInYears int, certificate, privateKey string, generate bool) error {
	if bitSize != 0 && !slices.Contains(platformcrypto.ValidRSABitSizes, bitSize) {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid bitSize, must be 2048, 3072 or 4096", map[string]any{"field": "bitSize", "value": bitSize, "allowed": append([]int(nil), platformcrypto.ValidRSABitSizes...)})
	}
	if expireInYears != 0 && (expireInYears < 1 || expireInYears > 30) {
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid expireInYears, must be between 1 and 30", map[string]any{"field": "expireInYears", "value": expireInYears, "min": 1, "max": 30})
	}
	if generate {
		return nil
	}
	if strings.TrimSpace(certificate) != "" {
		if _, err := platformcrypto.ParseCertificatePEMBundle(certificate); err != nil {
			return err
		}
	}
	if strings.TrimSpace(privateKey) != "" {
		if _, err := platformcrypto.ParsePrivateKeyPEM(privateKey); err != nil {
			return err
		}
	}
	if strings.TrimSpace(certificate) != "" && strings.TrimSpace(privateKey) != "" {
		if err := platformcrypto.AssertPrivateKeyMatchesCertificate(privateKey, certificate); err != nil {
			return err
		}
	}
	return nil
}

// assertAlgorithmMatchesMaterial ties the declared cryptoAlgorithm to the family of the
// stored material. The certificate is what SAML metadata and JWKS consumers verify with,
// so a record labelled RS256 over an ECDSA key advertises a public key that cannot verify
// what it is published for. Empty algorithm, absent material and unparsable material are
// skipped: the first declares nothing, and parse failures belong to validateMaterialFields.
func assertAlgorithmMatchesMaterial(algorithm, certificate, privateKey string) error {
	if strings.TrimSpace(algorithm) == "" {
		return nil
	}
	material := platformcrypto.KeyFamilyForCertificate(certificate)
	if material == "" {
		material = platformcrypto.KeyFamilyForMaterial("", privateKey)
	}
	if material == "" || platformcrypto.KeyFamilyForAlgorithm(algorithm) == material {
		return nil
	}
	return apperrors.NewWithMeta(
		apperrors.CodeUnprocessableEntity,
		"cryptoAlgorithm does not match the certificate material",
		map[string]any{"field": "cryptoAlgorithm", "value": algorithm, "keyFamily": material},
	)
}

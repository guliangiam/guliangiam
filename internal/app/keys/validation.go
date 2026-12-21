package keys

import (
	"strings"

	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// validateKeyMaterial rejects unparsable PEM before persistence and catches
// mismatched pairs early; generated material is produced by the trusted
// generator and skipped.
func validateKeyMaterial(publicKey, privateKey string, generate bool) error {
	if generate {
		return nil
	}
	publicKey = strings.TrimSpace(publicKey)
	privateKey = strings.TrimSpace(privateKey)
	if publicKey != "" {
		if _, err := platformcrypto.ParsePublicKeyPEM(publicKey); err != nil {
			return err
		}
	}
	if privateKey != "" {
		if _, err := platformcrypto.ParsePrivateKeyPEM(privateKey); err != nil {
			return err
		}
	}
	if publicKey != "" && privateKey != "" {
		if err := platformcrypto.AssertPrivateKeyMatchesPublicKey(privateKey, publicKey); err != nil {
			return err
		}
	}
	return nil
}

// assertAlgorithmMatchesMaterial ties the declared algorithm to the family of
// the stored PEM. The application JWKS document advertises the record under its
// algorithm, so an RS256 label over an ECDSA key hands a relying party a public
// key that cannot verify what it is published for, and a name outside the
// vocabulary describes no signing pair at all. Empty algorithm or unparsable
// material is skipped: the first declares nothing, the second is reported by
// validateKeyMaterial.
func assertAlgorithmMatchesMaterial(algorithm, publicKey, privateKey string) error {
	if strings.TrimSpace(algorithm) == "" {
		return nil
	}
	material := platformcrypto.KeyFamilyForMaterial(publicKey, privateKey)
	if material == "" {
		return nil
	}
	if declared := platformcrypto.KeyFamilyForAlgorithm(algorithm); declared != material {
		return apperrors.NewWithMeta(
			apperrors.CodeUnprocessableEntity,
			"algorithm does not match the key material",
			map[string]any{
				"field":     "algorithm",
				"value":     algorithm,
				"expected":  material,
				"keyFamily": material,
			},
		)
	}
	return nil
}

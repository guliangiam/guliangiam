package keys

import (
	"strings"

	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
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

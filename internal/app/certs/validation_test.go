package certs

import (
	"errors"
	"testing"

	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateCreateCertCommand(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		cmd := CreateCertCommand{OrganizationID: "org-001", Name: "cert", DisplayName: "My Cert"}
		assert.NoError(t, validateCreateCertCommand(cmd))
	})
	t.Run("valid_with_scope_and_type", func(t *testing.T) {
		cmd := CreateCertCommand{OrganizationID: "org-001", Name: "cert", DisplayName: "My Cert", Scope: "JWT", Type: "x509", CryptoAlgorithm: "RS256"}
		assert.NoError(t, validateCreateCertCommand(cmd))
	})
	t.Run("missing_org", func(t *testing.T) {
		cmd := CreateCertCommand{Name: "cert", DisplayName: "My Cert"}
		assert.Error(t, validateCreateCertCommand(cmd))
	})
	t.Run("invalid_scope", func(t *testing.T) {
		cmd := CreateCertCommand{OrganizationID: "org-001", Name: "cert", DisplayName: "My Cert", Scope: "invalid"}
		assert.Error(t, validateCreateCertCommand(cmd))
	})
	t.Run("invalid_type", func(t *testing.T) {
		cmd := CreateCertCommand{OrganizationID: "org-001", Name: "cert", DisplayName: "My Cert", Type: "invalid"}
		assert.Error(t, validateCreateCertCommand(cmd))
	})
	t.Run("invalid_crypto_algorithm", func(t *testing.T) {
		cmd := CreateCertCommand{OrganizationID: "org-001", Name: "cert", DisplayName: "My Cert", CryptoAlgorithm: "invalid"}
		assert.Error(t, validateCreateCertCommand(cmd))
	})
}

func TestValidatePatchCertCommand(t *testing.T) {
	t.Run("valid_nil", func(t *testing.T) {
		assert.NoError(t, validatePatchCertCommand(PatchCertCommand{}))
	})
	t.Run("invalid_scope", func(t *testing.T) {
		invalid := "invalid"
		assert.Error(t, validatePatchCertCommand(PatchCertCommand{Scope: &invalid}))
	})
	t.Run("invalid_crypto", func(t *testing.T) {
		invalid := "invalid"
		assert.Error(t, validatePatchCertCommand(PatchCertCommand{CryptoAlgorithm: &invalid}))
	})
	t.Run("valid_scope", func(t *testing.T) {
		scope := "JWT"
		assert.NoError(t, validatePatchCertCommand(PatchCertCommand{Scope: &scope}))
	})
}

func TestCertValidation_Answers422(t *testing.T) {
	badScope, badType, badAlgo := "bogus", "bogus", "bogus"
	tests := []struct {
		name string
		err  error
	}{
		{"create_scope", validateCreateCertCommand(CreateCertCommand{OrganizationID: "org-001", Name: "cert", DisplayName: "My Cert", Scope: badScope})},
		{"create_type", validateCreateCertCommand(CreateCertCommand{OrganizationID: "org-001", Name: "cert", DisplayName: "My Cert", Type: badType})},
		{"create_crypto", validateCreateCertCommand(CreateCertCommand{OrganizationID: "org-001", Name: "cert", DisplayName: "My Cert", CryptoAlgorithm: badAlgo})},
		{"patch_scope", validatePatchCertCommand(PatchCertCommand{Scope: &badScope})},
		{"patch_type", validatePatchCertCommand(PatchCertCommand{Type: &badType})},
		{"patch_crypto", validatePatchCertCommand(PatchCertCommand{CryptoAlgorithm: &badAlgo})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var appErr *apperrors.Error
			if !errors.As(tt.err, &appErr) {
				t.Fatalf("expected *apperrors.Error, got %T (%v)", tt.err, tt.err)
			}
			assert.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
			assert.NotNil(t, appErr.Meta["field"])
			assert.NotNil(t, appErr.Meta["allowed"])
		})
	}
}

func TestAssertAlgorithmMatchesMaterial(t *testing.T) {
	ecPriv, _, err := platformcrypto.GenerateKeyPairPEM("ES256", 0)
	require.NoError(t, err)
	ecCert, _, err := platformcrypto.GenerateSelfSignedCertificatePEM(platformcrypto.SelfSignedCertSpec{
		PrivateKeyPEM: ecPriv,
		CommonName:    "ec.example.com",
	})
	require.NoError(t, err)
	rsaPriv, _, err := platformcrypto.GenerateKeyPairPEM("RS256", 2048)
	require.NoError(t, err)
	rsaCert, _, err := platformcrypto.GenerateSelfSignedCertificatePEM(platformcrypto.SelfSignedCertSpec{
		PrivateKeyPEM: rsaPriv,
		CommonName:    "rsa.example.com",
	})
	require.NoError(t, err)

	assert.NoError(t, assertAlgorithmMatchesMaterial("ES256", ecCert, ecPriv))
	assert.NoError(t, assertAlgorithmMatchesMaterial("RS256", rsaCert, ""))
	// A record published as RS256 cannot be verified with an ECDSA certificate.
	err = assertAlgorithmMatchesMaterial("RS256", ecCert, ecPriv)
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code)
	// Nothing declared or nothing parsable leaves the decision to the other validators.
	assert.NoError(t, assertAlgorithmMatchesMaterial("", ecCert, ecPriv))
	assert.NoError(t, assertAlgorithmMatchesMaterial("RS256", "not a certificate", ""))
}

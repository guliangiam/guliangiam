package certs

import (
	"context"
	"crypto/rsa"
	"strings"
	"testing"
	"time"

	certdomain "github.com/guliangiam/guliangiam/internal/domain/certs"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func generateCommand() CreateCertCommand {
	return CreateCertCommand{
		OrganizationID:  "org-1",
		Name:            "my-cert",
		DisplayName:     "My Cert",
		Scope:           "JWT",
		Type:            "x509",
		CryptoAlgorithm: "RS256",
		BitSize:         2048,
		ExpireInYears:   2,
		Domain:          []string{"iam.example.com", "not a hostname!!", "iam.example.com"},
		Generate:        true,
	}
}

func TestCreateCert_GenerateProducesStandardMaterial(t *testing.T) {
	repo := &mockCertRepo{}
	svc := Service{
		Clock: fakeClock{fixedTime: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
		UUID:  &fakeUUIDGenerator{fixedID: "019test-cert-id-aaaa"},
		UOW:   &testUnitOfWork{certRepo: repo},
	}

	require.NoError(t, svc.CreateCert(context.Background(), generateCommand()))
	require.Len(t, repo.certs, 1)
	cert := repo.certs[0]

	require.True(t, strings.HasPrefix(cert.PrivateKey, "-----BEGIN PRIVATE KEY-----"), "private key must be PKCS#8 PEM")
	require.True(t, strings.HasPrefix(cert.Certificate, "-----BEGIN CERTIFICATE-----"), "certificate must be PEM")

	priv, err := platformcrypto.ParsePrivateKeyPEM(cert.PrivateKey)
	require.NoError(t, err)
	rsaPriv, ok := priv.(*rsa.PrivateKey)
	require.True(t, ok)
	assert.Equal(t, 2048, rsaPriv.N.BitLen(), "declared bitSize must be honored")

	bundle, err := platformcrypto.ParseCertificatePEMBundle(cert.Certificate)
	require.NoError(t, err)
	require.Len(t, bundle, 1)
	x := bundle[0]
	assert.Equal(t, "my-cert", x.Subject.CommonName)
	assert.Equal(t, []string{"iam.example.com"}, x.DNSNames, "malformed/duplicate SANs must be filtered")
	assert.True(t, x.IsCA)
	require.NotNil(t, cert.ExpireTime)
	assert.True(t, cert.ExpireTime.Equal(x.NotAfter))
	assert.Equal(t, x.NotAfter, x.NotBefore.AddDate(2, 0, 0), "expireInYears must drive NotAfter")

	require.NoError(t, platformcrypto.AssertPrivateKeyMatchesCertificate(cert.PrivateKey, cert.Certificate))
	require.NoError(t, x.CheckSignatureFrom(x), "self-signed certificate must verify against its own key")
}

func TestCreateCert_GenerateValidation(t *testing.T) {
	repo := &mockCertRepo{}
	svc := Service{
		Clock: fakeClock{fixedTime: time.Now()},
		UUID:  &fakeUUIDGenerator{fixedID: "019test-cert-id-aaaa"},
		UOW:   &testUnitOfWork{certRepo: repo},
	}

	t.Run("ssl_type_rejected", func(t *testing.T) {
		cmd := generateCommand()
		cmd.Type = certTypeSSL
		err := svc.CreateCert(context.Background(), cmd)
		require.Error(t, err)
		appErr, ok := err.(*apperrors.Error)
		require.True(t, ok)
		assert.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
		assert.Empty(t, repo.certs)
	})

	t.Run("weak_bit_size_rejected", func(t *testing.T) {
		cmd := generateCommand()
		cmd.BitSize = 1024
		err := svc.CreateCert(context.Background(), cmd)
		require.Error(t, err)
		appErr, ok := err.(*apperrors.Error)
		require.True(t, ok)
		assert.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
		assert.Empty(t, repo.certs)
	})

	t.Run("out_of_range_expire_years_rejected", func(t *testing.T) {
		cmd := generateCommand()
		cmd.ExpireInYears = 31
		err := svc.CreateCert(context.Background(), cmd)
		require.Error(t, err)
		assert.Empty(t, repo.certs)
	})
}

func TestExportCert_ReturnsFullStoredMaterial(t *testing.T) {
	repo := &mockCertRepo{}
	svc := Service{
		Clock: fakeClock{fixedTime: time.Now()},
		UUID:  &fakeUUIDGenerator{fixedID: "019test-cert-id-aaaa"},
		UOW:   &testUnitOfWork{certRepo: repo},
	}
	require.NoError(t, svc.CreateCert(context.Background(), generateCommand()))
	stored := repo.certs[0]

	export, err := svc.ExportCert(context.Background(), "org-1", stored.ID)
	require.NoError(t, err)
	assert.Equal(t, stored.Name, export.Name)
	assert.Equal(t, stored.Certificate, export.Certificate)
	assert.Equal(t, stored.PrivateKey, export.PrivateKey)
	assert.NotEmpty(t, export.PrivateKey, "export must carry the unmasked private key")
}

func TestExportCert_RejectsEmptyOrganization(t *testing.T) {
	svc := Service{UOW: &testUnitOfWork{certRepo: &mockCertRepo{}}}
	_, err := svc.ExportCert(context.Background(), " ", "cert-1")
	require.Error(t, err)
	appErr, ok := err.(*apperrors.Error)
	require.True(t, ok)
	assert.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
}

func TestExportCert_NotFoundScopedToOrganization(t *testing.T) {
	repo := &mockCertRepo{certs: []*certdomain.Cert{{
		ID: "cert-1", OrganizationID: "org-2", Name: "other",
	}}}
	svc := Service{UOW: &testUnitOfWork{certRepo: repo}}
	_, err := svc.ExportCert(context.Background(), "org-1", "cert-1")
	require.Error(t, err, "cross-tenant export must not leak material")
	assert.Equal(t, apperrors.CodeNotFound, codeOf(t, err))
}

func codeOf(t *testing.T, err error) apperrors.Code {
	t.Helper()
	appErr, ok := err.(*apperrors.Error)
	require.True(t, ok, "err = %v (%T)", err, err)
	return appErr.Code
}

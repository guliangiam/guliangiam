package certs

// Effectiveness tests for the generate-on-save certificate path: the stored
// certificate must survive the checks a TLS peer applies and must pair with the
// stored private key, and the record must describe the material it holds.

import (
	"context"
	"crypto/x509"
	"testing"
	"time"

	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateCert_GeneratedCertificateIsTLSUsable(t *testing.T) {
	repo := &mockCertRepo{}
	svc := Service{
		Clock: fakeClock{fixedTime: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)},
		UUID:  &fakeUUIDGenerator{fixedID: "019effect-cert-id-a"},
		UOW:   &testUnitOfWork{certRepo: repo},
	}

	cmd := generateCommand()
	cmd.CryptoAlgorithm = "RS384"
	cmd.Domain = []string{"iam.example.com", "*.svc.example.com"}
	require.NoError(t, svc.CreateCert(context.Background(), cmd))
	require.Len(t, repo.certs, 1)
	stored := repo.certs[0]

	// The generation path must record the algorithm it actually signed with; a
	// blank label would leave the row unverifiable against its own material.
	require.Equal(t, "RS384", stored.CryptoAlgorithm)
	assert.Equal(t, platformcrypto.KeyFamilyRSA, platformcrypto.KeyFamilyForCertificate(stored.Certificate))

	bundle, err := platformcrypto.ParseCertificatePEMBundle(stored.Certificate)
	require.NoError(t, err)
	require.Len(t, bundle, 1)
	cert := bundle[0]

	assert.Equal(t, x509.SHA384WithRSA, cert.SignatureAlgorithm)
	assert.ElementsMatch(t, []string{"iam.example.com", "*.svc.example.com"}, cert.DNSNames,
		"a wildcard leftmost label is a valid TLS SAN and must survive filtering")
	assert.NoError(t, cert.VerifyHostname("iam.example.com"))
	assert.NoError(t, cert.VerifyHostname("edge.svc.example.com"))
	assert.Error(t, cert.VerifyHostname("svc.example.com"))
	assert.Error(t, cert.VerifyHostname("iam.example.org"))

	roots := x509.NewCertPool()
	roots.AddCert(cert)
	_, err = cert.Verify(x509.VerifyOptions{
		Roots:       roots,
		DNSName:     "edge.svc.example.com",
		CurrentTime: cert.NotBefore.Add(time.Hour),
		KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	require.NoError(t, err, "the generated certificate must verify as its own root for a TLS client")

	require.NoError(t, platformcrypto.AssertPrivateKeyMatchesCertificate(stored.PrivateKey, stored.Certificate))
	require.NotNil(t, stored.ExpireTime)
	assert.True(t, stored.ExpireTime.Equal(cert.NotAfter))
}

func TestCreateCert_GeneratedECMaterialMatchesDeclaredAlgorithm(t *testing.T) {
	repo := &mockCertRepo{}
	svc := Service{
		Clock: fakeClock{fixedTime: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)},
		UUID:  &fakeUUIDGenerator{fixedID: "019effect-cert-id-b"},
		UOW:   &testUnitOfWork{certRepo: repo},
	}

	cmd := generateCommand()
	cmd.CryptoAlgorithm = "ES256"
	cmd.BitSize = 0
	require.NoError(t, svc.CreateCert(context.Background(), cmd))
	require.Len(t, repo.certs, 1)
	stored := repo.certs[0]

	assert.Equal(t, platformcrypto.KeyFamilyECDSA, platformcrypto.KeyFamilyForCertificate(stored.Certificate))
	require.NoError(t, platformcrypto.AssertPrivateKeyMatchesCertificate(stored.PrivateKey, stored.Certificate))
	bundle, err := platformcrypto.ParseCertificatePEMBundle(stored.Certificate)
	require.NoError(t, err)
	assert.Equal(t, x509.ECDSAWithSHA256, bundle[0].SignatureAlgorithm)
	assert.Error(t, platformcrypto.AssertPrivateKeyMatchesCertificate(stored.PrivateKey, "-----BEGIN CERTIFICATE-----\nZm9v\n-----END CERTIFICATE-----"))
}

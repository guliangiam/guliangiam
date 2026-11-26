package crypto

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateKeyPairPEM_RSADefaults(t *testing.T) {
	privPEM, pubPEM, err := GenerateKeyPairPEM("RS256", 0)
	require.NoError(t, err)
	assert.Equal(t, "-----BEGIN PRIVATE KEY-----", firstPEMLine(privPEM))
	assert.Equal(t, "-----BEGIN PUBLIC KEY-----", firstPEMLine(pubPEM))

	priv, err := ParsePrivateKeyPEM(privPEM)
	require.NoError(t, err)
	rsaPriv, ok := priv.(*rsa.PrivateKey)
	require.True(t, ok, "got %T", priv)
	assert.Equal(t, 2048, rsaPriv.N.BitLen())

	pub, err := ParsePublicKeyPEM(pubPEM)
	require.NoError(t, err)
	require.NotNil(t, pub)
	require.NoError(t, AssertPrivateKeyMatchesPublicKey(privPEM, pubPEM))

	otherPriv, otherPub, err := GenerateKeyPairPEM("RSA", 2048)
	require.NoError(t, err)
	assert.Error(t, AssertPrivateKeyMatchesPublicKey(privPEM, otherPub))
	assert.Error(t, AssertPrivateKeyMatchesPublicKey(otherPriv, pubPEM))
}

func TestGenerateKeyPairPEM_Rejections(t *testing.T) {
	for _, tc := range []struct {
		name, algorithm string
		bits            int
	}{
		{"aes_is_symmetric", "AES", 0},
		{"aes256_jwe_is_symmetric", "A256GCM", 0},
		{"unknown_family", "Ed25519", 0},
		{"rsa_1024_too_weak", "RS256", 1024},
		{"rsa_512_too_weak", "RSA", 512},
		{"rsa_non_standard", "RS256", 2500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := GenerateKeyPairPEM(tc.algorithm, tc.bits)
			require.Error(t, err)
		})
	}
}

func TestGenerateKeyPairPEM_SignVerifyRoundTrip(t *testing.T) {
	msg := []byte("guliangiam security effectiveness probe")
	digest := sha256.Sum256(msg)

	t.Run("RS256", func(t *testing.T) {
		privPEM, pubPEM, err := GenerateKeyPairPEM("RS256", 2048)
		require.NoError(t, err)
		priv := mustParseRSA(t, privPEM)
		sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
		require.NoError(t, err)
		pub := mustParseRSAPub(t, pubPEM)
		require.NoError(t, rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig))
	})

	t.Run("PS256", func(t *testing.T) {
		privPEM, pubPEM, err := GenerateKeyPairPEM("PS256", 2048)
		require.NoError(t, err)
		priv := mustParseRSA(t, privPEM)
		pss := &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}
		sig, err := rsa.SignPSS(rand.Reader, priv, crypto.SHA256, digest[:], pss)
		require.NoError(t, err)
		pub := mustParseRSAPub(t, pubPEM)
		require.NoError(t, rsa.VerifyPSS(pub, crypto.SHA256, digest[:], sig, pss))
	})

	t.Run("ES256", func(t *testing.T) {
		privPEM, pubPEM, err := GenerateKeyPairPEM("ES256", 0)
		require.NoError(t, err)
		priv, ok := mustParsePriv(t, privPEM).(*ecdsa.PrivateKey)
		require.True(t, ok)
		sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
		require.NoError(t, err)
		pub, ok := mustParsePub(t, pubPEM).(*ecdsa.PublicKey)
		require.True(t, ok)
		require.True(t, ecdsa.VerifyASN1(pub, digest[:], sig))
	})
}

func TestParsePrivateKeyPEM_LegacyFormats(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	pkcs1 := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(rsaKey)}))
	_, err = ParsePrivateKeyPEM(pkcs1)
	require.NoError(t, err)

	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	sec1, err := x509.MarshalECPrivateKey(ecKey)
	require.NoError(t, err)
	_, err = ParsePrivateKeyPEM(string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: sec1})))
	require.NoError(t, err)

	_, err = ParsePrivateKeyPEM("-----BEGIN PUBLIC KEY-----\nZm9v\n-----END PUBLIC KEY-----")
	require.Error(t, err)
}

func TestGenerateSelfSignedCertificatePEM(t *testing.T) {
	privPEM, pubPEM, err := GenerateKeyPairPEM("RS256", 2048)
	require.NoError(t, err)

	notBefore := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	certPEM, notAfter, err := GenerateSelfSignedCertificatePEM(SelfSignedCertSpec{
		PrivateKeyPEM: privPEM,
		CommonName:    "iam.test.local",
		DNSNames:      []string{"iam.test.local", "api.test.local"},
		ValidYears:    2,
		NotBefore:     notBefore,
	})
	require.NoError(t, err)
	require.Equal(t, notBefore.AddDate(2, 0, 0), notAfter)

	block, _ := pem.Decode([]byte(certPEM))
	require.NotNil(t, block)
	require.Equal(t, "CERTIFICATE", block.Type)
	cert, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)

	assert.Equal(t, "iam.test.local", cert.Subject.CommonName)
	assert.Equal(t, []string{"iam.test.local", "api.test.local"}, cert.DNSNames)
	assert.True(t, cert.IsCA)
	assert.True(t, cert.BasicConstraintsValid)
	assert.NotEqual(t, 0, cert.KeyUsage&x509.KeyUsageCertSign)
	assert.Contains(t, cert.ExtKeyUsage, x509.ExtKeyUsageServerAuth)
	assert.Contains(t, cert.ExtKeyUsage, x509.ExtKeyUsageClientAuth)
	assert.Equal(t, x509.SHA256WithRSA, cert.SignatureAlgorithm)
	assert.NotZero(t, cert.SerialNumber.Sign())

	// Self-signature verifies against the certificate's own public key.
	require.NoError(t, cert.CheckSignatureFrom(cert))

	// Chain-of-one verification against itself as root succeeds.
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	_, err = cert.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: notBefore.Add(24 * time.Hour), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
	require.NoError(t, err)

	require.NoError(t, AssertPrivateKeyMatchesCertificate(privPEM, certPEM))
	otherPriv, _, err := GenerateKeyPairPEM("RS256", 2048)
	require.NoError(t, err)
	assert.Error(t, AssertPrivateKeyMatchesCertificate(otherPriv, certPEM))

	// The public PEM describes the same key the certificate is bound to.
	pub, err := ParsePublicKeyPEM(pubPEM)
	require.NoError(t, err)
	rsaPub, ok := pub.(*rsa.PublicKey)
	require.True(t, ok)
	certRSA, ok := cert.PublicKey.(*rsa.PublicKey)
	require.True(t, ok)
	assert.True(t, rsaPub.N.Cmp(certRSA.N) == 0)
}

func TestGenerateSelfSignedCertificatePEM_BadInput(t *testing.T) {
	_, _, err := GenerateSelfSignedCertificatePEM(SelfSignedCertSpec{PrivateKeyPEM: "not-pem"})
	require.Error(t, err)

	_, pubPEM, err := GenerateKeyPairPEM("RS256", 2048)
	require.NoError(t, err)
	_, _, err = GenerateSelfSignedCertificatePEM(SelfSignedCertSpec{PrivateKeyPEM: pubPEM})
	require.Error(t, err, "a public key PEM must not be accepted as a signer")
}

func firstPEMLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func mustParsePriv(t *testing.T, pemData string) crypto.PrivateKey {
	t.Helper()
	k, err := ParsePrivateKeyPEM(pemData)
	require.NoError(t, err)
	return k
}

func mustParsePub(t *testing.T, pemData string) crypto.PublicKey {
	t.Helper()
	k, err := ParsePublicKeyPEM(pemData)
	require.NoError(t, err)
	return k
}

func mustParseRSA(t *testing.T, pemData string) *rsa.PrivateKey {
	t.Helper()
	k, ok := mustParsePriv(t, pemData).(*rsa.PrivateKey)
	require.True(t, ok)
	return k
}

func mustParseRSAPub(t *testing.T, pemData string) *rsa.PublicKey {
	t.Helper()
	k, ok := mustParsePub(t, pemData).(*rsa.PublicKey)
	require.True(t, ok)
	return k
}

func TestKeyFamilyForAlgorithm(t *testing.T) {
	cases := []struct {
		algorithm string
		want      string
	}{
		{"RSA", KeyFamilyRSA},
		{"rsa", KeyFamilyRSA},
		{" RS256 ", KeyFamilyRSA},
		{"PS512", KeyFamilyRSA},
		{"ECDSA", KeyFamilyECDSA},
		{"ES384", KeyFamilyECDSA},
		{"AES", ""},
		{"HS256", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := KeyFamilyForAlgorithm(tc.algorithm); got != tc.want {
			t.Errorf("KeyFamilyForAlgorithm(%q) = %q, want %q", tc.algorithm, got, tc.want)
		}
	}
}

func TestKeyFamilyForMaterial(t *testing.T) {
	rsaPriv, rsaPub, err := GenerateKeyPairPEM("RS256", 0)
	require.NoError(t, err)
	ecPriv, ecPub, err := GenerateKeyPairPEM("ES256", 0)
	require.NoError(t, err)

	cases := []struct {
		name       string
		publicPEM  string
		privatePEM string
		want       string
	}{
		{"public key decides", rsaPub, "", KeyFamilyRSA},
		{"private key fallback", "", ecPriv, KeyFamilyECDSA},
		{"public wins over private", ecPub, rsaPriv, KeyFamilyECDSA},
		{"empty material", "", "", ""},
		{"unparsable material", "not a pem block", "also not a pem", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, KeyFamilyForMaterial(tc.publicPEM, tc.privatePEM))
		})
	}
}

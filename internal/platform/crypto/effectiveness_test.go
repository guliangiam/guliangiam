package crypto

// Security-effectiveness battery for the material the certs/keys modules
// generate on save. These tests deliberately consume the output the way a
// third party would — only the exported PEM strings — so a record that stores
// parsable-looking but unusable material cannot pass.

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func digestForAlgorithm(t *testing.T, algorithm string, msg []byte) []byte {
	t.Helper()
	switch algorithm {
	case "RS384", "PS384", "ES384":
		sum := sha512.Sum384(msg)
		return sum[:]
	case "RS512", "PS512", "ES512":
		sum := sha512.Sum512(msg)
		return sum[:]
	case "RS256", "PS256", "ES256", "RSA", "ECDSA":
		sum := sha256.Sum256(msg)
		return sum[:]
	}
	t.Fatalf("algorithm %q is outside the signing vocabulary", algorithm)
	return nil
}

func hashForAlgorithm(algorithm string) crypto.Hash {
	switch algorithm {
	case "RS384", "PS384", "ES384":
		return crypto.SHA384
	case "RS512", "PS512", "ES512":
		return crypto.SHA512
	default:
		return crypto.SHA256
	}
}

// TestEffectiveness_SigningVocabularyRoundTrip signs with the generated private
// PEM and verifies with the generated public PEM for every accepted algorithm
// name, then proves a changed message no longer verifies.
func TestEffectiveness_SigningVocabularyRoundTrip(t *testing.T) {
	msg := []byte(`{"sub":"iam-effectiveness","aud":"saml-sp"}`)

	for _, algorithm := range SigningAlgorithmVocabulary {
		t.Run(algorithm, func(t *testing.T) {
			privPEM, pubPEM, err := GenerateKeyPairPEM(algorithm, 0)
			require.NoError(t, err)
			require.Equal(t, KeyFamilyForAlgorithm(algorithm), KeyFamilyForMaterial(pubPEM, privPEM),
				"generated material must belong to the family the algorithm name declares")

			digest := digestForAlgorithm(t, algorithm, msg)
			other := digestForAlgorithm(t, algorithm, append(bytes.Clone(msg), '!'))

			switch KeyFamilyForAlgorithm(algorithm) {
			case KeyFamilyRSA:
				priv := mustParseRSA(t, privPEM)
				pub := mustParseRSAPub(t, pubPEM)
				if strings.HasPrefix(algorithm, "PS") {
					pss := &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: hashForAlgorithm(algorithm)}
					sig, err := rsa.SignPSS(rand.Reader, priv, hashForAlgorithm(algorithm), digest, pss)
					require.NoError(t, err)
					require.NoError(t, rsa.VerifyPSS(pub, hashForAlgorithm(algorithm), digest, sig, pss))
					assert.Error(t, rsa.VerifyPSS(pub, hashForAlgorithm(algorithm), other, sig, pss),
						"signature must not verify for a modified payload")
					return
				}
				sig, err := rsa.SignPKCS1v15(rand.Reader, priv, hashForAlgorithm(algorithm), digest)
				require.NoError(t, err)
				require.NoError(t, rsa.VerifyPKCS1v15(pub, hashForAlgorithm(algorithm), digest, sig))
				assert.Error(t, rsa.VerifyPKCS1v15(pub, hashForAlgorithm(algorithm), other, sig),
					"signature must not verify for a modified payload")
			case KeyFamilyECDSA:
				priv, ok := mustParsePriv(t, privPEM).(*ecdsa.PrivateKey)
				require.True(t, ok)
				pub, ok := mustParsePub(t, pubPEM).(*ecdsa.PublicKey)
				require.True(t, ok)
				sig, err := ecdsa.SignASN1(rand.Reader, priv, digest)
				require.NoError(t, err)
				require.True(t, ecdsa.VerifyASN1(pub, digest, sig))
				assert.False(t, ecdsa.VerifyASN1(pub, other, sig),
					"signature must not verify for a modified payload")
			default:
				t.Fatalf("algorithm %q has no key family", algorithm)
			}
		})
	}
}

// TestEffectiveness_JWSPublicationVerifiesSignature mirrors how the application
// JWKS endpoint projects a stored RSA key: base64url(modulus) plus the exponent.
// A relying party that reconstructs the key from those members must be able to
// verify what the private key signed — otherwise the published document is
// decoration.
func TestEffectiveness_JWSPublicationVerifiesSignature(t *testing.T) {
	privPEM, pubPEM, err := GenerateKeyPairPEM("RS256", 2048)
	require.NoError(t, err)

	pub := mustParseRSAPub(t, pubPEM)
	n := base64.RawURLEncoding.EncodeToString(pub.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes())

	decodedN, err := base64.RawURLEncoding.DecodeString(n)
	require.NoError(t, err)
	decodedE, err := base64.RawURLEncoding.DecodeString(e)
	require.NoError(t, err)
	reconstructed := &rsa.PublicKey{N: new(big.Int).SetBytes(decodedN), E: int(new(big.Int).SetBytes(decodedE).Int64())}

	payload := []byte("header.payload")
	digest := sha256.Sum256(payload)
	sig, err := rsa.SignPKCS1v15(rand.Reader, mustParseRSA(t, privPEM), crypto.SHA256, digest[:])
	require.NoError(t, err)
	require.NoError(t, rsa.VerifyPKCS1v15(reconstructed, crypto.SHA256, digest[:], sig))

	// A foreign JWKS entry must not verify the signature.
	_, foreignPubPEM, err := GenerateKeyPairPEM("RS256", 2048)
	require.NoError(t, err)
	foreign := mustParseRSAPub(t, foreignPubPEM)
	assert.Error(t, rsa.VerifyPKCS1v15(foreign, crypto.SHA256, digest[:], sig))
}

// TestEffectiveness_ExportedPublicKeyEncryptsForThirdParty proves the public PEM
// is usable as an encryption key by a peer that never sees the private PEM.
func TestEffectiveness_ExportedPublicKeyEncryptsForThirdParty(t *testing.T) {
	privPEM, pubPEM, err := GenerateKeyPairPEM("RS256", 2048)
	require.NoError(t, err)
	secret := []byte("session-key-material-32-bytes-long")

	label := []byte("guliangiam.keywrap")
	ciphertext, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, mustParseRSAPub(t, pubPEM), secret, label)
	require.NoError(t, err)

	plaintext, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, mustParseRSA(t, privPEM), ciphertext, label)
	require.NoError(t, err)
	assert.Equal(t, secret, plaintext)

	otherPrivPEM, _, err := GenerateKeyPairPEM("RS256", 2048)
	require.NoError(t, err)
	_, err = rsa.DecryptOAEP(sha256.New(), rand.Reader, mustParseRSA(t, otherPrivPEM), ciphertext, label)
	assert.Error(t, err, "a different private key must not unwrap the ciphertext")
}

// TestEffectiveness_CertificatePassesHostnameAndChainChecks drives the standard
// verification path a TLS peer or an openssl client-trust store would take,
// including the wildcard leftmost label the generator now accepts.
func TestEffectiveness_CertificatePassesHostnameAndChainChecks(t *testing.T) {
	privPEM, _, err := GenerateKeyPairPEM("RS256", 2048)
	require.NoError(t, err)

	notBefore := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	certPEM, notAfter, err := GenerateSelfSignedCertificatePEM(SelfSignedCertSpec{
		PrivateKeyPEM: privPEM,
		CommonName:    "iam.example.com",
		DNSNames:      []string{"iam.example.com", "*.svc.example.com"},
		Algorithm:     "RS384",
		ValidYears:    1,
		NotBefore:     notBefore,
	})
	require.NoError(t, err)

	bundle, err := ParseCertificatePEMBundle(certPEM)
	require.NoError(t, err)
	require.Len(t, bundle, 1)
	cert := bundle[0]
	require.Equal(t, notBefore.AddDate(1, 0, 0), notAfter)
	require.Equal(t, x509.SHA384WithRSA, cert.SignatureAlgorithm,
		"the declared algorithm must reach the certificate, not just the record")

	assert.NoError(t, cert.VerifyHostname("iam.example.com"))
	assert.NoError(t, cert.VerifyHostname("svc-a.svc.example.com"))
	// RFC 6125 / RFC 2818 shape: a wildcard label never matches the apex it was
	// written under, and never spans a dot.
	assert.Error(t, cert.VerifyHostname("svc.example.com"))
	assert.Error(t, cert.VerifyHostname("iam.other.com"))

	roots := x509.NewCertPool()
	roots.AddCert(cert)
	verified, err := cert.Verify(x509.VerifyOptions{
		Roots:       roots,
		DNSName:     "svc-a.svc.example.com",
		CurrentTime: notBefore.Add(24 * time.Hour),
		KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	require.NoError(t, err)
	require.Len(t, verified, 1)

	_, err = cert.Verify(x509.VerifyOptions{
		Roots:       roots,
		DNSName:     "iam.other.com",
		CurrentTime: notBefore.Add(24 * time.Hour),
		KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	assert.Error(t, err, "a hostname outside the SAN set must not verify")

	_, err = cert.Verify(x509.VerifyOptions{
		Roots:       roots,
		CurrentTime: notAfter.Add(time.Minute),
		KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})
	assert.Error(t, err, "an expired certificate must not verify")

	require.NoError(t, AssertPrivateKeyMatchesCertificate(privPEM, certPEM))
}

// TestEffectiveness_CertificateSignatureAlgorithmMapping pins the hash family a
// generated certificate carries for every accepted algorithm name.
func TestEffectiveness_CertificateSignatureAlgorithmMapping(t *testing.T) {
	rsaPriv, _, err := GenerateKeyPairPEM("RSA", 2048)
	require.NoError(t, err)
	ecPriv, _, err := GenerateKeyPairPEM("ES256", 0)
	require.NoError(t, err)
	ec384Priv, _, err := GenerateKeyPairPEM("ES384", 0)
	require.NoError(t, err)
	ec512Priv, _, err := GenerateKeyPairPEM("ES512", 0)
	require.NoError(t, err)

	cases := []struct {
		algorithm string
		private   string
		want      x509.SignatureAlgorithm
	}{
		{"RS256", rsaPriv, x509.SHA256WithRSA},
		{"RS384", rsaPriv, x509.SHA384WithRSA},
		{"RS512", rsaPriv, x509.SHA512WithRSA},
		{"PS256", rsaPriv, x509.SHA256WithRSAPSS},
		{"PS384", rsaPriv, x509.SHA384WithRSAPSS},
		{"PS512", rsaPriv, x509.SHA512WithRSAPSS},
		{"RSA", rsaPriv, x509.SHA256WithRSA},
		{"ES256", ecPriv, x509.ECDSAWithSHA256},
		{"ES384", ec384Priv, x509.ECDSAWithSHA384},
		{"ES512", ec512Priv, x509.ECDSAWithSHA512},
		{"ECDSA", ecPriv, x509.ECDSAWithSHA256},
	}
	for _, tc := range cases {
		t.Run(tc.algorithm, func(t *testing.T) {
			certPEM, _, err := GenerateSelfSignedCertificatePEM(SelfSignedCertSpec{
				PrivateKeyPEM: tc.private,
				CommonName:    "map.test.local",
				Algorithm:     tc.algorithm,
			})
			require.NoError(t, err)
			bundle, err := ParseCertificatePEMBundle(certPEM)
			require.NoError(t, err)
			assert.Equal(t, tc.want, bundle[0].SignatureAlgorithm)
			require.NoError(t, bundle[0].CheckSignatureFrom(bundle[0]))
		})
	}
}

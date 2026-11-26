// Server-side key pair and self-signed X.509 generation.
//
// These helpers back the certs/keys "generate on save" flows. Output formats
// follow industry defaults so exported files load in OpenSSL, curl, browsers
// and downstream JWKS consumers: private keys are PKCS#8 PEM ("PRIVATE KEY"),
// public keys are PKIX PEM ("PUBLIC KEY"), certificates are X.509 v3 PEM.
package crypto

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"strconv"
	"strings"
	"time"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// ValidRSABitSizes is the closed set accepted for generated RSA keys.
// 1024-bit RSA is rejected by current standards baselines (NIST SP 800-131A
// disallows it for signing), so it is deliberately absent.
var ValidRSABitSizes = []int{2048, 3072, 4096}

const defaultRSABitSize = 2048

// KeyFamilies and SigningAlgorithmVocabulary are the accepted identifiers for
// asymmetric signing key records: family names plus the JWA names that pin a
// hash. The generator, the keys-module algorithm check and the front-end option
// list all read this vocabulary, so a name outside it can only reach the system
// through a direct API write.
const (
	KeyFamilyRSA   = "RSA"
	KeyFamilyECDSA = "ECDSA"
)

var SigningAlgorithmVocabulary = []string{
	"RSA", "ECDSA",
	"RS256", "RS384", "RS512",
	"PS256", "PS384", "PS512",
	"ES256", "ES384", "ES512",
}

// KeyFamilyForAlgorithm maps an accepted identifier to the key family it names;
// "" means the identifier is outside the vocabulary (symmetric names such as
// AES included).
func KeyFamilyForAlgorithm(algorithm string) string {
	upper := strings.ToUpper(strings.TrimSpace(algorithm))
	switch {
	case upper == KeyFamilyRSA, strings.HasPrefix(upper, "RS"), strings.HasPrefix(upper, "PS"):
		return KeyFamilyRSA
	case upper == KeyFamilyECDSA, strings.HasPrefix(upper, "ES"):
		return KeyFamilyECDSA
	default:
		return ""
	}
}

// KeyFamilyForMaterial reports the family of the supplied PEM material,
// preferring the public key and falling back to the private key. It returns ""
// when no material is present or nothing parses, so callers can leave malformed
// input to the parsers instead of masking it with a family mismatch.
func KeyFamilyForMaterial(publicKeyPEM, privateKeyPEM string) string {
	if pemStr := strings.TrimSpace(publicKeyPEM); pemStr != "" {
		if pub, err := ParsePublicKeyPEM(pemStr); err == nil {
			if family := familyOf(pub); family != "" {
				return family
			}
		}
	}
	if pemStr := strings.TrimSpace(privateKeyPEM); pemStr != "" {
		if priv, err := ParsePrivateKeyPEM(pemStr); err == nil {
			if family := familyOf(priv); family != "" {
				return family
			}
		}
	}
	return ""
}

// KeyFamilyForCertificate reports the family of a certificate's public key; "" when the
// PEM holds nothing parsable, so callers leave malformed input to the parser.
func KeyFamilyForCertificate(certificatePEM string) string {
	bundle, err := ParseCertificatePEMBundle(certificatePEM)
	if err != nil || len(bundle) == 0 {
		return ""
	}
	return familyOf(bundle[0].PublicKey)
}

func familyOf(key any) string {
	switch key.(type) {
	case *rsa.PrivateKey, *rsa.PublicKey:
		return KeyFamilyRSA
	case *ecdsa.PrivateKey, *ecdsa.PublicKey:
		return KeyFamilyECDSA
	default:
		return ""
	}
}

// GenerateKeyPairPEM generates a key pair for the given algorithm identifier.
// Accepted identifiers are JWA names (RS256/RS384/RS512, PS256/PS384/PS512,
// ES256/ES384/ES512) and family names (RSA, ECDSA); anything else — including
// symmetric families such as AES — is rejected because there is no signing
// key-pair semantics to generate. bitSize only applies to RSA (0 selects
// 2048); ECDSA curves are derived from the identifier (ES* → matching curve,
// ECDSA → P-256). Returns the PKCS#8 private PEM and the PKIX public PEM.
func GenerateKeyPairPEM(algorithm string, bitSize int) (privPEM, pubPEM string, err error) {
	priv, pub, err := generateKeyPair(algorithm, bitSize)
	if err != nil {
		return "", "", err
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return "", "", apperrors.WrapInternal(err, "marshal generated private key")
	}
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", "", apperrors.WrapInternal(err, "marshal generated public key")
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})),
		nil
}

func generateKeyPair(algorithm string, bitSize int) (crypto.PrivateKey, crypto.PublicKey, error) {
	upper := strings.ToUpper(strings.TrimSpace(algorithm))
	switch {
	case upper == KeyFamilyRSA, strings.HasPrefix(upper, "RS"), strings.HasPrefix(upper, "PS"):
		bits := bitSize
		if bits == 0 {
			bits = defaultRSABitSize
		}
		if !isValidRSABitSize(bits) {
			return nil, nil, apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid bitSize for RSA key generation", map[string]any{"field": "bitSize", "value": bits, "allowed": append([]int(nil), ValidRSABitSizes...)})
		}
		key, err := rsa.GenerateKey(rand.Reader, bits)
		if err != nil {
			return nil, nil, apperrors.WrapInternal(err, "generate RSA key pair")
		}
		return key, &key.PublicKey, nil
	case upper == KeyFamilyECDSA, strings.HasPrefix(upper, "ES"):
		curve, err := curveForAlgorithm(upper)
		if err != nil {
			return nil, nil, err
		}
		key, err := ecdsa.GenerateKey(curve, rand.Reader)
		if err != nil {
			return nil, nil, apperrors.WrapInternal(err, "generate ECDSA key pair")
		}
		return key, &key.PublicKey, nil
	default:
		return nil, nil, apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "algorithm does not name an asymmetric key family", map[string]any{"field": "algorithm", "value": algorithm, "allowed": append([]string(nil), SigningAlgorithmVocabulary...)})
	}
}

func isValidRSABitSize(bits int) bool {
	for _, valid := range ValidRSABitSizes {
		if bits == valid {
			return true
		}
	}
	return false
}

func curveForAlgorithm(upper string) (elliptic.Curve, error) {
	switch upper {
	case "ECDSA", "ES256":
		return elliptic.P256(), nil
	case "ES384":
		return elliptic.P384(), nil
	case "ES512":
		return elliptic.P521(), nil
	default:
		return nil, apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "unsupported ECDSA algorithm", map[string]any{"field": "algorithm", "value": upper})
	}
}

// SelfSignedCertSpec describes a self-signed X.509 v3 certificate.
type SelfSignedCertSpec struct {
	PrivateKeyPEM string
	CommonName    string
	DNSNames      []string
	Algorithm     string // JWA name used to pick the hash (RS256 → SHA-256); "" derives from the key.
	ValidYears    int    // 0 selects 1.
	NotBefore     time.Time
}

// GenerateSelfSignedCertificatePEM creates a self-signed X.509 v3 certificate
// for the given private key. The certificate is marked as its own CA
// (BasicConstraints IsCA, KeyUsage CertSign) which is the standard shape for
// self-signed roots/identity certificates, with ServerAuth/ClientAuth EKUs so
// the file is directly usable by TLS peers that accept self-signed material.
// It also returns the certificate NotAfter.
func GenerateSelfSignedCertificatePEM(spec SelfSignedCertSpec) (string, time.Time, error) {
	priv, err := ParsePrivateKeyPEM(spec.PrivateKeyPEM)
	if err != nil {
		return "", time.Time{}, err
	}
	signer, ok := priv.(crypto.Signer)
	if !ok {
		return "", time.Time{}, apperrors.NewInvalidArgument("private key is not usable for certificate signing")
	}
	notBefore := spec.NotBefore
	if notBefore.IsZero() {
		notBefore = time.Now().UTC()
	}
	years := spec.ValidYears
	if years <= 0 {
		years = 1
	}
	notAfter := notBefore.AddDate(years, 0, 0)
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", time.Time{}, apperrors.WrapInternal(err, "generate certificate serial number")
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: spec.CommonName},
		DNSNames:              spec.DNSNames,
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	if alg := signatureAlgorithmFor(spec.Algorithm, signer.Public()); alg != 0 {
		template.SignatureAlgorithm = alg
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, signer.Public(), signer)
	if err != nil {
		return "", time.Time{}, apperrors.WrapInvalidArgumentf(err, "create self-signed certificate")
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), notAfter, nil
}

func signatureAlgorithmFor(algorithm string, pub crypto.PublicKey) x509.SignatureAlgorithm {
	upper := strings.ToUpper(strings.TrimSpace(algorithm))
	_, sizeErr := hashSizeFromJWA(upper)
	if sizeErr == nil {
		family := upper[:2]
		switch pub.(type) {
		case *rsa.PrivateKey, *rsa.PublicKey:
			switch {
			case family == "PS":
				return rsaPSSAlgorithm(upper)
			case strings.HasPrefix(upper, "RS"):
				return rsaPKCS1Algorithm(upper)
			}
		case *ecdsa.PrivateKey, *ecdsa.PublicKey:
			if strings.HasPrefix(upper, "ES") {
				return ecdsaAlgorithm(upper)
			}
		}
	}
	switch key := pub.(type) {
	case *rsa.PublicKey:
		_ = key
		return x509.SHA256WithRSA
	case *ecdsa.PublicKey:
		switch key.Curve {
		case elliptic.P384():
			return x509.ECDSAWithSHA384
		case elliptic.P521():
			return x509.ECDSAWithSHA512
		default:
			return x509.ECDSAWithSHA256
		}
	}
	return 0
}

func hashSizeFromJWA(name string) (int, error) {
	if len(name) != 5 {
		return 0, apperrors.NewInvalidArgument("invalid JWA algorithm name")
	}
	switch name[:2] {
	case "RS", "ES", "PS":
	default:
		return 0, apperrors.NewInvalidArgument("invalid JWA algorithm family")
	}
	bits, err := strconv.Atoi(name[2:])
	if err != nil {
		return 0, apperrors.NewInvalidArgument("invalid JWA hash size")
	}
	switch bits {
	case 256, 384, 512:
		return bits, nil
	}
	return 0, apperrors.NewInvalidArgument("unsupported JWA hash size")
}

func rsaPKCS1Algorithm(name string) x509.SignatureAlgorithm {
	switch name {
	case "RS384":
		return x509.SHA384WithRSA
	case "RS512":
		return x509.SHA512WithRSA
	default:
		return x509.SHA256WithRSA
	}
}

func rsaPSSAlgorithm(name string) x509.SignatureAlgorithm {
	switch name {
	case "PS384":
		return x509.SHA384WithRSAPSS
	case "PS512":
		return x509.SHA512WithRSAPSS
	default:
		return x509.SHA256WithRSAPSS
	}
}

func ecdsaAlgorithm(name string) x509.SignatureAlgorithm {
	switch name {
	case "ES384":
		return x509.ECDSAWithSHA384
	case "ES512":
		return x509.ECDSAWithSHA512
	default:
		return x509.ECDSAWithSHA256
	}
}

// ParsePrivateKeyPEM parses a PEM-encoded private key in PKCS#8 ("PRIVATE
// KEY"), PKCS#1 ("RSA PRIVATE KEY") or SEC1 ("EC PRIVATE KEY") shape.
func ParsePrivateKeyPEM(pemData string) (crypto.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemData))
	if block == nil {
		return nil, apperrors.NewInvalidArgument("private key is not valid PEM")
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	return nil, apperrors.NewInvalidArgument("PEM block is not a supported private key encoding")
}

// ParsePublicKeyPEM parses a PEM-encoded public key in PKIX ("PUBLIC KEY")
// or PKCS#1 ("RSA PUBLIC KEY") shape.
func ParsePublicKeyPEM(pemData string) (crypto.PublicKey, error) {
	block, _ := pem.Decode([]byte(pemData))
	if block == nil {
		return nil, apperrors.NewInvalidArgument("public key is not valid PEM")
	}
	if key, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		return key, nil
	}
	if key, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return key, nil
	}
	return nil, apperrors.NewInvalidArgument("PEM block is not a supported public key encoding")
}

// AssertPrivateKeyMatchesPublicKey verifies that a private key and a public
// key PEM belong to the same pair.
func AssertPrivateKeyMatchesPublicKey(privateKeyPEM, publicKeyPEM string) error {
	priv, err := ParsePrivateKeyPEM(privateKeyPEM)
	if err != nil {
		return err
	}
	pub, err := ParsePublicKeyPEM(publicKeyPEM)
	if err != nil {
		return err
	}
	return assertKeyPairMatches(priv, pub)
}

// AssertPrivateKeyMatchesCertificate verifies that the private key belongs to
// the leaf certificate's public key (RSA: modulus+exponent; EC: curve+point).
func AssertPrivateKeyMatchesCertificate(privateKeyPEM, certificatePEM string) error {
	priv, err := ParsePrivateKeyPEM(privateKeyPEM)
	if err != nil {
		return err
	}
	bundle, err := ParseCertificatePEMBundle(certificatePEM)
	if err != nil {
		return err
	}
	return assertKeyPairMatches(priv, bundle[0].PublicKey)
}

func assertKeyPairMatches(priv crypto.PrivateKey, pub crypto.PublicKey) error {
	switch p := priv.(type) {
	case *rsa.PrivateKey:
		q, ok := pub.(*rsa.PublicKey)
		if !ok || p.N.Cmp(q.N) != 0 || p.E != q.E {
			return apperrors.NewInvalidArgument("private key does not match certificate public key")
		}
		return nil
	case *ecdsa.PrivateKey:
		q, ok := pub.(*ecdsa.PublicKey)
		if !ok || p.Curve != q.Curve ||
			p.PublicKey.X.Cmp(q.X) != 0 || p.PublicKey.Y.Cmp(q.Y) != 0 {
			return apperrors.NewInvalidArgument("private key does not match certificate public key")
		}
		return nil
	}
	return apperrors.NewInvalidArgument("unsupported key type for pair validation")
}

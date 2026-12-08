package certs

import (
	"regexp"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/certs"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
)

var dnsNamePattern = regexp.MustCompile(`^(\*\.)?[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*$`)

// generateCertMaterial fills the cert with a freshly generated key pair and a
// self-signed X.509 v3 PEM honoring the declared CryptoAlgorithm, BitSize and
// ExpireInYears. It runs inside the create use case before persistence, so the
// stored material always satisfies the standard PEM formats the export and
// JWKS consumers expect.
func (s Service) generateCertMaterial(cert *domain.Cert) error {
	algorithm := cert.CryptoAlgorithm
	if algorithm == "" {
		algorithm = "RS256"
	}
	// Persist the name the material was actually generated under, otherwise the
	// record advertises an empty algorithm while carrying RS256 keys.
	cert.CryptoAlgorithm = algorithm
	if cert.BitSize == 0 && platformcrypto.KeyFamilyForAlgorithm(algorithm) == platformcrypto.KeyFamilyRSA {
		cert.BitSize = 2048
	}
	years := cert.ExpireInYears
	if years <= 0 {
		years = 1
	}
	privPEM, _, err := platformcrypto.GenerateKeyPairPEM(algorithm, cert.BitSize)
	if err != nil {
		return err
	}
	notBefore := s.Clock.Now().UTC()
	certPEM, notAfter, err := platformcrypto.GenerateSelfSignedCertificatePEM(platformcrypto.SelfSignedCertSpec{
		PrivateKeyPEM: privPEM,
		CommonName:    strings.TrimSpace(cert.Name),
		DNSNames:      dnsNames(cert.Domain),
		Algorithm:     algorithm,
		ValidYears:    years,
		NotBefore:     notBefore,
	})
	if err != nil {
		return err
	}
	cert.PrivateKey = privPEM
	cert.Certificate = certPEM
	expire := notAfter
	cert.ExpireTime = &expire
	cert.UpdatedAt = notBefore
	return nil
}

// dnsNames keeps only syntactically valid hostnames (a wildcard leftmost label
// included, the standard shape for a TLS certificate): x509.CreateCertificate
// rejects an entire template over one malformed SAN entry, and the cert `domain`
// column may carry free-form labels.
func dnsNames(entries []string) []string {
	seen := make(map[string]struct{}, len(entries))
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		name := strings.TrimSpace(e)
		if name == "" || !dnsNamePattern.MatchString(name) {
			continue
		}
		key := strings.ToLower(name)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	return out
}

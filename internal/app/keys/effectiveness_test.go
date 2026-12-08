package keys

// Effectiveness tests for the generate-on-save path: the material a saved
// record carries must actually sign, verify and decrypt, so the module cannot
// pass by storing PEM-shaped strings.

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"math/big"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appuowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	domain "github.com/guliangiam/guliangiam/internal/domain/keys"
	repoMock "github.com/guliangiam/guliangiam/internal/domain/keys/mock"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func createKeyCapturing(t *testing.T, cmd CreateKeyCommand) *domain.Key {
	t.Helper()
	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	mockUOW := appuowmock.NewAuditUnitOfWork(ctrl)
	mockRepo := repoMock.NewMockRepository(ctrl)
	mockUOW.EXPECT().Keys().Return(mockRepo).AnyTimes()
	mockUOW.EXPECT().WithinTransaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
			return fn(ctx, mockUOW)
		},
	)

	var stored *domain.Key
	mockRepo.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, k *domain.Key) error {
			stored = k
			return nil
		},
	)

	svc := Service{
		Clock: fakeClock{fixedTime: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)},
		UUID:  fakeUUIDGenerator{fixedID: "k-effect"},
		UOW:   mockUOW,
	}
	require.NoError(t, svc.CreateKey(context.Background(), cmd))
	require.NotNil(t, stored, "the record must reach the repository")
	return stored
}

// TestCreateKey_GeneratedRSAMaterialSignsAndVerifies drives the exact flow the
// front-end triggers when 自动生成 is ticked: only algorithm + bitSize are sent,
// the server produces the pair, and the stored private key must verify under the
// stored public key.
func TestCreateKey_GeneratedRSAMaterialSignsAndVerifies(t *testing.T) {
	k := createKeyCapturing(t, CreateKeyCommand{
		OrganizationID: keyTestOrgID, Name: "app-signing-effectiveness", KeyType: "Application",
		Algorithm: "RS256", BitSize: 2048, Generate: true,
	})

	require.True(t, bytes.HasPrefix([]byte(k.PublicKey), []byte("-----BEGIN PUBLIC KEY-----")),
		"public key must be PKIX PEM for JWKS and third-party consumers")
	require.True(t, bytes.HasPrefix([]byte(k.PrivateKey), []byte("-----BEGIN PRIVATE KEY-----")),
		"private key must be PKCS#8 PEM")
	assert.Equal(t, "RS256", k.Algorithm)

	priv := k.PrivateKey
	pub, err := platformcrypto.ParsePublicKeyPEM(k.PublicKey)
	require.NoError(t, err)

	payload := []byte("eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJpYW0ifQ")
	digest := sha256.Sum256(payload)
	sig, err := rsa.SignPKCS1v15(rand.Reader, mustRSA(t, priv), crypto.SHA256, digest[:])
	require.NoError(t, err)

	rsaPub, ok := pub.(*rsa.PublicKey)
	require.True(t, ok)
	require.NoError(t, rsa.VerifyPKCS1v15(rsaPub, crypto.SHA256, digest[:], sig))
	tampered := sha256.Sum256(append(bytes.Clone(payload), '?'))
	assert.Error(t, rsa.VerifyPKCS1v15(rsaPub, crypto.SHA256, tampered[:], sig))

	// The JWKS projection (base64url modulus + exponent) must reconstruct the
	// verifying key, which is the only runtime consumer of this table today.
	nRaw, err := base64.RawURLEncoding.DecodeString(base64.RawURLEncoding.EncodeToString(rsaPub.N.Bytes()))
	require.NoError(t, err)
	eRaw, err := base64.RawURLEncoding.DecodeString(base64.RawURLEncoding.EncodeToString(big.NewInt(int64(rsaPub.E)).Bytes()))
	require.NoError(t, err)
	jwkPub := &rsa.PublicKey{N: new(big.Int).SetBytes(nRaw), E: int(new(big.Int).SetBytes(eRaw).Int64())}
	require.NoError(t, rsa.VerifyPKCS1v15(jwkPub, crypto.SHA256, digest[:], sig))
}

func TestCreateKey_GeneratedECDSAMaterialSignsAndVerifies(t *testing.T) {
	k := createKeyCapturing(t, CreateKeyCommand{
		OrganizationID: keyTestOrgID, Name: "ec-effectiveness", KeyType: "Application",
		Algorithm: "ES256", Generate: true,
	})

	priv, ok := mustParse(t, k.PrivateKey).(*ecdsa.PrivateKey)
	require.True(t, ok)
	pub, ok := mustParsePubKey(t, k.PublicKey).(*ecdsa.PublicKey)
	require.True(t, ok)

	digest := sha256.Sum256([]byte("assertion-payload"))
	sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	require.NoError(t, err)
	require.True(t, ecdsa.VerifyASN1(pub, digest[:], sig))
	tamperedEC := sha256.Sum256([]byte("assertion-payload!"))
	assert.False(t, ecdsa.VerifyASN1(pub, tamperedEC[:], sig))
}

func TestExportKey_ReturnsPairableMaterial(t *testing.T) {
	k := createKeyCapturing(t, CreateKeyCommand{
		OrganizationID: keyTestOrgID, Name: "export-effectiveness", KeyType: "Application",
		Algorithm: "RS256", BitSize: 2048, Generate: true,
	})

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockUOW := appuowmock.NewAuditUnitOfWork(ctrl)
	mockRepo := repoMock.NewMockRepository(ctrl)
	mockUOW.EXPECT().Keys().Return(mockRepo).AnyTimes()
	mockUOW.EXPECT().WithinTransaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
			return fn(ctx, mockUOW)
		},
	)
	mockRepo.EXPECT().GetByID(gomock.Any(), k.ID, keyTestOrgID).Return(k, nil)

	svc := Service{Clock: fakeClock{fixedTime: time.Now()}, UOW: mockUOW}
	export, err := svc.ExportKey(context.Background(), keyTestOrgID, k.ID)
	require.NoError(t, err)
	require.Equal(t, k.PrivateKey, export.PrivateKey, "export must hand back the full stored PEM, uncut")
	require.Equal(t, k.PublicKey, export.PublicKey)
	require.NoError(t, platformcrypto.AssertPrivateKeyMatchesPublicKey(export.PrivateKey, export.PublicKey))

	// Downloaded key file must unwrap what the downloaded public file verifies.
	secret := []byte("wrapped-secret")
	ct, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, mustRSAPub(t, export.PublicKey), secret, nil)
	require.NoError(t, err)
	pt, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, mustRSA(t, export.PrivateKey), ct, nil)
	require.NoError(t, err)
	assert.Equal(t, secret, pt)
}

func mustRSA(t *testing.T, pemData string) *rsa.PrivateKey {
	t.Helper()
	key, err := platformcrypto.ParsePrivateKeyPEM(pemData)
	require.NoError(t, err)
	rsaKey, ok := key.(*rsa.PrivateKey)
	require.True(t, ok, "got %T", key)
	return rsaKey
}

func mustRSAPub(t *testing.T, pemData string) *rsa.PublicKey {
	t.Helper()
	key, err := platformcrypto.ParsePublicKeyPEM(pemData)
	require.NoError(t, err)
	rsaKey, ok := key.(*rsa.PublicKey)
	require.True(t, ok, "got %T", key)
	return rsaKey
}

func mustParse(t *testing.T, pemData string) crypto.PrivateKey {
	t.Helper()
	key, err := platformcrypto.ParsePrivateKeyPEM(pemData)
	require.NoError(t, err)
	return key
}

func mustParsePubKey(t *testing.T, pemData string) crypto.PublicKey {
	t.Helper()
	key, err := platformcrypto.ParsePublicKeyPEM(pemData)
	require.NoError(t, err)
	return key
}

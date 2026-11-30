package keys

import (
	"context"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appuowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	domain "github.com/guliangiam/guliangiam/internal/domain/keys"
	repoMock "github.com/guliangiam/guliangiam/internal/domain/keys/mock"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"

	"go.uber.org/mock/gomock"
)

func TestAssertAlgorithmMatchesMaterial(t *testing.T) {
	rsaPriv, rsaPub, err := platformcrypto.GenerateKeyPairPEM("RS256", 0)
	if err != nil {
		t.Fatalf("generate rsa pair: %v", err)
	}
	ecPriv, ecPub, err := platformcrypto.GenerateKeyPairPEM("ES256", 0)
	if err != nil {
		t.Fatalf("generate ec pair: %v", err)
	}

	cases := []struct {
		name       string
		algorithm  string
		publicKey  string
		privateKey string
		wantErr    bool
	}{
		{name: "rsa_material_under_rs256", algorithm: "RS256", publicKey: rsaPub, privateKey: rsaPriv},
		{name: "ec_material_under_es256", algorithm: "ES256", publicKey: ecPub, privateKey: ecPriv},
		{name: "ec_material_under_rsa_algorithm", algorithm: "RS256", publicKey: ecPub, wantErr: true},
		{name: "rsa_material_under_symmetric_name", algorithm: "AES", publicKey: rsaPub, privateKey: rsaPriv, wantErr: true},
		{name: "private_key_only_still_checked", algorithm: "ECDSA", privateKey: rsaPriv, wantErr: true},
		{name: "no_material_is_unconstrained", algorithm: "AES"},
		{name: "empty_algorithm_declares_nothing", algorithm: "  ", publicKey: rsaPub},
		{name: "unparsable_material_is_left_to_validate", algorithm: "RS256", publicKey: "not a pem block"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := assertAlgorithmMatchesMaterial(tc.algorithm, tc.publicKey, tc.privateKey)
			if tc.wantErr {
				if apperrors.FromError(err).Code != apperrors.CodeUnprocessableEntity {
					t.Fatalf("err = %v, want unprocessable_entity", err)
				}
				appErr := apperrors.FromError(err)
				if appErr.Meta["field"] != "algorithm" || appErr.Meta["value"] != tc.algorithm {
					t.Fatalf("metadata = %#v, want algorithm field and submitted value", appErr.Meta)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
		})
	}
}

func TestCreateKey_RejectsAlgorithmMaterialMismatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	// No repository expectations: the command must fail before a transaction opens.
	svc := Service{
		Clock: fakeClock{fixedTime: time.Now()},
		UUID:  fakeUUIDGenerator{fixedID: "k-001"},
		UOW:   appuowmock.NewAuditUnitOfWork(ctrl),
	}
	_, ecPub, err := platformcrypto.GenerateKeyPairPEM("ES256", 0)
	if err != nil {
		t.Fatalf("generate ec pair: %v", err)
	}

	err = svc.CreateKey(context.Background(), CreateKeyCommand{
		OrganizationID: "org-1", Name: "mismatched", KeyType: "Application",
		Algorithm: "RS256", PublicKey: ecPub,
	})
	if apperrors.FromError(err).Code != apperrors.CodeUnprocessableEntity {
		t.Fatalf("err = %v, want unprocessable_entity", err)
	}
}

func TestPatchKey_RejectsAlgorithmMaterialMismatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUOW := appuowmock.NewAuditUnitOfWork(ctrl)
	mockKeys := repoMock.NewMockRepository(ctrl)
	mockUOW.EXPECT().Keys().Return(mockKeys).AnyTimes()
	mockUOW.EXPECT().WithinTransaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
			return fn(ctx, mockUOW)
		},
	)

	rsaPriv, rsaPub, err := platformcrypto.GenerateKeyPairPEM("RS256", 0)
	if err != nil {
		t.Fatalf("generate rsa pair: %v", err)
	}
	// Update is never expected: a mismatch must not persist a record whose
	// published algorithm cannot verify what its key signs.
	mockKeys.EXPECT().GetByID(gomock.Any(), "k-001", "org-1").Return(&domain.Key{
		ID: "k-001", OrganizationID: "org-1", Name: "signing", KeyType: "Application",
		PublicKey: rsaPub, PrivateKey: rsaPriv, Algorithm: "RS256", Revision: 1,
	}, nil)

	algorithm := "ES256"
	svc := Service{Clock: fakeClock{fixedTime: time.Now()}, UOW: mockUOW}
	err = svc.PatchKey(context.Background(), "org-1", PatchKeyCommand{ID: "k-001", Algorithm: &algorithm})
	if apperrors.FromError(err).Code != apperrors.CodeUnprocessableEntity {
		t.Fatalf("err = %v, want unprocessable_entity", err)
	}
}

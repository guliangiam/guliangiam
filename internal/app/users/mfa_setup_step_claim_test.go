package users

import (
	"context"
	"errors"
	"testing"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/mfatotp"
)

// TestVerifyUserMfaSetupProof_StepClaimSharedAcrossRequests verifies that the
// enrollment proof participates in the same atomic step replay guard as
// login: a second fresh aggregate verifying the same secret/step is rejected
// by the shared claim even though it carries no LastUsedAt replay state.
func TestVerifyUserMfaSetupProof_StepClaimSharedAcrossRequests(t *testing.T) {
	const secret = "JBSWY3DPEHPK3PXP"
	now := timeNow()
	code := validTotpCode(t, secret, now)
	claimer := mfatotp.NewMemoryStepClaimer()
	svc := &Service{
		Clock:           svcFakeClock{fixedTime: now},
		TOTPStepClaimer: claimer,
	}

	freshUser := func() *userdomain.User {
		return &userdomain.User{ID: "user-setup-1", OrganizationID: "org-1"}
	}
	command := EnableUserMfaSetupCommand{Secret: secret, Passcode: code}

	proof, err := svc.verifyUserMfaSetupProof(ctx(), nil, mfaMethodApp, mfaMethodTOTP, freshUser(), command, nil)
	if err != nil || proof == nil || proof.LastUsedAt == nil {
		t.Fatalf("first setup proof = (%+v, %v), want proof with LastUsedAt", proof, err)
	}

	_, err = svc.verifyUserMfaSetupProof(ctx(), nil, mfaMethodApp, mfaMethodTOTP, freshUser(), command, nil)
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeUnauthorized {
		t.Fatalf("second setup proof error = %v, want unauthorized", err)
	}
}

// TestVerifyUserMfaSetupProof_DifferentSecretUsesIndependentScope ensures the
// setup claim scope binds the not-yet-persisted secret fingerprint, so a
// concurrent enrollment of a different TOTP secret is not blocked.
func TestVerifyUserMfaSetupProof_DifferentSecretUsesIndependentScope(t *testing.T) {
	const secretOne = "JBSWY3DPEHPK3PXP"
	const secretTwo = "MFRGGZDFMZTWQ2LK"
	now := timeNow()
	claimer := mfatotp.NewMemoryStepClaimer()
	svc := &Service{
		Clock:           svcFakeClock{fixedTime: now},
		TOTPStepClaimer: claimer,
	}
	user := &userdomain.User{ID: "user-setup-2", OrganizationID: "org-1"}

	codeOne := validTotpCode(t, secretOne, now)
	if _, err := svc.verifyUserMfaSetupProof(ctx(), nil, mfaMethodApp, mfaMethodTOTP, user,
		EnableUserMfaSetupCommand{Secret: secretOne, Passcode: codeOne}, nil); err != nil {
		t.Fatalf("secret one proof error = %v", err)
	}

	codeTwo := validTotpCode(t, secretTwo, now)
	proof, err := svc.verifyUserMfaSetupProof(ctx(), nil, mfaMethodApp, mfaMethodTOTP, user,
		EnableUserMfaSetupCommand{Secret: secretTwo, Passcode: codeTwo}, nil)
	if err != nil || proof == nil {
		t.Fatalf("different-secret proof = (%+v, %v), want success", proof, err)
	}
}

// TestVerifyUserMfaSetupProof_ClaimStoreErrorFailsClosed ensures an
// unavailable claim store rejects the proof rather than silently skipping the
// cross-instance replay guard.
func TestVerifyUserMfaSetupProof_ClaimStoreErrorFailsClosed(t *testing.T) {
	const secret = "JBSWY3DPEHPK3PXP"
	now := timeNow()
	code := validTotpCode(t, secret, now)
	svc := &Service{
		Clock:           svcFakeClock{fixedTime: now},
		TOTPStepClaimer: errStepClaimer{},
	}
	user := &userdomain.User{ID: "user-setup-3", OrganizationID: "org-1"}

	_, err := svc.verifyUserMfaSetupProof(ctx(), nil, mfaMethodApp, mfaMethodTOTP, user,
		EnableUserMfaSetupCommand{Secret: secret, Passcode: code}, nil)
	if err == nil {
		t.Fatal("claim store failure must fail closed")
	}
}

type errStepClaimer struct{}

func (errStepClaimer) ClaimStep(_ context.Context, _ string, _ int64) (bool, error) {
	return false, apperrors.NewUnavailable("totp step claim store unavailable")
}

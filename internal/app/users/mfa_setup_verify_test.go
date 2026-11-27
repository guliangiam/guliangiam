package users

import (
	"testing"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
)

func TestTotpMfaUtil_SetupVerify_InvalidPasscode(t *testing.T) {
	util := newTotpMfaUtil(&mfaSetupProps{MfaType: "app", Secret: "JBSWY3DPEHPK3PXP"})
	err := util.SetupVerify("000000") // Very likely invalid passcode
	assert.Error(t, err)
}

func TestSmsMfaUtil_SetupVerify(t *testing.T) {
	util := newSmsMfaUtil(&mfaSetupProps{MfaType: "sms", Secret: "test-secret", CountryCode: "+86"})
	err := util.SetupVerify("123456")
	// smsSetupVerify is defined elsewhere; this tests the delegation
	_ = err
}

func TestEmailMfaUtil_SetupVerify(t *testing.T) {
	util := newEmailMfaUtil(&mfaSetupProps{MfaType: "email", Secret: "test-secret"})
	err := util.SetupVerify("123456")
	// emailSetupVerify is defined elsewhere; this tests the delegation
	_ = err
}

func TestPushMfaUtil_SetupVerify_NotApproved(t *testing.T) {
	origPushSetupVerifyFn := pushSetupVerifyFn
	defer func() { pushSetupVerifyFn = origPushSetupVerifyFn }()

	pushSetupVerifyFn = func(challengeID string) (bool, error) {
		return false, nil // Not approved
	}

	util := newPushMfaUtil(&mfaSetupProps{MfaType: "push"})
	err := util.SetupVerify("challenge-123")
	assert.Error(t, err)
	var appErr *apperrors.Error
	assert.ErrorAs(t, err, &appErr)
}

func TestPushMfaUtil_SetupVerify_VerifyError(t *testing.T) {
	origPushSetupVerifyFn := pushSetupVerifyFn
	defer func() { pushSetupVerifyFn = origPushSetupVerifyFn }()

	pushSetupVerifyFn = func(challengeID string) (bool, error) {
		return false, apperrors.NewInternal("push service unavailable")
	}

	util := newPushMfaUtil(&mfaSetupProps{MfaType: "push"})
	err := util.SetupVerify("challenge-123")
	assert.Error(t, err)
}

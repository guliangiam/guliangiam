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

package auth

import (
	"context"
	"testing"

	captchaproviderdomain "github.com/guliangiam/guliangiam/internal/domain/captchaproviders"
	captchamock "github.com/guliangiam/guliangiam/internal/domain/captchaproviders/mock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// newNoProviderCaptchaUow returns an organization that has *not* enabled any
// captcha provider. EnforceCaptcha stays fail-open for it by design (login and
// signup opt in per organization), which is exactly why code delivery needs its
// own gate: an unconfigured organization would otherwise let any script request
// unlimited SMS/mail codes.
func newNoProviderCaptchaUow(ctrl *gomock.Controller) *loginTestUnitOfWork {
	uow := newTestUow(newTestOrg(), newTestUser(), newTestApp())
	repo := captchamock.NewMockRepository(ctrl)
	repo.EXPECT().
		List(gomock.Any(), gomock.Any()).
		Return([]*captchaproviderdomain.CaptchaProvider{}, int64(0), nil).
		AnyTimes()
	uow.captchaRepo = repo
	return uow
}

func TestEnforceCaptchaForCodeDelivery_NoProviderConfigured_StillRejectsMissingToken(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	factory := &fakeCaptchaFactory{verifyResult: true}
	svc := newTestService(newNoProviderCaptchaUow(ctrl))
	svc.CaptchaFactory = factory

	err := svc.EnforceCaptchaForCodeDelivery(context.Background(), testOrgID, "", "", "203.0.113.9")

	require.Error(t, err, "code delivery must demand a human check even when the organization configured no provider")
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
}

func TestEnforceCaptchaForCodeDelivery_NoProviderConfigured_VerifiesBuiltInChallenge(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	factory := &fakeCaptchaFactory{verifyResult: true}
	svc := newTestService(newNoProviderCaptchaUow(ctrl))
	svc.CaptchaFactory = factory

	// The built-in provider is always able to issue a challenge, so no
	// configuration is needed: the answer arrives as "id:payload".
	require.NoError(t, svc.EnforceCaptchaForCodeDelivery(context.Background(), testOrgID, "payload", "cap-1", "203.0.113.9"))
	assert.Equal(t, "default", factory.lastProviderType)
	assert.Equal(t, "cap-1:payload", factory.lastVerifyToken)
}

func TestEnforceCaptchaForCodeDelivery_BuiltInChallengeRejected(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	factory := &fakeCaptchaFactory{verifyResult: false}
	svc := newTestService(newNoProviderCaptchaUow(ctrl))
	svc.CaptchaFactory = factory

	err := svc.EnforceCaptchaForCodeDelivery(context.Background(), testOrgID, "wrong", "cap-1", "203.0.113.9")

	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
}

// Regression pair: the login/signup gate keeps its per-organization opt-in. A
// bot-protected *delivery* step must not silently turn every password login
// into a captcha challenge.
func TestEnforceCaptcha_NoProviderConfigured_StaysFailOpen(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	factory := &fakeCaptchaFactory{verifyResult: true}
	svc := newTestService(newNoProviderCaptchaUow(ctrl))
	svc.CaptchaFactory = factory

	require.NoError(t, svc.EnforceCaptcha(context.Background(), testOrgID, "", "", "203.0.113.9"))
	assert.Equal(t, "", factory.lastVerifyToken)
}

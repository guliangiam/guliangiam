package users

import (
	"time"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/mfatotp"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const mfaTotpPeriodInSeconds = 30

type mfaSetupProps struct {
	MfaType     string
	Secret      string
	CountryCode string
	URL         string
}

type mfaUtil interface {
	Initiate(userID, issuer string) (*mfaSetupProps, error)
}

// mfaSetupVerifier is implemented only by the factors whose enrollment proof is
// derived locally from the setup config. Email/SMS codes are verified through the
// verification-code service instead, and Radius through its provider, so neither
// appears behind this interface.
type mfaSetupVerifier interface {
	SetupVerify(passcode string) error
}

func getMfaUtil(mfaType string, config *mfaSetupProps) mfaUtil {
	switch mfaType {
	case mfaMethodSMS:
		return newSmsMfaUtil(config)
	case mfaMethodEmail:
		return newEmailMfaUtil(config)
	case mfaMethodApp, mfaMethodTOTP:
		return newTotpMfaUtil(config)
	case mfaMethodPush:
		return newPushMfaUtil(config)
	}
	return nil
}

type totpMfaUtil struct {
	props      *mfaSetupProps
	period     uint
	secretSize uint
	digits     otp.Digits
}

func newTotpMfaUtil(config *mfaSetupProps) *totpMfaUtil {
	if config == nil {
		config = &mfaSetupProps{MfaType: mfaMethodApp}
	}
	return &totpMfaUtil{
		props:      config,
		period:     mfaTotpPeriodInSeconds,
		secretSize: 20,
		digits:     otp.DigitsSix,
	}
}

func (m *totpMfaUtil) Initiate(userID, issuer string) (*mfaSetupProps, error) {
	if issuer == "" {
		issuer = "GuliangIAM"
	}
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: userID,
		Period:      m.period,
		SecretSize:  m.secretSize,
		Digits:      m.digits,
	})
	if err != nil {
		return nil, err
	}
	return &mfaSetupProps{
		MfaType: m.props.MfaType,
		Secret:  key.Secret(),
		URL:     key.URL(),
	}, nil
}

func (m *totpMfaUtil) SetupVerify(passcode string) error {
	_, ok, err := mfatotp.MatchStep(m.props.Secret, passcode, time.Now().UTC())
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	return apperrors.NewInvalidArgument("totp passcode error")
}

type smsMfaUtil struct {
	props *mfaSetupProps
}

func newSmsMfaUtil(config *mfaSetupProps) *smsMfaUtil {
	if config == nil {
		config = &mfaSetupProps{MfaType: mfaMethodSMS}
	}
	return &smsMfaUtil{props: config}
}

func (m *smsMfaUtil) Initiate(userID, issuer string) (*mfaSetupProps, error) {
	return &mfaSetupProps{MfaType: m.props.MfaType}, nil
}

type emailMfaUtil struct {
	props *mfaSetupProps
}

func newEmailMfaUtil(config *mfaSetupProps) *emailMfaUtil {
	if config == nil {
		config = &mfaSetupProps{MfaType: mfaMethodEmail}
	}
	return &emailMfaUtil{props: config}
}

func (m *emailMfaUtil) Initiate(userID, issuer string) (*mfaSetupProps, error) {
	return &mfaSetupProps{MfaType: m.props.MfaType}, nil
}

type pushMfaUtil struct {
	props *mfaSetupProps
}

func newPushMfaUtil(config *mfaSetupProps) *pushMfaUtil {
	if config == nil {
		config = &mfaSetupProps{MfaType: mfaMethodPush}
	}
	return &pushMfaUtil{props: config}
}

func (m *pushMfaUtil) Initiate(userID, issuer string) (*mfaSetupProps, error) {
	return &mfaSetupProps{MfaType: m.props.MfaType}, nil
}

// pushSetupVerifyFn verifies a push MFA setup by checking if the challenge was approved.
// This is a function variable that can be replaced in tests.
var pushSetupVerifyFn = func(challengeID string) (bool, error) {
	// No server-side push challenge is wired into the admin enrollment path yet.
	// Accepting any passcode here would let a client assert possession it never
	// proved, so the default refuses instead of defaulting to success.
	return false, apperrors.NewUnprocessableEntity("push mfa setup verification is not implemented")
}

func (m *pushMfaUtil) SetupVerify(passcode string) error {
	// For push MFA setup, the user must confirm receipt of a test push notification.
	// The passcode here is the challenge ID from the push notification.
	if passcode == "" {
		return apperrors.NewInvalidArgument("push confirmation is required")
	}
	approved, err := pushSetupVerifyFn(passcode)
	if err != nil {
		// Preserve the explicit "not implemented"/validation error instead of
		// masking it as an internal failure.
		return err
	}
	if !approved {
		return apperrors.NewUnauthorized("push mfa setup was not confirmed")
	}
	return nil
}

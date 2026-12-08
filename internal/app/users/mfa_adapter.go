package users

import (
	"context"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// The MFA setup ceremony proves a delivered code twice. Both checks go through
// the verification-code service so the digest match, the recipient failure
// budget, the tenant binding and the one-time consumption rule live in exactly
// one place (internal/app/verifications/mfa_code.go).
//
// The channel argument is the *verification* channel ("email" / "phone"), never
// the factor type ("sms"), and the recipient must already be E.164 for phone —
// the stored digest is derived from those two values.
var (
	// mfaCodeVerify matches without retiring the row (验证 step).
	mfaCodeVerify = func(context.Context, string, string, string, string) error {
		return apperrors.NewUnimplemented("mfa verification code check is not yet wired")
	}
	// mfaCodeConsume matches and retires the row (启用 step).
	mfaCodeConsume = func(context.Context, string, string, string, string) error {
		return apperrors.NewUnimplemented("mfa verification code consumption is not yet wired")
	}
)

// WireMfaCodeVerification connects the setup ceremony to the verification-code
// service. Call this once during bootstrap.
func WireMfaCodeVerification(verify, consume func(ctx context.Context, organizationID, verificationType, recipient, code string) error) {
	if verify == nil || consume == nil {
		return
	}
	mfaCodeVerify = verify
	mfaCodeConsume = consume
}

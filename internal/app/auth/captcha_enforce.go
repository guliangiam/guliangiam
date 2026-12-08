package auth

import (
	"context"
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// EnforceCaptcha verifies a human-check response before a sensitive auth action
// (signup, verification-code delivery). The provider is resolved server-side
// from the organization's enabled captcha_providers row, never from a
// client-supplied type, so a caller cannot downgrade to a weaker provider.
//
// Fail-open mirrors GetCaptchaStatus: an organization with no enabled provider
// has not opted into captcha, so the action proceeds. Once a provider is
// enabled the gate is fail-close — a missing or invalid response is rejected.
func (s *Service) EnforceCaptcha(ctx context.Context, organizationID, captchaToken, captchaID, remoteIP string) error {
	return s.enforceCaptcha(ctx, organizationID, captchaToken, captchaID, remoteIP, false)
}

// EnforceCaptchaForCodeDelivery gates verification-code *delivery* on a human
// check that cannot be opted out of. The login/signup gate above is
// organization opt-in (no enabled provider ⇒ no challenge), which is the right
// trade for a password login but leaves the code endpoint open to scripted
// replay: one request per solved form burns an SMS or a mail slot, and rotating
// recipients multiply the cost of the operator's provider quota.
//
// The built-in "default" provider needs no configuration (resolveCaptchaProvider
// falls back to it and GenerateCaptcha always issues a challenge for it), so
// requiring it costs nothing. Organizations that enable a real provider are
// verified against that row instead.
func (s *Service) EnforceCaptchaForCodeDelivery(ctx context.Context, organizationID, captchaToken, captchaID, remoteIP string) error {
	return s.enforceCaptcha(ctx, organizationID, captchaToken, captchaID, remoteIP, true)
}

// alwaysRequire=true makes the gate fail-close: an unconfigured factory cannot
// issue a challenge, so letting the request through would mean "no human check"
// rather than "check skipped by configuration".
func (s *Service) enforceCaptcha(ctx context.Context, organizationID, captchaToken, captchaID, remoteIP string, alwaysRequire bool) error {
	// No captcha factory means the subsystem is not wired (embedders/tests):
	// fail-open before touching the provider repository, mirroring the
	// lookup-failure fail-open in GetCaptchaStatus.
	if s.CaptchaFactory == nil {
		if alwaysRequire {
			return apperrors.NewInternal("captcha factory not configured")
		}
		return nil
	}

	providerType, row := s.resolveCaptchaProvider(ctx, organizationID)
	if row == nil && !alwaysRequire {
		return nil
	}

	token := strings.TrimSpace(captchaToken)
	if token == "" {
		return apperrors.NewInvalidArgument("captcha is required")
	}

	// Server-generated challenges bind the response to the issued challenge id
	// ("id:payload"); third-party widgets forward their opaque response token.
	if providerType == "default" || providerType == "go_captcha" {
		id := strings.TrimSpace(captchaID)
		if id == "" {
			return apperrors.NewInvalidArgument("captcha is required")
		}
		token = id + ":" + token
	}

	var (
		valid bool
		err   error
	)
	if row != nil && providerType != "default" {
		valid, err = s.CaptchaFactory.VerifyCaptchaWithRow(ctx, providerType, row.SiteKey, row.SecretKey, token, remoteIP, row.Config)
	} else {
		valid, err = s.CaptchaFactory.VerifyCaptcha(ctx, providerType, token, remoteIP)
	}
	if err != nil {
		return apperrors.WrapInternal(err, "verify captcha")
	}
	if !valid {
		return apperrors.NewInvalidArgument("captcha verification failed")
	}
	return nil
}

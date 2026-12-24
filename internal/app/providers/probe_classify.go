package providers

import (
	"context"
	"errors"
	"net"
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// classifyProbeOutcome normalizes every strategy outcome into the closed
// graded-result enum from DES-016 §14.2. The classifier is deliberately pure:
// it only reads the result/error and never performs I/O, so the full matrix
// can be unit-tested without an upstream server.
//
// The seven-value category enum stays stable; finer distinctions (SSRF policy
// rejection, connect timeout vs. generic network failure, upstream HTTP
// status) are carried by ReasonCode/StatusCode.
func classifyProbeOutcome(result *TestConnectionResult, probeErr error) *TestConnectionResult {
	if result == nil {
		result = &TestConnectionResult{}
	}
	if result.cause == nil {
		result.cause = probeErr
	}

	if result.Category == "" {
		switch {
		case probeErr != nil:
			classifyProbeError(result, probeErr)
		default:
			classifyProbeResult(result)
		}
	}

	if probeErr != nil {
		if retryable, ok := apperrors.IsRetryable(probeErr); ok {
			result.Retryable = retryable
		}
		if seconds, ok := apperrors.RetryAfterSeconds(probeErr); ok {
			result.RetryAfterSeconds = seconds
		}
	}

	// Connected is authoritative only for the ok grade. HTTP strategies mark
	// any completed round-trip as connected; the grader downgrades 401/403/404/
	// 429/5xx so the UI never renders a rejected probe as success.
	result.Connected = result.Category == ProbeCategoryOK

	if result.Summary == "" {
		result.Summary = defaultProbeSummary(result)
	}
	return result
}

func classifyProbeError(result *TestConnectionResult, err error) {
	if isSSRFRejection(err) {
		result.Category = ProbeCategoryFieldValidationFailed
		result.ReasonCode = ProbeReasonSSRFBlocked
		return
	}

	var appErr *apperrors.Error
	if errors.As(err, &appErr) {
		switch appErr.Code {
		case apperrors.CodeTooManyRequests:
			result.Category = ProbeCategoryRateLimited
			result.ReasonCode = ProbeReasonUpstreamStatus
			return
		case apperrors.CodeUnauthorized:
			result.Category = ProbeCategoryUpstreamAuthFailed
			result.ReasonCode = ProbeReasonUpstreamStatus
			return
		case apperrors.CodeForbidden:
			result.Category = ProbeCategoryUpstreamForbiddenOrNotFound
			result.ReasonCode = ProbeReasonUpstreamStatus
			return
		case apperrors.CodeInvalidArgument:
			result.Category = ProbeCategoryFieldValidationFailed
			if strings.Contains(strings.ToLower(appErr.Message), "url") ||
				strings.Contains(strings.ToLower(appErr.Message), "endpoint") {
				result.ReasonCode = "invalid_endpoint"
			}
			return
		case apperrors.CodeUnavailable:
			result.Category = ProbeCategoryUnreachableTimeout
			result.ReasonCode = ProbeReasonNetworkUnreachable
			return
		case apperrors.CodeNotFound, apperrors.CodeConflict, apperrors.CodeInternal,
			apperrors.CodeUnimplemented, apperrors.CodeAlreadyExists, apperrors.CodeQuotaExceeded,
			apperrors.CodeAccountLocked, apperrors.CodePasswordExpired,
			apperrors.CodePasswordChangeRequired, apperrors.CodeMfaRequired,
			apperrors.CodeInvitationUsed, apperrors.CodeInvitationExpired, apperrors.CodeGone,
			apperrors.CodeUnprocessableEntity, apperrors.CodeRequestEntityTooLarge,
			apperrors.CodeUnsupportedMediaType, apperrors.CodePreconditionFailed,
			apperrors.CodePreconditionRequired, apperrors.CodePaymentReceiptStorageFailed,
			apperrors.CodePaymentVerificationFailed, apperrors.CodePaymentRefundExceedsBalance,
			apperrors.CodePaymentRefundRequired, apperrors.CodePaymentChannelUnavailable,
			apperrors.CodePaymentChannelConfigInvalid, apperrors.CodePaymentChannelNotActivated,
			apperrors.CodePaymentConsistencyMismatch, apperrors.CodePaymentInvalidTransition:
			// The remaining codes (resource/conflict/internal, account and MFA
			// state, payment domain, ...) carry no upstream connection posture.
			// Leave Category unset so the timeout and message classifiers below
			// keep owning the generic degradation path.
		}
	}

	if isTimeoutError(err) {
		result.Category = ProbeCategoryUnreachableTimeout
		result.ReasonCode = ProbeReasonTimeout
		return
	}
	classifyByMessage(result, err.Error())
}

func classifyProbeResult(result *TestConnectionResult) {
	// Structural-only strategies return connected=false with an explicit
	// "connectivity NOT verified" marker instead of a network round-trip.
	if isStructuralOnlyMessage(result.Error) {
		result.Category = ProbeCategoryStructuralOnly
		result.ReasonCode = ProbeReasonStructuralOnly
		return
	}

	if result.StatusCode > 0 {
		classifyByHTTPStatus(result, result.StatusCode)
		if result.Category != "" {
			return
		}
	}

	if result.cause != nil {
		if isSSRFRejection(result.cause) {
			result.Category = ProbeCategoryFieldValidationFailed
			result.ReasonCode = ProbeReasonSSRFBlocked
			return
		}
		if isTimeoutError(result.cause) {
			result.Category = ProbeCategoryUnreachableTimeout
			result.ReasonCode = ProbeReasonTimeout
			return
		}
		classifyByMessage(result, result.cause.Error())
		if result.Category != "" {
			return
		}
	}

	classifyByMessage(result, result.Error)
	if result.Category == "" {
		if result.Connected {
			result.Category = ProbeCategoryOK
		} else {
			result.Category = ProbeCategoryFieldValidationFailed
		}
	}
}

func classifyByHTTPStatus(result *TestConnectionResult, status int) {
	result.StatusCode = status
	switch {
	case status >= 200 && status < 400:
		result.Category = ProbeCategoryOK
	case status == 401:
		result.Category = ProbeCategoryUpstreamAuthFailed
		result.ReasonCode = ProbeReasonUpstreamStatus
	case status == 403 || status == 404:
		result.Category = ProbeCategoryUpstreamForbiddenOrNotFound
		result.ReasonCode = ProbeReasonUpstreamStatus
	case status == 429:
		result.Category = ProbeCategoryRateLimited
		result.ReasonCode = ProbeReasonUpstreamStatus
		if result.RetryAfterSeconds == 0 {
			result.Retryable = true
		}
	case status == 408 || status == 504:
		result.Category = ProbeCategoryUnreachableTimeout
		result.ReasonCode = ProbeReasonTimeout
	case status >= 400 && status < 500:
		result.Category = ProbeCategoryFieldValidationFailed
		result.ReasonCode = ProbeReasonUpstreamStatus
	case status >= 500:
		result.Category = ProbeCategoryUnreachableTimeout
		result.ReasonCode = ProbeReasonUpstreamStatus
	}
}

func classifyByMessage(result *TestConnectionResult, message string) {
	text := strings.ToLower(message)
	switch {
	case strings.Contains(text, "ssrf"):
		result.Category = ProbeCategoryFieldValidationFailed
		result.ReasonCode = ProbeReasonSSRFBlocked
	case isStructuralOnlyMessage(message):
		result.Category = ProbeCategoryStructuralOnly
		result.ReasonCode = ProbeReasonStructuralOnly
	case strings.Contains(text, "authentication failed") ||
		strings.Contains(text, "auth failed") ||
		strings.Contains(text, "401") ||
		strings.Contains(text, "unauthorized"):
		result.Category = ProbeCategoryUpstreamAuthFailed
		result.ReasonCode = ProbeReasonUpstreamStatus
	case strings.Contains(text, "timeout") ||
		strings.Contains(text, "deadline exceeded") ||
		strings.Contains(text, "i/o timeout"):
		result.Category = ProbeCategoryUnreachableTimeout
		result.ReasonCode = ProbeReasonTimeout
	case strings.Contains(text, "no such host") ||
		strings.Contains(text, "connection refused") ||
		strings.Contains(text, "network is unreachable") ||
		strings.Contains(text, "unreachable") ||
		strings.Contains(text, "dial"):
		result.Category = ProbeCategoryUnreachableTimeout
		result.ReasonCode = ProbeReasonNetworkUnreachable
	}
}

func isStructuralOnlyMessage(message string) bool {
	text := strings.ToLower(message)
	return strings.Contains(text, "connectivity not verified") ||
		strings.Contains(text, "structural validation only") ||
		strings.Contains(text, "structural validation passed")
}

func isSSRFRejection(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "ssrf")
}

func isTimeoutError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return false
}

// probeSummaryConnectionTestFailed is the last-resort operator-facing summary
// and fallback result.Error for a failed probe that yields no finer
// classifiable signal. The classifier and both probe entry points in this
// package share this single stable string.
const probeSummaryConnectionTestFailed = "provider connection test failed"

func defaultProbeSummary(result *TestConnectionResult) string {
	switch result.Category {
	case ProbeCategoryOK:
		return "provider connection test succeeded"
	case ProbeCategoryFieldValidationFailed:
		if result.ReasonCode == ProbeReasonSSRFBlocked {
			return "target blocked by SSRF security policy"
		}
		return "provider configuration failed validation"
	case ProbeCategoryUnreachableTimeout:
		if result.ReasonCode == ProbeReasonTimeout {
			return "provider connection timed out"
		}
		return "provider endpoint is unreachable"
	case ProbeCategoryUpstreamAuthFailed:
		return "upstream provider rejected the credentials"
	case ProbeCategoryUpstreamForbiddenOrNotFound:
		return "upstream provider returned forbidden or not found"
	case ProbeCategoryRateLimited:
		return "upstream provider rate limited the probe"
	case ProbeCategoryStructuralOnly:
		return "configuration structure is valid but no real connection was verified"
	default:
		return probeSummaryConnectionTestFailed
	}
}

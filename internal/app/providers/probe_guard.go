package providers

import (
	"context"
	"time"

	domainratelimit "github.com/guliangiam/guliangiam/internal/domain/ratelimit"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// P0-4 probe guard defaults (DES-016 §14.3 / AC-PDX-006). The actor and
// tenant buckets each allow 10 probes per minute and every tenant gets at
// most 2 concurrent probes. Values are intentionally constants for this batch;
// tuning them through env would require an env-registry change (W-14).
const (
	probeRatePerMinute       = 10.0
	probeRateBurst           = 10
	probeMaxConcurrentTenant = 2
	probePolicyID            = "provider-connection-probe"
)

// probeAllowAll is the fail-open default for unwired/test assemblies. The
// composition root injects the ADR-019 local limiter for production.
var probeAllowAll = domainratelimit.StubLimiter{AlwaysAllow: true}

// acquireProbeSlot enforces the actor + tenant dual rate buckets and the
// per-tenant concurrency semaphore. The returned release function must be
// invoked when the probe finishes. Rejections carry the standard 429 error
// with Retry-After metadata that route.WriteError serializes as a header.
func (s *UnifiedService) acquireProbeSlot(ctx context.Context, organizationID, actorID string) (func(), error) {
	limiter := s.ProbeLimiter
	if limiter == nil {
		limiter = &probeAllowAll
	}
	quota := domainratelimit.Quota{
		Limit:     probeRatePerMinute / 60.0,
		Burst:     probeRateBurst,
		KeyPrefix: "provider-probe",
		PolicyID:  probePolicyID,
	}

	actorKey := "provider-probe:actor:" + organizationID + ":" + actorID
	decision, err := limiter.Allow(ctx, actorKey, 1, quota)
	if err != nil {
		return nil, apperrors.NewUnavailablef("provider probe rate limiter unavailable: %v", err)
	}
	if !decision.Allowed {
		return nil, probeRateLimitedError(decision.ResetAfter)
	}

	tenantKey := "provider-probe:tenant:" + organizationID
	decision, err = limiter.Allow(ctx, tenantKey, 1, quota)
	if err != nil {
		return nil, apperrors.NewUnavailablef("provider probe rate limiter unavailable: %v", err)
	}
	if !decision.Allowed {
		return nil, probeRateLimitedError(decision.ResetAfter)
	}

	concurrency := s.ProbeMaxConcurrentTenant
	if concurrency <= 0 {
		concurrency = probeMaxConcurrentTenant
	}
	semaphore := s.probeTenantSemaphore(organizationID, concurrency)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case semaphore <- struct{}{}:
		return func() { <-semaphore }, nil
	default:
		// Non-blocking: a saturated per-tenant slot rejects with 429 rather
		// than queueing administrator probes for up to the 8s budget.
		return nil, probeRateLimitedError(time.Second)
	}
}

func (s *UnifiedService) probeTenantSemaphore(organizationID string, capacity int) chan struct{} {
	s.probeSemMu.Lock()
	defer s.probeSemMu.Unlock()
	if s.probeSemaphores == nil {
		s.probeSemaphores = make(map[string]chan struct{})
	}
	semaphore, ok := s.probeSemaphores[organizationID]
	if !ok || cap(semaphore) != capacity {
		semaphore = make(chan struct{}, capacity)
		s.probeSemaphores[organizationID] = semaphore
	}
	return semaphore
}

func probeRateLimitedError(resetAfter time.Duration) error {
	seconds := int(resetAfter.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	err := apperrors.NewTooManyRequests("provider connection test rate limit exceeded; retry later")
	// WithRetryAfterSeconds/WithRetryable mutate the same *Error and return it
	// for builder-style chaining; assign the results to make the handling
	// explicit rather than discarding the returned error value.
	err = apperrors.WithRetryAfterSeconds(err, seconds)
	err = apperrors.WithRetryable(err, true)
	return err
}

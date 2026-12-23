package auth

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/mfatotp"
)

// totpClaimTestUser builds an independent user aggregate, mimicking a fresh
// load per login request on a different replica.
func totpClaimTestUser(userID string) *userdomain.User {
	return &userdomain.User{
		ID:             userID,
		OrganizationID: "org-1",
		TotpSecret:     totpTestSecret,
		MfaMethods: []userdomain.UserMfaMethod{{
			ID:         "method-" + userID,
			UserID:     userID,
			MethodType: mfaTypeTotp,
			Enabled:    true,
			Verified:   true,
		}},
	}
}

func totpClaimCommand(code string) LoginCommand {
	return LoginCommand{MfaType: mfaTypeTotp, Passcode: code}
}

// TestVerifyLoginMfaTOTPStepClaim_SecondReplicaRejected proves the shared
// step claim blocks replay even when the second request loads a fresh user
// aggregate whose LastUsedAt is still unset (the cross-instance race the
// entity timestamp cannot close).
func TestVerifyLoginMfaTOTPStepClaim_SecondReplicaRejected(t *testing.T) {
	now := time.Date(2026, 3, 25, 12, 0, 0, 0, time.UTC)
	code := totpCodeAt(t, now)
	claimer := mfatotp.NewMemoryStepClaimer()
	ctx := context.Background()

	first := totpClaimTestUser("user-1")
	result, err := verifyLoginMfa(ctx, nil, totpClaimCommand(code), nil, first, nil, enabledVerifiedMfaMethods(first), now, nil, claimer)
	if err != nil || !result.Completed {
		t.Fatalf("first replica verification = (%+v, %v), want completed", result, err)
	}

	// Simulate another replica/request: independently loaded aggregate, no
	// LastUsedAt mutation from the first request.
	second := totpClaimTestUser("user-1")
	_, err = verifyLoginMfa(ctx, nil, totpClaimCommand(code), nil, second, nil, enabledVerifiedMfaMethods(second), now, nil, claimer)
	if err == nil {
		t.Fatal("second acceptance of the same step must be rejected")
	}
	if appErr := apperrors.FromError(err); appErr.Code != apperrors.CodeUnauthorized {
		t.Fatalf("replay error code = %q, want %q", appErr.Code, apperrors.CodeUnauthorized)
	}
}

// TestVerifyLoginMfaTOTPStepClaim_DifferentUserIsIndependent ensures the claim
// scope isolates tenants/users/factors.
func TestVerifyLoginMfaTOTPStepClaim_DifferentUserIsIndependent(t *testing.T) {
	now := time.Date(2026, 3, 25, 12, 0, 0, 0, time.UTC)
	code := totpCodeAt(t, now)
	claimer := mfatotp.NewMemoryStepClaimer()
	ctx := context.Background()

	userOne := totpClaimTestUser("user-1")
	if _, err := verifyLoginMfa(ctx, nil, totpClaimCommand(code), nil, userOne, nil, enabledVerifiedMfaMethods(userOne), now, nil, claimer); err != nil {
		t.Fatalf("user-1 verification error = %v", err)
	}

	userTwo := totpClaimTestUser("user-2")
	result, err := verifyLoginMfa(ctx, nil, totpClaimCommand(code), nil, userTwo, nil, enabledVerifiedMfaMethods(userTwo), now, nil, claimer)
	if err != nil || !result.Completed {
		t.Fatalf("different user same step = (%+v, %v), want completed", result, err)
	}
}

// TestVerifyLoginMfaTOTPStepClaim_ConcurrentOnlyOneSucceeds hammers the same
// (tenant, user, step) with independent aggregates, as concurrent replicas
// would; exactly one verification may complete.
func TestVerifyLoginMfaTOTPStepClaim_ConcurrentOnlyOneSucceeds(t *testing.T) {
	now := time.Date(2026, 3, 25, 12, 0, 0, 0, time.UTC)
	code := totpCodeAt(t, now)
	claimer := mfatotp.NewMemoryStepClaimer()
	ctx := context.Background()

	const goroutines = 32
	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	unauthorized := 0
	wg.Add(goroutines)
	for range goroutines {
		go func() {
			defer wg.Done()
			user := totpClaimTestUser("user-race")
			result, err := verifyLoginMfa(ctx, nil, totpClaimCommand(code), nil, user, nil, enabledVerifiedMfaMethods(user), now, nil, claimer)
			switch {
			case err == nil && result.Completed:
				mu.Lock()
				successes++
				mu.Unlock()
			case err != nil && apperrors.FromError(err).Code == apperrors.CodeUnauthorized:
				mu.Lock()
				unauthorized++
				mu.Unlock()
			default:
				t.Errorf("unexpected verification outcome: completed=%v err=%v", result.Completed, err)
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("successful verifications = %d, want exactly 1 (unauthorized=%d)", successes, unauthorized)
	}
	if unauthorized != goroutines-1 {
		t.Fatalf("unauthorized verifications = %d, want %d", unauthorized, goroutines-1)
	}
}

// TestVerifyLoginMfaTOTPStepClaim_RedisSharedAcrossReplicas wires two
// Redis-backed claimer instances to the same miniredis, proving production
// multi-replica sharing through the login verification path.
func TestVerifyLoginMfaTOTPStepClaim_RedisSharedAcrossReplicas(t *testing.T) {
	mr := miniredis.RunT(t)
	clientA := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	clientB := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})

	claimerA := mfatotp.NewRedisStepClaimer(clientA)
	claimerB := mfatotp.NewRedisStepClaimer(clientB)

	now := time.Date(2026, 3, 25, 12, 0, 0, 0, time.UTC)
	code := totpCodeAt(t, now)
	ctx := context.Background()

	first := totpClaimTestUser("user-redis")
	if _, err := verifyLoginMfa(ctx, nil, totpClaimCommand(code), nil, first, nil, enabledVerifiedMfaMethods(first), now, nil, claimerA); err != nil {
		t.Fatalf("replica A verification error = %v", err)
	}

	second := totpClaimTestUser("user-redis")
	_, err := verifyLoginMfa(ctx, nil, totpClaimCommand(code), nil, second, nil, enabledVerifiedMfaMethods(second), now, nil, claimerB)
	if err == nil {
		t.Fatal("replica B acceptance of the same step must be rejected via shared Redis")
	}
	if appErr := apperrors.FromError(err); appErr.Code != apperrors.CodeUnauthorized {
		t.Fatalf("replica B error code = %q, want %q", appErr.Code, apperrors.CodeUnauthorized)
	}
}

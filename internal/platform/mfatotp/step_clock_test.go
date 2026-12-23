package mfatotp

import (
	"context"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const clockTestSecret = "JBSWY3DPEHPK3PXP"

func generateStepCode(t *testing.T, step int64) string {
	t.Helper()
	code, err := totp.GenerateCodeCustom(clockTestSecret, StepStart(step), totp.ValidateOpts{
		Period:    uint(Period / time.Second),
		Skew:      0,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		t.Fatalf("GenerateCodeCustom(step=%d) error = %v", step, err)
	}
	return code
}

// TestStepClaim_ClockBoundaries drives the full MatchStep -> atomic claim path
// across step boundaries: the same code keeps matching its originating step
// inside the ±1 window and the claim blocks replay, while a code two steps old
// stops validating.
func TestStepClaim_ClockBoundaries(t *testing.T) {
	// 2026-03-25 12:00:00 UTC is aligned to the 30 s period.
	base := time.Date(2026, 3, 25, 12, 0, 0, 0, time.UTC)
	step := base.Unix() / int64(Period/time.Second)
	codeAtStep := generateStepCode(t, step)
	previousStepCode := generateStepCode(t, step-1)

	claimer := NewMemoryStepClaimer()
	ctx := context.Background()
	scope := LoginStepScope("org-1", "user-1", "method-1")

	// At the step boundary the current code matches exactly that step.
	matched, ok, err := MatchStep(clockTestSecret, codeAtStep, base)
	if err != nil || !ok || matched != step {
		t.Fatalf("MatchStep at boundary = (%d, %v, %v), want (%d, true, nil)", matched, ok, err, step)
	}
	if claimed, _ := claimer.ClaimStep(ctx, scope, matched); !claimed {
		t.Fatal("first acceptance at step boundary must claim the step")
	}

	// 29 s later (same step, last second) the same code matches the same step
	// and the persistent claim rejects the replay.
	matched, ok, _ = MatchStep(clockTestSecret, codeAtStep, base.Add(Period-time.Second))
	if !ok || matched != step {
		t.Fatalf("MatchStep near step end = (%d, %v), want (%d, true)", matched, ok, step)
	}
	if claimed, _ := claimer.ClaimStep(ctx, scope, matched); claimed {
		t.Fatal("replay within the same step must be rejected by the claim")
	}

	// At the next step boundary the ±1 window still maps the old code back to
	// its originating step, so the claim keeps blocking cross-boundary replay.
	nextBase := base.Add(Period)
	matched, ok, _ = MatchStep(clockTestSecret, codeAtStep, nextBase)
	if !ok || matched != step {
		t.Fatalf("MatchStep at next boundary = (%d, %v), want originating step %d", matched, ok, step)
	}
	if claimed, _ := claimer.ClaimStep(ctx, scope, matched); claimed {
		t.Fatal("cross-boundary replay of the previous step code must be rejected")
	}

	// A fresh code for the new step claims the new step independently.
	newStep := step + 1
	newCode := generateStepCode(t, newStep)
	matched, ok, _ = MatchStep(clockTestSecret, newCode, nextBase)
	if !ok || matched != newStep {
		t.Fatalf("MatchStep new-step code = (%d, %v), want (%d, true)", matched, ok, newStep)
	}
	if claimed, err := claimer.ClaimStep(ctx, scope, matched); err != nil || !claimed {
		t.Fatalf("new step claim = (%v, %v), want (true, nil)", claimed, err)
	}

	// A code one step behind is accepted at the current boundary via the -1
	// window and claims its own (previous) step.
	matched, ok, _ = MatchStep(clockTestSecret, previousStepCode, base)
	if !ok || matched != step-1 {
		t.Fatalf("MatchStep previous-step code = (%d, %v), want (%d, true)", matched, ok, step-1)
	}
	if claimed, _ := claimer.ClaimStep(ctx, scope, matched); !claimed {
		t.Fatal("previous-step code within -1 window must claim its originating step")
	}

	// Two steps later the old code falls outside the ±1 window entirely.
	if _, ok, err := MatchStep(clockTestSecret, previousStepCode, base.Add(2*Period)); err != nil || ok {
		t.Fatalf("MatchStep two periods later = (ok=%v, err=%v), want ok=false", ok, err)
	}
}

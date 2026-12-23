package mfatotp

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestMemoryStepClaimer_FirstClaimWinsAndReplayRejected(t *testing.T) {
	claimer := NewMemoryStepClaimer()
	ctx := context.Background()
	scope := LoginStepScope("org-1", "user-1", "method-1")

	claimed, err := claimer.ClaimStep(ctx, scope, 1700000000/30)
	if err != nil || !claimed {
		t.Fatalf("first ClaimStep() = (%v, %v), want (true, nil)", claimed, err)
	}
	claimed, err = claimer.ClaimStep(ctx, scope, 1700000000/30)
	if err != nil || claimed {
		t.Fatalf("replay ClaimStep() = (%v, %v), want (false, nil)", claimed, err)
	}

	// Adjacent step and another factor are independent scopes.
	if claimed, err := claimer.ClaimStep(ctx, scope, 1700000000/30+1); err != nil || !claimed {
		t.Fatalf("next step ClaimStep() = (%v, %v), want (true, nil)", claimed, err)
	}
	otherScope := LoginStepScope("org-1", "user-1", "method-2")
	if claimed, err := claimer.ClaimStep(ctx, otherScope, 1700000000/30); err != nil || !claimed {
		t.Fatalf("other method ClaimStep() = (%v, %v), want (true, nil)", claimed, err)
	}
}

func TestMemoryStepClaimer_ConcurrentSameStepOnlyOneWins(t *testing.T) {
	claimer := NewMemoryStepClaimer()
	ctx := context.Background()
	scope := LoginStepScope("org-1", "user-1", "method-1")
	const step int64 = 57000000
	const goroutines = 64

	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	wg.Add(goroutines)
	for range goroutines {
		go func() {
			defer wg.Done()
			claimed, err := claimer.ClaimStep(ctx, scope, step)
			if err != nil {
				t.Errorf("ClaimStep() error = %v", err)
				return
			}
			if claimed {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("successful claims = %d, want exactly 1", successes)
	}
}

func TestMemoryStepClaimer_TTLExpiryAllowsNewClaim(t *testing.T) {
	now := time.Date(2026, 3, 25, 12, 0, 0, 0, time.UTC)
	current := now
	claimer := newMemoryStepClaimerWithTTL(time.Minute)
	claimer.now = func() time.Time { return current }
	ctx := context.Background()
	scope := SetupStepScope("org-1", "user-1", "totp", "secret")

	if claimed, _ := claimer.ClaimStep(ctx, scope, 10); !claimed {
		t.Fatal("first claim should win")
	}
	current = now.Add(30 * time.Second)
	if claimed, _ := claimer.ClaimStep(ctx, scope, 10); claimed {
		t.Fatal("claim must stay consumed before TTL expiry")
	}
	current = now.Add(time.Minute + time.Second)
	if claimed, err := claimer.ClaimStep(ctx, scope, 10); err != nil || !claimed {
		t.Fatalf("claim after TTL = (%v, %v), want (true, nil)", claimed, err)
	}
}

func TestRedisStepClaimer_SharedAcrossInstances(t *testing.T) {
	mr := miniredis.RunT(t)
	clientA := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	clientB := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})

	// Two claimer instances simulate two API replicas sharing one Redis.
	claimerA := NewRedisStepClaimer(clientA)
	claimerB := NewRedisStepClaimer(clientB)
	ctx := context.Background()
	scope := LoginStepScope("org-1", "user-1", "method-1")
	const step int64 = 57000001

	claimed, err := claimerA.ClaimStep(ctx, scope, step)
	if err != nil || !claimed {
		t.Fatalf("replica A first claim = (%v, %v), want (true, nil)", claimed, err)
	}
	claimed, err = claimerB.ClaimStep(ctx, scope, step)
	if err != nil || claimed {
		t.Fatalf("replica B same step = (%v, %v), want (false, nil)", claimed, err)
	}

	// The shared entry carries the bounded replay TTL.
	ttl := mr.TTL(StepClaimKey(scope, step))
	if ttl <= 0 || ttl > DefaultStepClaimTTL {
		t.Fatalf("redis key TTL = %v, want within (0, %v]", ttl, DefaultStepClaimTTL)
	}

	// A different step, tenant or factor is not blocked.
	otherScope := LoginStepScope("org-2", "user-1", "method-1")
	if claimed, err := claimerB.ClaimStep(ctx, otherScope, step); err != nil || !claimed {
		t.Fatalf("other tenant claim = (%v, %v), want (true, nil)", claimed, err)
	}
	if claimed, err := claimerB.ClaimStep(ctx, scope, step+1); err != nil || !claimed {
		t.Fatalf("next step claim = (%v, %v), want (true, nil)", claimed, err)
	}
}

func TestRedisStepClaimer_TTLExpiryAllowsNewClaim(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	claimer := newRedisStepClaimerWithTTL(client, time.Second)
	ctx := context.Background()
	scope := LoginStepScope("org-1", "user-1", "method-1")
	const step int64 = 57000002

	if claimed, _ := claimer.ClaimStep(ctx, scope, step); !claimed {
		t.Fatal("first claim should win")
	}
	mr.FastForward(2 * time.Second)
	if claimed, err := claimer.ClaimStep(ctx, scope, step); err != nil || !claimed {
		t.Fatalf("claim after Redis TTL = (%v, %v), want (true, nil)", claimed, err)
	}
}

func TestStepClaimKey_StableShape(t *testing.T) {
	if got, want := StepClaimKey("login:o:u:m", 42), stepClaimKeyPrefix+"login:o:u:m:42"; got != want {
		t.Fatalf("StepClaimKey() = %q, want %q", got, want)
	}
}

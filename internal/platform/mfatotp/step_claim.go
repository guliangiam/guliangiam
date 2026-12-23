package mfatotp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	// stepClaimKeyPrefix namespaces TOTP step replay claims in the shared
	// cache. The key version lets the claim schema evolve without colliding
	// with stale entries during a rolling deploy.
	stepClaimKeyPrefix = "guliangiam:mfa:totp-step:v1:"

	// DefaultStepClaimTTL covers the whole ±1 acceptance window of the matched
	// step. A code matching step S can be accepted from the start of step S-1
	// until the end of step S+1 (3 * Period); the extra minute absorbs clock
	// skew and Redis propagation. The durable per-method LastUsedAt timestamp
	// remains the long-lived replay record; this TTL only has to bridge the
	// multi-replica race window.
	DefaultStepClaimTTL = 3*Period + time.Minute

	// memoryClaimSweepThreshold bounds the lazy sweep in the process-local
	// fallback so expired claims cannot grow the map without limit.
	memoryClaimSweepThreshold = 4096
)

// StepClaimer atomically records that one TOTP time-step was already accepted
// for a caller-defined scope (tenant + user + factor). ClaimStep returns
// claimed=false when the same (scope, step) pair was consumed before.
//
// Implementations must be safe for concurrent use and shared across process
// replicas when backed by Redis.
type StepClaimer interface {
	ClaimStep(ctx context.Context, scope string, step int64) (bool, error)
}

// StepClaimKey renders the cache key for a scope/step pair. It is exported so
// wiring and tests can assert the exact key shape.
func StepClaimKey(scope string, step int64) string {
	return stepClaimKeyPrefix + scope + ":" + strconv.FormatInt(step, 10)
}

// LoginStepScope identifies a persisted TOTP factor for one user in one
// tenant. The factor ID keeps multiple TOTP methods of the same user isolated.
func LoginStepScope(organizationID, userID, methodID string) string {
	return "login:" + organizationID + ":" + userID + ":" + methodID
}

// SetupStepScope identifies an in-progress enrollment proof. The secret is not
// persisted yet, so its fingerprint (never the raw secret) distinguishes
// concurrent enrollments of different secrets for the same user/factor type.
func SetupStepScope(organizationID, userID, methodType, secret string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(secret)))
	fingerprint := hex.EncodeToString(sum[:])[:16]
	return "setup:" + organizationID + ":" + userID + ":" + methodType + ":" + fingerprint
}

// RedisStepClaimer shares step claims across all API replicas through the
// existing session-cache Redis (no new table). SET NX with a server-side TTL
// makes the check-and-consume atomic: exactly one concurrent request wins the
// claim. Redis errors fail closed — an unverifiable replay state must not be
// treated as a fresh step.
type RedisStepClaimer struct {
	client *redis.Client
	ttl    time.Duration
}

// NewRedisStepClaimer builds the cross-instance claimer with
// DefaultStepClaimTTL.
func NewRedisStepClaimer(client *redis.Client) *RedisStepClaimer {
	return newRedisStepClaimerWithTTL(client, DefaultStepClaimTTL)
}

func newRedisStepClaimerWithTTL(client *redis.Client, ttl time.Duration) *RedisStepClaimer {
	if ttl <= 0 {
		ttl = DefaultStepClaimTTL
	}
	return &RedisStepClaimer{client: client, ttl: ttl}
}

// ClaimStep implements StepClaimer.
func (c *RedisStepClaimer) ClaimStep(ctx context.Context, scope string, step int64) (bool, error) {
	ok, err := c.client.SetNX(ctx, StepClaimKey(scope, step), "1", c.ttl).Result()
	if err != nil {
		return false, apperrors.WrapUnavailable(err, "totp step claim store unavailable")
	}
	return ok, nil
}

// MemoryStepClaimer is the process-local fallback used only when the
// session cache is not Redis-backed. It provides correct single-instance and
// test semantics; multi-replica deployments must use RedisStepClaimer.
type MemoryStepClaimer struct {
	mu    sync.Mutex
	ttl   time.Duration
	now   func() time.Time
	items map[string]time.Time
}

// NewMemoryStepClaimer builds a process-local claimer with the default TTL.
func NewMemoryStepClaimer() *MemoryStepClaimer {
	return newMemoryStepClaimerWithTTL(DefaultStepClaimTTL)
}

func newMemoryStepClaimerWithTTL(ttl time.Duration) *MemoryStepClaimer {
	if ttl <= 0 {
		ttl = DefaultStepClaimTTL
	}
	return &MemoryStepClaimer{
		ttl:   ttl,
		now:   time.Now,
		items: make(map[string]time.Time),
	}
}

// ClaimStep implements StepClaimer.
func (c *MemoryStepClaimer) ClaimStep(ctx context.Context, scope string, step int64) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	key := StepClaimKey(scope, step)

	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	if expiresAt, exists := c.items[key]; exists && expiresAt.After(now) {
		return false, nil
	}
	c.items[key] = now.Add(c.ttl)

	if len(c.items) > memoryClaimSweepThreshold {
		for candidate, expiresAt := range c.items {
			if !expiresAt.After(now) {
				delete(c.items, candidate)
			}
		}
	}
	return true, nil
}

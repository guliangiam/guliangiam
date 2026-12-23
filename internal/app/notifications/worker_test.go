package notifications

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// memoryQuotaBackend 是 QuotaBackend 的内存实现（固定窗口）。
type memoryQuotaBackend struct {
	mu     sync.Mutex
	counts map[string]int64
	fail   bool
}

func newMemoryQuotaBackend() *memoryQuotaBackend {
	return &memoryQuotaBackend{counts: map[string]int64{}}
}

func (b *memoryQuotaBackend) Increment(_ context.Context, key string, window time.Duration) (int64, time.Duration, error) {
	if b.fail {
		return 0, 0, errors.New("redis unavailable")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.counts[key]++
	return b.counts[key], window, nil
}

func TestQuotaLimiterEnforcesHourlySMSLimit(t *testing.T) {
	limiter := NewQuotaLimiter(newMemoryQuotaBackend(), nil)
	for i := 0; i < int(DefaultSMSHourlyLimit); i++ {
		if decision := limiter.Check(context.Background(), "org", "user", ChannelSMS); !decision.Allowed {
			t.Fatalf("request %d unexpectedly denied", i+1)
		}
	}
	decision := limiter.Check(context.Background(), "org", "user", ChannelSMS)
	if decision.Allowed {
		t.Fatal("hourly SMS limit must deny the 6th message")
	}
	if decision.RetryAfter <= 0 {
		t.Fatal("denied decision must carry a retry-after")
	}
}

func TestQuotaLimiterDoesNotLimitInApp(t *testing.T) {
	limiter := NewQuotaLimiter(newMemoryQuotaBackend(), nil)
	for i := 0; i < 1000; i++ {
		if decision := limiter.Check(context.Background(), "org", "user", ChannelInApp); !decision.Allowed {
			t.Fatalf("in-app must never be rate limited (i=%d)", i)
		}
	}
}

func TestQuotaLimiterReportsBackendFailure(t *testing.T) {
	backend := newMemoryQuotaBackend()
	backend.fail = true
	limiter := NewQuotaLimiter(backend, nil)
	decision := limiter.Check(context.Background(), "org", "user", ChannelSMS)
	if !decision.Failed {
		t.Fatal("backend failure must be reported so callers can degrade")
	}
	if !decision.Allowed {
		t.Fatal("failed quota check must fail open at the limiter level")
	}
}

func TestQuotaLimiterDisabledWithoutBackend(t *testing.T) {
	limiter := NewQuotaLimiter(nil, nil)
	if decision := limiter.Check(context.Background(), "org", "user", ChannelSMS); !decision.Allowed || decision.Failed {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestDedupeWindowMarksFirstOccurrenceOnly(t *testing.T) {
	window := &DedupeWindow{Backend: newMemoryQuotaBackend(), Window: time.Minute}
	if window.Seen(context.Background(), "org", "user", "tickets.replied") {
		t.Fatal("first occurrence must not be treated as duplicate")
	}
	if !window.Seen(context.Background(), "org", "user", "tickets.replied") {
		t.Fatal("second occurrence must be treated as duplicate")
	}
}

func TestDefaultQuotaRulesAreTheApprovedPhaseOneLimits(t *testing.T) {
	// 短信 5/时、20/日；邮件 20/时、100/日；站内信不限量（需求 6）。
	expected := map[Channel]map[time.Duration]int64{
		ChannelSMS:   {quotaHour: 5, quotaDay: 20},
		ChannelEmail: {quotaHour: 20, quotaDay: 100},
	}
	rules := DefaultQuotaRules()
	if len(rules) != 4 {
		t.Fatalf("rules = %d, want 4", len(rules))
	}
	for _, rule := range rules {
		want, ok := expected[rule.Channel][rule.Window]
		if !ok {
			t.Fatalf("unexpected rule %+v", rule)
		}
		if rule.Limit != want {
			t.Fatalf("rule %+v limit=%d want %d", rule, rule.Limit, want)
		}
	}
}

func TestWorkerBackoffGrowsExponentiallyAndCaps(t *testing.T) {
	worker := &Worker{BaseRetryDelay: time.Minute, MaxRetryDelay: 30 * time.Minute}
	if got := worker.backoff(1); got != time.Minute {
		t.Fatalf("attempt 1 backoff = %s", got)
	}
	if got := worker.backoff(2); got != 2*time.Minute {
		t.Fatalf("attempt 2 backoff = %s", got)
	}
	if got := worker.backoff(3); got != 4*time.Minute {
		t.Fatalf("attempt 3 backoff = %s", got)
	}
	if got := worker.backoff(10); got != 30*time.Minute {
		t.Fatalf("attempt 10 backoff = %s, want cap", got)
	}
}

func TestWorkerLeaseOutlivesBatch(t *testing.T) {
	worker := &Worker{Timeout: 10 * time.Second, BatchSize: 5}
	lease := worker.leaseTTL()
	if lease <= 10*time.Second*5 {
		t.Fatalf("lease %s must exceed item timeout × batch", lease)
	}
	explicit := &Worker{LeaseTTL: 42 * time.Second}
	if explicit.leaseTTL() != 42*time.Second {
		t.Fatal("explicit lease must win")
	}
}

func TestClassifySendError(t *testing.T) {
	cases := []struct {
		name  string
		err   error
		class ErrorClass
	}{
		{"deadline", context.DeadlineExceeded, ErrorClassUnknown},
		{"canceled", context.Canceled, ErrorClassUnknown},
		{"bad request", apperrors.NewInvalidArgument("bad address"), ErrorClassPermanent},
		{"unauthorized", apperrors.NewUnauthorized("bad token"), ErrorClassPermanent},
		{"rate limited", apperrors.NewTooManyRequests("slow down"), ErrorClassRateLimited},
		{"unavailable", apperrors.NewUnavailable("upstream 503"), ErrorClassTransient},
		{"plain", errors.New("connection reset"), ErrorClassTransient},
	}
	for _, testCase := range cases {
		class, _ := classifySendError(testCase.err)
		if class != testCase.class {
			t.Fatalf("%s: class = %s want %s", testCase.name, class, testCase.class)
		}
	}
}

func TestMaxAttemptsFallsBackToPlatformDefault(t *testing.T) {
	if got := maxAttemptsOf(&domain.Delivery{}); got != 6 {
		t.Fatalf("max attempts = %d", got)
	}
}

func TestDigestVariablesIsOrderIndependent(t *testing.T) {
	first := digestVariables(map[string]any{"a": 1, "b": "x"})
	second := digestVariables(map[string]any{"b": "x", "a": 1})
	if first != second || first == "" {
		t.Fatalf("digests differ: %q vs %q", first, second)
	}
	if digestVariables(nil) != "" {
		t.Fatal("empty variables must produce an empty digest")
	}
}

func TestDeliveryIdempotencyKeyIsStableAndScoped(t *testing.T) {
	key := deliveryIdempotencyKey("event-1", "user-1", ChannelEmail)
	if key != deliveryIdempotencyKey("event-1", "user-1", ChannelEmail) {
		t.Fatal("idempotency key must be deterministic")
	}
	if key == deliveryIdempotencyKey("event-1", "user-1", ChannelSMS) {
		t.Fatal("channel must participate in the idempotency key")
	}
	if key == deliveryIdempotencyKey("event-2", "user-1", ChannelEmail) {
		t.Fatal("event must participate in the idempotency key")
	}
}

func TestDeriveEventIdempotencyKeyUsesBusinessSource(t *testing.T) {
	derived := deriveEventIdempotencyKey("tickets.created", "application", "ticket", "t-1", "instance-1", "fallback")
	if derived == "fallback" || derived == "" {
		t.Fatalf("derived = %q", derived)
	}
	if derived != deriveEventIdempotencyKey("tickets.created", "application", "ticket", "t-1", "instance-1", "other") {
		t.Fatal("same business source and instance must derive the same key")
	}
	if got := deriveEventIdempotencyKey("tickets.created", "application", "", "", "", "fallback"); got != "fallback" {
		t.Fatalf("key without source = %q", got)
	}
}

// 改密事件幂等键必须区分事件实例：同一用户两次真实改密各发一条，重投同一
// outbox 事件/请求 ID 才命中幂等。
func TestDeriveEventIdempotencyKeyIncludesInstance(t *testing.T) {
	first := deriveEventIdempotencyKey("auth.password.changed", "application", "user", "user-1", "outbox-1", "fallback")
	second := deriveEventIdempotencyKey("auth.password.changed", "application", "user", "user-1", "outbox-2", "fallback")
	if first == second {
		t.Fatal("different event instances must derive different idempotency keys")
	}
	replay := deriveEventIdempotencyKey("auth.password.changed", "application", "user", "user-1", "outbox-1", "other")
	if first != replay {
		t.Fatal("the same event instance must stay idempotent on redelivery")
	}
}

func TestMaskRecipientNeverReturnsPlaintext(t *testing.T) {
	masked := maskRecipient(ChannelEmail, "alice@example.com")
	if masked == "alice@example.com" || masked == "" {
		t.Fatalf("masked = %q", masked)
	}
	if got := maskRecipient(ChannelSMS, "+8613800000000"); got == "+8613800000000" {
		t.Fatalf("phone must be masked, got %q", got)
	}
	if got := maskRecipient(ChannelInApp, "11111111-2222-3333-4444-555555555555"); got == "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("user id must be masked, got %q", got)
	}
}

// TestSecureWeightedIntn_Bounds 验证 G404 修复后的通知加权默认随机源：边界入参
// 退化到 0，常规入参在多次抽取中始终落在 [0,n) 且不是常量（crypto/rand 生效）。
func TestSecureWeightedIntn_Bounds(t *testing.T) {
	if got := secureWeightedIntn(0); got != 0 {
		t.Fatalf("secureWeightedIntn(0) = %d, want 0", got)
	}
	if got := secureWeightedIntn(1); got != 0 {
		t.Fatalf("secureWeightedIntn(1) = %d, want 0", got)
	}

	const n = 8
	seen := make(map[int]struct{}, n)
	for i := 0; i < 4000; i++ {
		got := secureWeightedIntn(n)
		if got < 0 || got >= n {
			t.Fatalf("secureWeightedIntn(%d) = %d out of [0,%d)", n, got, n)
		}
		seen[got] = struct{}{}
	}
	if len(seen) <= 1 {
		t.Fatalf("crypto/rand source must not be constant, only saw %v", seen)
	}
}

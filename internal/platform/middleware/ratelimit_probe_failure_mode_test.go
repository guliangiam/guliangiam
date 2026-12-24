package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/platform/ratelimit"
)

// F1 / F2 契约：
//   - /healthz、/livez、/readyz 豁免业务限流（WAF/IP 规则不在此层，仍然生效）；
//   - RATE_LIMIT_REDIS_FAILURE_MODE=reject（默认）→ 业务 fail-close 429；
//   - =local → 本实例令牌桶继续限流（不是 fail-open）；
//   - Redis 降级的健康探测可被 /readyz 读出来。

func resetRateLimitGlobals(t *testing.T) {
	t.Helper()
	SetRateLimitRedis(nil)
	SetRateLimitRedisFailureMode(RedisFailureReject)
	resetRateLimitRedisDown()
	t.Cleanup(func() {
		SetRateLimitRedis(nil)
		SetRateLimitRedisFailureMode(RedisFailureReject)
		resetRateLimitRedisDown()
	})
}

// 不可达的 Redis 客户端：连接立即被拒绝，用于模拟请求级后端故障。
func unreachableRedisClient() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  50 * time.Millisecond,
		ReadTimeout:  50 * time.Millisecond,
		WriteTimeout: 50 * time.Millisecond,
		MaxRetries:   -1,
	})
}

func probeRequest(handler http.Handler, path, requestID string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, http.NoBody)
	req.RemoteAddr = "10.20.30.40:1234"
	return serveMiddlewareWithRequestID(handler, req, requestID)
}

// 探针在配额耗尽后仍然 200：限流器根本不查询/扣减它们的额度。
func TestRateLimit_SkipPathsKeepProbesAvailableWhenBucketIsEmpty(t *testing.T) {
	resetRateLimitGlobals(t)

	cfg := RateLimiterConfig{Rate: 1.0 / 60.0, Burst: 1, PolicyID: "probe-exempt"}
	handler := RateLimit(cfg, WithSkipPaths("/healthz", "/livez", "/readyz"))(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

	if rec := probeRequest(handler, "/api/v1/users", "req-business-1"); rec.Code != http.StatusOK {
		t.Fatalf("first business request = %d, want 200", rec.Code)
	}
	if rec := probeRequest(handler, "/api/v1/users", "req-business-2"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second business request = %d, want 429", rec.Code)
	}
	for _, path := range []string{"/healthz", "/livez", "/readyz", "/healthz/"} {
		rec := probeRequest(handler, path, "req-probe"+path)
		assert.Equal(t, http.StatusOK, rec.Code, "%s must stay 200 even with an empty bucket", path)
		assert.Empty(t, rec.Header().Get(ratelimit.HeaderLimit), "%s must not consume quota", path)
	}
}

// 豁免只针对声明过的精确路径：业务路由不受影响。
func TestRateLimit_SkipPathsDoNotExemptOtherRoutes(t *testing.T) {
	resetRateLimitGlobals(t)

	cfg := RateLimiterConfig{Rate: 1.0 / 60.0, Burst: 1, PolicyID: "probe-scope"}
	handler := RateLimit(cfg, WithSkipPaths("/healthz"))(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

	_ = probeRequest(handler, "/healthz", "req-hz")
	_ = probeRequest(handler, "/api/v1/users", "req-biz-1")
	rec := probeRequest(handler, "/api/v1/users", "req-biz-2")
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}

// 默认姿态 reject：Redis 请求级故障 → 业务 fail-close 429，探针不受影响。
func TestRateLimit_RejectModeFailsClosedOnRedisError(t *testing.T) {
	resetRateLimitGlobals(t)
	SetRateLimitRedisFailureMode(RedisFailureReject)
	SetRateLimitRedis(unreachableRedisClient())

	cfg := RateLimiterConfig{Rate: 100, Burst: 100, PolicyID: "reject-mode"}
	handler := RateLimit(cfg, WithSkipPaths("/healthz", "/livez", "/readyz"))(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

	rec := probeRequest(handler, "/api/v1/users", "req-reject-1")
	assert.Equal(t, http.StatusTooManyRequests, rec.Code, "reject 模式必须 fail-close 而不是放行")

	for _, path := range []string{"/healthz", "/livez", "/readyz"} {
		assert.Equal(t, http.StatusOK, probeRequest(handler, path, "req-reject-"+path).Code)
	}
}

// local 姿态：Redis 故障时本地令牌桶继续限流（不是 fail-open）。
func TestRateLimit_LocalModeStillLimitsWithLocalBucket(t *testing.T) {
	resetRateLimitGlobals(t)
	SetRateLimitRedisFailureMode(RedisFailureLocal)
	SetRateLimitRedis(unreachableRedisClient())

	cfg := RateLimiterConfig{Rate: 10.0 / 60.0, Burst: 4, PolicyID: "local-mode"}
	handler := RateLimit(cfg, WithSkipPaths("/healthz", "/livez", "/readyz"))(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

	// 装配级保守收敛：burst 4 → 2，客户端可见配额同步减半。
	for i := 0; i < 2; i++ {
		rec := probeRequest(handler, "/api/v1/users", "req-local-"+string(rune('a'+i)))
		require.Equal(t, http.StatusOK, rec.Code, "request %d should pass the local bucket", i+1)
	}
	blocked := probeRequest(handler, "/api/v1/users", "req-local-blocked")
	assert.Equal(t, http.StatusTooManyRequests, blocked.Code, "local 模式仍必须限流")
	assert.Equal(t, `5;w=60;burst=2;comment="local-mode"`, blocked.Header().Get(ratelimit.HeaderPolicy))

	for _, path := range []string{"/healthz", "/livez", "/readyz"} {
		assert.Equal(t, http.StatusOK, probeRequest(handler, path, "req-local"+path).Code)
	}
}

// /readyz 的降级来源：配置了 Redis 但不可达 → configured=true + error；未配置 → 不算降级。
func TestRateLimitRedisHealth_ReportsDegradationOnlyWhenConfigured(t *testing.T) {
	resetRateLimitGlobals(t)

	configured, err := RateLimitRedisHealth(context.Background())
	assert.False(t, configured)
	assert.NoError(t, err)

	SetRateLimitRedis(unreachableRedisClient())
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	configured, err = RateLimitRedisHealth(ctx)
	assert.True(t, configured)
	assert.Error(t, err)
}

func TestParseRedisFailureMode(t *testing.T) {
	cases := map[string]RedisFailureMode{
		"":            RedisFailureReject,
		"reject":      RedisFailureReject,
		"local":       RedisFailureLocal,
		"LOCAL":       RedisFailureLocal,
		"fail-open":   RedisFailureReject,
		"garbage-val": RedisFailureReject,
	}
	for raw, want := range cases {
		assert.Equal(t, want, ParseRedisFailureMode(raw), "raw=%q", raw)
	}

	// 刻意保留首尾单个空格的输入：环境变量/配置文件可能误带空白，解析必须先
	// TrimSpace 再做大小写不敏感匹配。放在表外独立断言，是因为 gocritic
	// mapKey 会把 map 中唯一带首尾空格的字面量键判为可疑拼写。
	assert.Equal(t, RedisFailureLocal, ParseRedisFailureMode(" local "))
}

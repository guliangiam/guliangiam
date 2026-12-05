package bootstrap

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/guliangiam/guliangiam/internal/infra/captcha"
)

// TestCaptchaRedisStore_SharedAcrossInstances is an opt-in real Redis check
// for OPEN-API-76. It never flushes a database: every key is unique and removed
// by the test. Run with REDIS_TEST_ADDR=127.0.0.1:6379.
func TestCaptchaRedisStore_SharedAcrossInstances(t *testing.T) {
	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("REDIS_TEST_ADDR not set; real Redis captcha sharing test skipped")
	}

	t.Setenv("REDIS_ADDR", addr)
	t.Setenv("CAPTCHA_STORE_DRIVER", "redis")
	storeA := captchaLocalStore()
	if _, ok := storeA.(*captcha.RedisStore); !ok {
		t.Fatalf("captchaLocalStore() = %T, want *captcha.RedisStore when Redis is reachable", storeA)
	}

	clientB := redis.NewClient(&redis.Options{Addr: addr, DialTimeout: 2 * time.Second})
	defer func() { _ = clientB.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := clientB.Ping(ctx).Err(); err != nil {
		t.Fatalf("Ping(%s): %v", addr, err)
	}
	storeB, err := captcha.NewRedisStore(clientB, 5*time.Minute)
	if err != nil {
		t.Fatalf("NewRedisStore(B): %v", err)
	}

	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatalf("random nonce: %v", err)
	}
	id := "reaudit-open-api-76:" + hex.EncodeToString(nonce[:])
	const answer = "A1B2C3"
	if err := storeA.Set(ctx, id, answer); err != nil {
		t.Fatalf("store A Set: %v", err)
	}
	defer func() { _ = storeB.Delete(context.Background(), id) }()

	got, err := storeB.Get(ctx, id)
	if err != nil {
		t.Fatalf("store B Get after A Set: %v", err)
	}
	if got != answer {
		t.Fatalf("store B Get = %q, want %q", got, answer)
	}
	ttl, err := clientB.PTTL(ctx, "captcha:"+id).Result()
	if err != nil {
		t.Fatalf("PTTL: %v", err)
	}
	if ttl <= 0 || ttl > 5*time.Minute {
		t.Fatalf("captcha TTL = %v, want (0, 5m]", ttl)
	}

	if err := storeB.Delete(ctx, id); err != nil {
		t.Fatalf("store B Delete: %v", err)
	}
	if _, err := storeA.Get(ctx, id); err == nil {
		t.Fatal("store A still read deleted challenge; want not-found error")
	}
}

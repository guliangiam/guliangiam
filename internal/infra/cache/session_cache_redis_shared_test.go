package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	domainsessions "github.com/guliangiam/guliangiam/internal/domain/sessions"
)

func newTestRedisCache(t *testing.T, addr string) *RedisSessionCache {
	t.Helper()
	c, err := NewRedisSessionCache(RedisOptions{
		Addr:                    addr,
		CircuitFailureThreshold: 100,
		MaxRetries:              -1,
	})
	if err != nil {
		t.Fatalf("NewRedisSessionCache: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// 两个应用实例共享同一 Redis：实例 A 写入的 hash 索引必须能被实例 B 解析；
// A 撤销删除主体与索引后，B 不得继续命中旧投影。
func TestRedisSessionCache_TwoInstancesShareHashIndexAndRevocation(t *testing.T) {
	ctx := context.Background()
	mr := miniredis.RunT(t)
	instanceA := newTestRedisCache(t, mr.Addr())
	instanceB := newTestRedisCache(t, mr.Addr())

	now := time.Now().UTC()
	s := &domainsessions.Session{
		ID:           "session-shared-1",
		TokenHash:    "hash-shared-1",
		SessionState: domainsessions.StateActive,
		ExpiresAt:    now.Add(time.Hour),
		CreatedAt:    now,
		LastSeenAt:   now,
	}
	instanceA.Set(ctx, s)

	got, ok := instanceB.GetByTokenHash(ctx, s.TokenHash)
	if !ok || got == nil || got.ID != s.ID {
		t.Fatalf("instance B could not resolve shared token-hash index: ok=%v session=%+v", ok, got)
	}

	instanceA.Delete(ctx, s.ID)

	if got, ok := instanceB.GetByTokenHash(ctx, s.TokenHash); ok && got != nil {
		t.Fatalf("instance B still returned cached session after instance A revocation delete: %+v", got)
	}
}

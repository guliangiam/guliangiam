package postgres

import (
	"context"
	"errors"
	"math"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DB-061 / BE-B-21: the advisory key mapping must stay stable across releases.
// Changing the fold (e.g. masking the high bit) would change every lock key,
// so during a rolling deployment old and new replicas would no longer exclude
// each other on the same syncer/config.
func TestAdvisoryKey_StablePinnedValues(t *testing.T) {
	assert.Equal(t, int64(2051018801021146027), advisoryKey("ldapsync:config:abc"))
	assert.Equal(t, int64(6004466405093138898), advisoryKey("syncers:syncer:abc"))
}

// TestUint64ToInt64AdvisoryKey_Boundaries 锁定 uint64→int64 的二补码位重解释：
// 它必须与历史 int64(sum) 转换逐位一致（含高位置 1 的回绕区间），同时显式覆盖
// gosec G115 关注的收窄边界。
func TestUint64ToInt64AdvisoryKey_Boundaries(t *testing.T) {
	cases := []struct {
		name string
		sum  uint64
		want int64
	}{
		{"zero", 0, 0},
		{"one", 1, 1},
		{"max-int64", math.MaxInt64, math.MaxInt64},
		{"min-int64-boundary", uint64(math.MaxInt64) + 1, math.MinInt64},
		{"max-uint64", math.MaxUint64, -1},
		{"max-uint64-minus-one", math.MaxUint64 - 1, -2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, uint64ToInt64AdvisoryKey(tc.sum))
		})
	}
}

func TestAdvisoryKey_DeterministicAndDistinct(t *testing.T) {
	a1 := advisoryKey("ldapsync:config:1")
	a2 := advisoryKey("ldapsync:config:1")
	assert.Equal(t, a1, a2, "same name must fold to the same key")
	assert.NotEqual(t, a1, advisoryKey("ldapsync:config:2"))
	assert.NotEqual(t, advisoryKey("ldapsync:config:1"), advisoryKey("syncers:syncer:1"),
		"the namespace prefix must separate the two lock families")
}

// A nil pool (MySQL branch) must surface as an error, never a panic in a
// background goroutine, and must not report the lock as acquired.
func TestAdvisoryLockProvider_NilPool_Errors(t *testing.T) {
	p := NewAdvisoryLockProvider(nil)
	release, acquired, err := p.TryLock(context.Background(), "ldapsync:config:1")
	require.Error(t, err)
	assert.False(t, acquired)
	assert.Nil(t, release)
}

type advisoryLockRow struct{ value bool }

func (r advisoryLockRow) Scan(dest ...any) error {
	*dest[0].(*bool) = r.value
	return nil
}

type fakeAdvisoryLockServer struct {
	mu   sync.Mutex
	held map[int64]bool
}

func newFakeAdvisoryLockServer() *fakeAdvisoryLockServer {
	return &fakeAdvisoryLockServer{held: make(map[int64]bool)}
}

type fakeAdvisoryLockConn struct {
	server     *fakeAdvisoryLockServer
	key        int64
	mu         sync.Mutex
	closed     bool
	failUnlock bool
}

func (c *fakeAdvisoryLockConn) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	if query != `SELECT pg_try_advisory_lock($1)` {
		return advisoryLockRow{value: false}
	}
	c.key = args[0].(int64)
	c.server.mu.Lock()
	defer c.server.mu.Unlock()
	if c.server.held[c.key] {
		return advisoryLockRow{value: false}
	}
	c.server.held[c.key] = true
	return advisoryLockRow{value: true}
}

func (c *fakeAdvisoryLockConn) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	if query != `SELECT pg_advisory_unlock($1)` || args[0].(int64) != c.key || c.failUnlock {
		return pgconn.CommandTag{}, errors.New("unexpected unlock query")
	}
	c.server.mu.Lock()
	defer c.server.mu.Unlock()
	delete(c.server.held, c.key)
	return pgconn.NewCommandTag("SELECT 1"), nil
}

func (c *fakeAdvisoryLockConn) Close(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	// PostgreSQL drops session locks when the physical connection closes.
	c.server.mu.Lock()
	delete(c.server.held, c.key)
	c.server.mu.Unlock()
	return nil
}

func (c *fakeAdvisoryLockConn) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

func fakeLockProvider(server *fakeAdvisoryLockServer, connections chan<- *fakeAdvisoryLockConn) *AdvisoryLockProvider {
	provider := NewAdvisoryLockProvider(nil)
	provider.connectLockConn = func(context.Context, *pgx.ConnConfig) (advisoryLockConn, error) {
		conn := &fakeAdvisoryLockConn{server: server}
		if connections != nil {
			connections <- conn
		}
		return conn, nil
	}
	return provider
}

// A lock session must not borrow from the business pool: with MaxConns=1 the
// subsequent CreateSyncTask would wait for the very connection held by TryLock.
func TestAdvisoryLockProviderDoesNotConsumeBusinessConnection(t *testing.T) {
	server := newFakeAdvisoryLockServer()
	connections := make(chan *fakeAdvisoryLockConn, 2)
	provider := fakeLockProvider(server, connections)

	// No business pool is available to this provider. Holding one config lock
	// must still allow another config's lock/task path to obtain a session.
	releaseFirst, acquired, err := provider.TryLock(context.Background(), "ldapsync:config:1")
	require.NoError(t, err)
	require.True(t, acquired)
	releaseSecond, acquired, err := provider.TryLock(context.Background(), "ldapsync:config:2")
	require.NoError(t, err)
	require.True(t, acquired, "different configs must not serialize on one borrowed connection")

	firstConn := <-connections
	secondConn := <-connections
	assert.NotSame(t, firstConn, secondConn)
	assert.False(t, firstConn.isClosed())
	assert.False(t, secondConn.isClosed())
	require.NoError(t, releaseFirst(context.Background()))
	require.NoError(t, releaseSecond(context.Background()))
	assert.True(t, firstConn.isClosed())
	assert.True(t, secondConn.isClosed())
}

// TestAdvisoryLockProviderMaxConnsOneKeepsBusinessPoolAvailable is the L6
// regression for the original deadlock. Set POSTGRES_TEST_DSN to an isolated
// database to run it; no application schema is required.
func TestAdvisoryLockProviderMaxConnsOneKeepsBusinessPoolAvailable(t *testing.T) {
	dsn := os.Getenv("POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is not set")
	}
	config, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	config.MaxConns = 1
	config.MinConns = 0
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(context.Background()))

	provider := NewAdvisoryLockProvider(pool)
	release, acquired, err := provider.TryLock(context.Background(), "ldapsync:config:max-conns-one")
	require.NoError(t, err)
	require.True(t, acquired)
	defer func() {
		releaseCtx, cancelRelease := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelRelease()
		require.NoError(t, release(releaseCtx))
	}()

	// This is the connection acquisition performed by CreateSyncTask and the
	// config repository. The old provider held the sole pool connection here.
	taskCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	conn, err := pool.Acquire(taskCtx)
	require.NoError(t, err, "holding an advisory lock must not exhaust the business pool")
	_, err = conn.Exec(taskCtx, `SELECT 1`)
	require.NoError(t, err)
	conn.Release()
}

func TestAdvisoryLockProviderSessionsExcludeAcrossProviders(t *testing.T) {
	server := newFakeAdvisoryLockServer()
	first := fakeLockProvider(server, nil)
	second := fakeLockProvider(server, nil)

	release, acquired, err := first.TryLock(context.Background(), "ldapsync:config:1")
	require.NoError(t, err)
	require.True(t, acquired)
	otherRelease, otherAcquired, err := second.TryLock(context.Background(), "ldapsync:config:1")
	require.NoError(t, err)
	assert.False(t, otherAcquired)
	assert.Nil(t, otherRelease)

	require.NoError(t, release(context.Background()))
	release, acquired, err = second.TryLock(context.Background(), "ldapsync:config:1")
	require.NoError(t, err)
	require.True(t, acquired)
	require.NoError(t, release(context.Background()))
}

func TestAdvisoryLockProviderClosesSessionAfterUnlockFailure(t *testing.T) {
	server := newFakeAdvisoryLockServer()
	connections := make(chan *fakeAdvisoryLockConn, 1)
	provider := fakeLockProvider(server, connections)
	release, acquired, err := provider.TryLock(context.Background(), "ldapsync:config:1")
	require.NoError(t, err)
	require.True(t, acquired)
	conn := <-connections
	conn.failUnlock = true // force the controlled unlock to fail

	err = release(context.Background())
	require.Error(t, err)
	assert.True(t, conn.isClosed(), "closing the session is the fail-safe release of a PostgreSQL advisory lock")
	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Empty(t, server.held)
}

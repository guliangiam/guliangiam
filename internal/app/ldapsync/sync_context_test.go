package ldapsync

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/go-ldap/ldap/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// blockingLDAPConn models a directory that accepts a request but never answers.
// Closing the connection is the only way to unblock Bind/Search.
type blockingLDAPConn struct {
	mu       sync.Mutex
	closed   chan struct{}
	once     sync.Once
	timeout  time.Duration
	binds    int
	searches int
}

func newBlockingLDAPConn() *blockingLDAPConn {
	return &blockingLDAPConn{closed: make(chan struct{})}
}

func (c *blockingLDAPConn) SetTimeout(timeout time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.timeout = timeout
}

func (c *blockingLDAPConn) Bind(string, string) error {
	c.mu.Lock()
	c.binds++
	c.mu.Unlock()
	<-c.closed
	return errors.New("LDAP connection closed")
}

func (c *blockingLDAPConn) Search(*ldap.SearchRequest) (*ldap.SearchResult, error) {
	c.mu.Lock()
	c.searches++
	c.mu.Unlock()
	<-c.closed
	return nil, errors.New("LDAP connection closed")
}

func (c *blockingLDAPConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *blockingLDAPConn) snapshot() (time.Duration, int, int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case <-c.closed:
		return c.timeout, c.binds, c.searches, true
	default:
		return c.timeout, c.binds, c.searches, false
	}
}

func TestBindLDAPCancellationClosesConnection(t *testing.T) {
	conn := newBlockingLDAPConn()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- bindLDAP(ctx, conn, "cn=admin", "test-password") }()
	require.Eventually(t, func() bool { _, binds, _, _ := conn.snapshot(); return binds == 1 }, time.Second, time.Millisecond)
	cancel()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("Bind did not unblock after cancellation")
	}
	timeout, _, _, closed := conn.snapshot()
	assert.True(t, closed)
	assert.Equal(t, 30*time.Second, timeout)
}

func TestSearchLDAPCancellationClosesConnection(t *testing.T) {
	conn := newBlockingLDAPConn()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := searchUsers(ctx, conn, "dc=example", "(uid=alice)", defaultAttributeMapping("OpenLDAP"))
		done <- err
	}()
	require.Eventually(t, func() bool { _, _, searches, _ := conn.snapshot(); return searches == 1 }, time.Second, time.Millisecond)
	cancel()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("Search did not unblock after cancellation")
	}
	timeout, _, _, closed := conn.snapshot()
	assert.True(t, closed)
	assert.Equal(t, 30*time.Second, timeout)
}

func TestRunLDAPOperationTimeoutClosesConnection(t *testing.T) {
	conn := newBlockingLDAPConn()
	started := time.Now()
	err := runLDAPOperation(context.Background(), conn, 20*time.Millisecond, func() error {
		return conn.Bind("cn=admin", "test-password")
	})

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(started), time.Second)
	_, _, _, closed := conn.snapshot()
	assert.True(t, closed, "an operation timeout must close the connection, not leave a stuck session")
}

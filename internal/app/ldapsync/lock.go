package ldapsync

import (
	"context"
	"log/slog"
	"time"
)

func ldapSyncConfigLockKey(configID string) string {
	return "ldapsync:config:" + configID
}

// releaseLDAPSyncLock always uses a fresh context: request and scheduler
// contexts may already be cancelled when execution finishes, but the lock must
// still be returned to the provider.
func releaseLDAPSyncLock(configID string, release func(context.Context) error) {
	if release == nil {
		return
	}
	releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := release(releaseCtx); err != nil {
		slog.ErrorContext(releaseCtx, "LDAP sync: cannot release lock", "config_id", configID, "error", err)
	}
}

// LockProvider is the port for a cross-process mutual-exclusion primitive.
//
// App layer code must stay dialect-agnostic (STD 3.3.1), so the concrete
// implementation (PostgreSQL advisory lock today; MySQL GET_LOCK or an app-level
// lock table later) lives in the infra layer and is injected here.
type LockProvider interface {
	// TryLock attempts to acquire the named lock without blocking.
	// It returns a release function and true when the lock was acquired.
	// When the lock is already held elsewhere it returns (nil, false, nil).
	TryLock(ctx context.Context, name string) (release func(context.Context) error, acquired bool, err error)
}

// noopLockProvider is used when no lock provider is wired (e.g. tests, or a
// deliberately single-replica deployment). It always grants the lock.
type noopLockProvider struct{}

func (noopLockProvider) TryLock(_ context.Context, _ string) (func(context.Context) error, bool, error) {
	return func(context.Context) error { return nil }, true, nil
}

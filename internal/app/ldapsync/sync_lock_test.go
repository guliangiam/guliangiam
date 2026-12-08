package ldapsync

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/guliangiam/guliangiam/internal/domain/ldaps"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingLDAPSyncLockProvider struct {
	mu       sync.Mutex
	held     map[string]bool
	attempts []string
	releases []string
}

func newRecordingLDAPSyncLockProvider() *recordingLDAPSyncLockProvider {
	return &recordingLDAPSyncLockProvider{held: make(map[string]bool)}
}

func (p *recordingLDAPSyncLockProvider) TryLock(_ context.Context, name string) (func(context.Context) error, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.attempts = append(p.attempts, name)
	if p.held[name] {
		return nil, false, nil
	}
	p.held[name] = true
	return func(ctx context.Context) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.held, name)
		p.releases = append(p.releases, name)
		return nil
	}, true, nil
}

func (p *recordingLDAPSyncLockProvider) snapshot() (attempts, releases []string, held map[string]bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	attempts = append([]string(nil), p.attempts...)
	releases = append([]string(nil), p.releases...)
	held = make(map[string]bool, len(p.held))
	for name, value := range p.held {
		held[name] = value
	}
	return attempts, releases, held
}

// blockingLDAPRepository makes executeSync observable without opening a real
// directory connection. Methods not used by these tests remain unimplemented.
type blockingLDAPRepository struct {
	ldaps.Repository
	entered chan struct{}
	release chan struct{}

	mu        sync.Mutex
	calls     int
	active    int
	maxActive int
}

func newBlockingLDAPRepository() *blockingLDAPRepository {
	return &blockingLDAPRepository{
		entered: make(chan struct{}, 2),
		release: make(chan struct{}),
	}
}

func (r *blockingLDAPRepository) GetByID(_ context.Context, _ string) (*ldaps.Ldap, error) {
	r.mu.Lock()
	r.calls++
	r.active++
	if r.active > r.maxActive {
		r.maxActive = r.active
	}
	r.mu.Unlock()

	r.entered <- struct{}{}
	<-r.release

	r.mu.Lock()
	r.active--
	r.mu.Unlock()
	return nil, assert.AnError
}

func (r *blockingLDAPRepository) snapshot() (calls, maxActive int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls, r.maxActive
}

func waitForLDAPSyncTaskFailure(t *testing.T, repo *lockedSyncRepo) {
	t.Helper()
	require.Eventually(t, func() bool {
		tasks := repo.tasksSnapshot()
		return len(tasks) == 1 && tasks[0].Status == "failed"
	}, 5*time.Second, 10*time.Millisecond)
}

func TestTriggerSyncAndSchedulerShareConfigLock(t *testing.T) {
	repo := &lockedSyncRepo{fakeSyncRepo: newFakeSyncRepo()}
	repo.configs["config-1"] = &ldaps.LdapSyncConfig{
		ID: "config-1", OrganizationID: "org-1", LdapID: "ldap-1", Enabled: true,
	}
	locks := newRecordingLDAPSyncLockProvider()
	ldapRepo := newBlockingLDAPRepository()
	svc := NewService(repo, ldapRepo, nil).WithLockProvider(locks)
	scheduler := NewScheduler(svc, time.Hour, locks)

	view, err := svc.TriggerSync(context.Background(), "org-1", "config-1")
	require.NoError(t, err)
	require.NotNil(t, view)
	select {
	case <-ldapRepo.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("manual sync did not start")
	}

	attemptsBeforeScheduler, _, _ := locks.snapshot()
	schedulerDone := make(chan struct{})
	go func() {
		scheduler.tick()
		close(schedulerDone)
	}()

	require.Eventually(t, func() bool {
		attempts, _, _ := locks.snapshot()
		return len(attempts) > len(attemptsBeforeScheduler)
	}, 2*time.Second, 10*time.Millisecond, "scheduler did not attempt the shared config lock")

	// A correct implementation rejects the overlapping scheduled sync at once.
	// The vulnerable implementation enters a second executeSync and blocks here.
	select {
	case <-schedulerDone:
	case <-time.After(150 * time.Millisecond):
	}
	close(ldapRepo.release)
	select {
	case <-schedulerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not finish after the blocked directory lookup was released")
	}
	waitForLDAPSyncTaskFailure(t, repo)
	require.Eventually(t, func() bool {
		_, releases, held := locks.snapshot()
		return len(releases) == 1 && len(held) == 0
	}, 2*time.Second, 10*time.Millisecond, "manual sync did not release the shared lock")

	calls, maxActive := ldapRepo.snapshot()
	assert.Equal(t, 1, calls, "manual and scheduled sync must not both execute for one config")
	assert.Equal(t, 1, maxActive, "the shared lock must cap executeSync concurrency at one")
	attempts, releases, held := locks.snapshot()
	assert.Equal(t, []string{"ldapsync:config:config-1", "ldapsync:config:config-1"}, attempts)
	assert.Equal(t, []string{"ldapsync:config:config-1"}, releases)
	assert.Empty(t, held)
}

func TestTriggerSyncRejectsOverlapWithScheduledSync(t *testing.T) {
	repo := &lockedSyncRepo{fakeSyncRepo: newFakeSyncRepo()}
	repo.configs["config-1"] = &ldaps.LdapSyncConfig{
		ID: "config-1", OrganizationID: "org-1", LdapID: "ldap-1", Enabled: true,
	}
	locks := newRecordingLDAPSyncLockProvider()
	ldapRepo := newBlockingLDAPRepository()
	svc := NewService(repo, ldapRepo, nil).WithLockProvider(locks)
	scheduler := NewScheduler(svc, time.Hour, locks)

	schedulerDone := make(chan struct{})
	go func() {
		scheduler.tick()
		close(schedulerDone)
	}()
	select {
	case <-ldapRepo.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled sync did not start")
	}

	view, triggerErr := svc.TriggerSync(context.Background(), "org-1", "config-1")
	close(ldapRepo.release)
	select {
	case <-schedulerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not finish after the blocked directory lookup was released")
	}
	if triggerErr == nil {
		// Clean up the vulnerable implementation's background task before the
		// assertion reports the missing conflict response.
		waitForLDAPSyncTaskFailure(t, repo)
	}

	require.Error(t, triggerErr)
	assert.Equal(t, apperrors.CodeConflict, apperrors.FromError(triggerErr).Code)
	assert.Nil(t, view)
	calls, maxActive := ldapRepo.snapshot()
	assert.Equal(t, 1, calls, "manual trigger must not start while the scheduled sync holds the lock")
	assert.Equal(t, 1, maxActive)
	assert.Empty(t, repo.tasksSnapshot(), "a rejected manual trigger must not leave a running task")
	attempts, releases, held := locks.snapshot()
	assert.Equal(t, []string{"ldapsync:config:config-1", "ldapsync:config:config-1"}, attempts)
	assert.Equal(t, []string{"ldapsync:config:config-1"}, releases)
	assert.Empty(t, held)
}

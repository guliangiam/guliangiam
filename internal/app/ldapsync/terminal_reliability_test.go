package ldapsync

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guliangiam/guliangiam/internal/domain/ldaps"
	"github.com/guliangiam/guliangiam/internal/domain/users"
	usersmock "github.com/guliangiam/guliangiam/internal/domain/users/mock"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// terminalSyncRepo behaves like a real context-bound repository: a cancelled
// execution context cannot write a terminal state.
type terminalSyncRepo struct {
	*lockedSyncRepo
	mu             sync.Mutex
	updated        []*ldaps.LdapSyncTask
	updateScopes   []tenantctx.TenantScope
	created        []*ldaps.LdapSyncTask
	createScopes   []tenantctx.TenantScope
	completed      []string
	completeScopes []tenantctx.TenantScope
}

func (r *terminalSyncRepo) UpdateSyncTask(ctx context.Context, task *ldaps.LdapSyncTask) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	r.updated = append(r.updated, task)
	r.updateScopes = append(r.updateScopes, tenantctx.TenantScopeFromContext(ctx))
	r.mu.Unlock()
	return r.lockedSyncRepo.UpdateSyncTask(ctx, task)
}

func (r *terminalSyncRepo) CreateSyncTask(ctx context.Context, task *ldaps.LdapSyncTask) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	r.created = append(r.created, task)
	r.createScopes = append(r.createScopes, tenantctx.TenantScopeFromContext(ctx))
	r.mu.Unlock()
	return r.lockedSyncRepo.CreateSyncTask(ctx, task)
}

func (r *terminalSyncRepo) MarkSyncComplete(ctx context.Context, id, syncErr string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	r.completed = append(r.completed, syncErr)
	r.completeScopes = append(r.completeScopes, tenantctx.TenantScopeFromContext(ctx))
	r.mu.Unlock()
	return nil
}

func (r *terminalSyncRepo) snapshot() ([]*ldaps.LdapSyncTask, []tenantctx.TenantScope, []string, []tenantctx.TenantScope, []*ldaps.LdapSyncTask, []tenantctx.TenantScope) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]*ldaps.LdapSyncTask(nil), r.updated...), append([]tenantctx.TenantScope(nil), r.updateScopes...),
		append([]string(nil), r.completed...), append([]tenantctx.TenantScope(nil), r.completeScopes...),
		append([]*ldaps.LdapSyncTask(nil), r.created...), append([]tenantctx.TenantScope(nil), r.createScopes...)
}

func expiredLDAPSyncContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx, cancel
}

func TestFinalizeManualSyncTaskUsesFreshTenantContext(t *testing.T) {
	repo := &terminalSyncRepo{lockedSyncRepo: &lockedSyncRepo{fakeSyncRepo: newFakeSyncRepo()}}
	repo.tasks = []*ldaps.LdapSyncTask{{ID: "task-1", OrganizationID: "org-1", Status: "running"}}
	task := *repo.tasks[0]
	ctx, _ := expiredLDAPSyncContext()

	finalizeManualSyncTask(ctx, repo, &task, nil, errors.New("directory unavailable"))

	updated, scopes, _, _, _, _ := repo.snapshot()
	require.Len(t, updated, 1)
	assert.Equal(t, "failed", updated[0].Status)
	assert.Equal(t, "directory unavailable", updated[0].ErrorMessage)
	require.NotNil(t, updated[0].CompletedAt)
	require.Len(t, scopes, 1)
	assert.Equal(t, "org-1", scopes[0].OrganizationID)
	assert.Equal(t, tenantctx.TenantFilterStrict, scopes[0].Mode)
}

func TestFinalizeManualSyncTaskPreservesSuccessSemanticsWithFailureCounts(t *testing.T) {
	repo := &terminalSyncRepo{lockedSyncRepo: &lockedSyncRepo{fakeSyncRepo: newFakeSyncRepo()}}
	task := ldaps.LdapSyncTask{ID: "task-1", OrganizationID: "org-1", Status: "running"}
	repo.tasks = []*ldaps.LdapSyncTask{&task}
	result := &ldaps.LdapSyncResult{UsersSynced: 5, UsersCreated: 2, UsersUpdated: 2, UsersFailed: 1}

	finalizeManualSyncTask(context.Background(), repo, &task, result, nil)

	updated, _, _, _, _, _ := repo.snapshot()
	require.Len(t, updated, 1)
	assert.Equal(t, "succeeded", updated[0].Status, "manual per-user failures retain the existing public success semantics")
	assert.Equal(t, 1, updated[0].UsersFailed)
	assert.Equal(t, 2, updated[0].UsersCreated)
	assert.Equal(t, 2, updated[0].UsersUpdated)
	assert.Empty(t, updated[0].ErrorMessage)
}

type expiringLDAPRepository struct {
	ldaps.Repository
}

func (expiringLDAPRepository) GetByID(ctx context.Context, _ string) (*ldaps.Ldap, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestSchedulerFinalizesConfigWithFreshSystemContext(t *testing.T) {
	repo := &terminalSyncRepo{lockedSyncRepo: &lockedSyncRepo{fakeSyncRepo: newFakeSyncRepo()}}
	svc := NewService(repo, expiringLDAPRepository{}, nil)
	scheduler := NewScheduler(svc, time.Hour, nil)
	config := &ldaps.LdapSyncConfig{ID: "config-1", OrganizationID: "org-1", LdapID: "ldap-1"}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	scheduler.runConfigLocked(ctx, config, func(context.Context) error { return nil })

	_, _, completed, scopes, _, _ := repo.snapshot()
	require.Len(t, completed, 1, "the expired execution context must not drop the terminal config update")
	assert.True(t, strings.Contains(completed[0], "deadline exceeded"), completed[0])
	require.Len(t, scopes, 1)
	assert.Equal(t, tenantctx.TenantFilterSystem, scopes[0].Mode)
}

func TestSchedulerPartialFailurePersistsValidTaskAndKeepsConfigRetryable(t *testing.T) {
	repo := &terminalSyncRepo{lockedSyncRepo: &lockedSyncRepo{fakeSyncRepo: newFakeSyncRepo()}}
	config := &ldaps.LdapSyncConfig{ID: "config-1", OrganizationID: "org-1", LdapID: "ldap-1"}
	result := &ldaps.LdapSyncResult{UsersSynced: 3, UsersCreated: 1, UsersUpdated: 1, UsersFailed: 1}
	ctx, _ := expiredLDAPSyncContext()
	startedAt := time.Now()

	finalizeScheduledSync(ctx, repo, config, "task-1", startedAt, result, nil)

	_, _, completed, completeScopes, created, createScopes := repo.snapshot()
	assert.Equal(t, []string{""}, completed, "per-user failures preserve the existing idle/next-run retry semantics")
	require.Len(t, completeScopes, 1)
	assert.Equal(t, tenantctx.TenantFilterSystem, completeScopes[0].Mode)
	require.Len(t, created, 1, "terminal task persistence must not use the expired execution context")
	assert.Equal(t, "failed", created[0].Status)
	assert.Equal(t, 1, created[0].UsersFailed)
	assert.Contains(t, created[0].ErrorMessage, "1")
	require.NotNil(t, created[0].CompletedAt)
	require.Len(t, createScopes, 1)
	assert.Equal(t, tenantctx.TenantFilterSystem, createScopes[0].Mode)
}

func TestSyncUsersStopsAfterCanceledUserLookup(t *testing.T) {
	ctrl := gomock.NewController(t)
	userRepo := usersmock.NewMockRepository(ctrl)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	userRepo.EXPECT().GetByUsername(gomock.Any(), "org-1", "alice").DoAndReturn(
		func(context.Context, string, string) (*users.User, error) {
			cancel()
			return nil, context.Canceled
		})
	svc := NewService(nil, nil, userRepo)

	err := svc.syncUsers(ctx, &ldaps.Ldap{OrganizationID: "org-1"}, []*ldapEntry{{Username: "alice"}}, &ldaps.LdapSyncResult{})

	require.ErrorIs(t, err, context.Canceled)
}

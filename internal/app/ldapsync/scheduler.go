package ldapsync

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/guliangiam/guliangiam/internal/domain/ldaps"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// Scheduler runs periodic LDAP sync based on due configs.
type Scheduler struct {
	service  *Service
	interval time.Duration
	locks    LockProvider
	stopCh   chan struct{}
}

// NewScheduler creates a new LDAP sync scheduler. When locks is nil a no-op
// provider is used (single-replica deployments and tests).
func NewScheduler(service *Service, interval time.Duration, locks LockProvider) *Scheduler {
	if locks == nil {
		locks = noopLockProvider{}
	}
	return &Scheduler{
		service:  service,
		interval: interval,
		locks:    locks,
		stopCh:   make(chan struct{}),
	}
}

// Run starts the scheduler loop. Blocks until Stop is called.
func (s *Scheduler) Run() {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.tick()
		}
	}
}

// Stop signals the scheduler to stop.
func (s *Scheduler) Stop() {
	close(s.stopCh)
}

// tick checks for due sync configs and executes them.
func (s *Scheduler) tick() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// ldap_sync_configs/ldap_sync_tasks are FORCE RLS. A background context has
	// no tenant scope, so the pool's PrepareConn hook would fail closed (member
	// role + NULL org) and ListDueSyncConfigs would silently return zero rows.
	// The scheduler is a trusted cross-tenant component: run under System scope.
	ctx = tenantctx.System(ctx)

	configs, err := s.service.syncRepo.ListDueSyncConfigs(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "LDAP scheduler: failed to list due configs", "error", err)
		return
	}

	for _, config := range configs {
		if !config.Enabled {
			continue
		}

		// DB-061: without a cross-process lock every replica would sync the same
		// directory concurrently. The lock is per config and held for the whole
		// execution, not per transaction.
		release, acquired, lockErr := s.locks.TryLock(ctx, ldapSyncConfigLockKey(config.ID))
		if lockErr != nil {
			slog.ErrorContext(ctx, "LDAP scheduler: cannot acquire lock",
				"config_id", config.ID,
				"error", lockErr,
			)
			continue
		}
		if !acquired {
			slog.InfoContext(ctx, "LDAP scheduler: config is being synced by another instance",
				"config_id", config.ID,
			)
			continue
		}
		s.runConfigLocked(ctx, config, release)
	}
}

// runConfigLocked executes one due config while holding its lock.
func (s *Scheduler) runConfigLocked(ctx context.Context, config *ldaps.LdapSyncConfig, release func(context.Context) error) {
	defer releaseLDAPSyncLock(config.ID, release)

	slog.InfoContext(ctx, "LDAP scheduler: executing scheduled sync",
		"config_id", config.ID,
		"ldap_id", config.LdapID,
	)

	// Create sync task
	taskID, err := newUUID()
	if err != nil {
		slog.ErrorContext(ctx, "LDAP scheduler: generate task ID", "error", err)
		return
	}

	now := time.Now()

	// Mark config as running
	if err := s.service.syncRepo.MarkSyncRunning(ctx, config.ID); err != nil {
		slog.ErrorContext(ctx, "LDAP scheduler: cannot mark sync running",
			"config_id", config.ID,
			"error", err,
		)
		return
	}

	// Execute sync. Terminal writes use a fresh, bounded System context below:
	// this tick context may have expired while the directory was unreachable.
	result, err := s.service.executeSync(ctx, config)
	finalizeScheduledSync(ctx, s.service.syncRepo, config, taskID, now, result, err)
}

func finalizeScheduledSync(executionCtx context.Context, repo ldaps.SyncRepository, config *ldaps.LdapSyncConfig, taskID string, startedAt time.Time, result *ldaps.LdapSyncResult, execErr error) {
	finalizeCtx, cancel := context.WithTimeout(context.Background(), ldapSyncFinalizeTimeout)
	defer cancel()
	finalizeCtx = tenantctx.System(finalizeCtx)

	syncErr := ""
	if execErr != nil {
		syncErr = execErr.Error()
		slog.ErrorContext(executionCtx, "LDAP scheduler: sync failed", "config_id", config.ID, "error", execErr)
	}
	if markErr := repo.MarkSyncComplete(finalizeCtx, config.ID, syncErr); markErr != nil {
		slog.WarnContext(executionCtx, "LDAP scheduler: mark sync complete", "config_id", config.ID, "error", markErr)
	}
	if execErr != nil {
		return
	}

	task := ldapSyncTaskFromResult(taskID, config, result, "scheduled", &startedAt)
	if createErr := repo.CreateSyncTask(finalizeCtx, task); createErr != nil {
		slog.WarnContext(executionCtx, "LDAP scheduler: persist sync task failed", "config_id", config.ID, "task_id", taskID, "error", createErr)
	}
}

func newUUID() (string, error) {
	return uuid.V7Generator{}.NewString()
}

func ldapSyncTaskFromResult(id string, config *ldaps.LdapSyncConfig, result *ldaps.LdapSyncResult, triggerType string, startedAt *time.Time) *ldaps.LdapSyncTask {
	completedAt := time.Now()
	status := "succeeded"
	if result.UsersFailed > 0 {
		// The schema has no partial state. Keep the run retryable at config
		// level (idle), but represent the task truthfully as failed.
		status = "failed"
	}
	errorMessage := ""
	if result.UsersFailed > 0 {
		errorMessage = fmt.Sprintf("LDAP sync completed with %d failed users", result.UsersFailed)
	}
	return &ldaps.LdapSyncTask{
		ID:             id,
		OrganizationID: config.OrganizationID,
		LdapID:         config.LdapID,
		ConfigID:       config.ID,
		Status:         status,
		ErrorMessage:   errorMessage,
		TriggerType:    triggerType,
		UsersSynced:    result.UsersSynced,
		UsersCreated:   result.UsersCreated,
		UsersUpdated:   result.UsersUpdated,
		UsersFailed:    result.UsersFailed,
		GroupsSynced:   result.GroupsSynced,
		GroupsCreated:  result.GroupsCreated,
		StartedAt:      startedAt,
		CompletedAt:    &completedAt,
	}
}

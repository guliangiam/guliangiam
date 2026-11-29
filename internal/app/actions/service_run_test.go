package actions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/actions"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	runOrgID     = "11111111-1111-1111-1111-111111111111"
	runActionID  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	runActorID   = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	runFixedTime = "2026-11-28T10:30:00.000Z"
)

type runRepository struct {
	domain.Repository

	action     *domain.Action
	version    *domain.ActionVersion
	versionErr error
	created    []*domain.ExecutionLog
	updates    []domain.UpdateExecutionLogCommand
}

func (r *runRepository) Get(_ context.Context, actionID, organizationID string) (*domain.Action, error) {
	if r.action == nil || r.action.ID != actionID || r.action.OrganizationID != organizationID {
		return nil, sql.ErrNoRows
	}
	return r.action, nil
}

func (r *runRepository) GetLatestVersion(_ context.Context, actionID, organizationID string) (*domain.ActionVersion, error) {
	if r.versionErr != nil {
		return nil, r.versionErr
	}
	if r.version == nil || r.version.ActionID != actionID || r.action.OrganizationID != organizationID {
		return nil, sql.ErrNoRows
	}
	return r.version, nil
}

func (r *runRepository) CreateExecutionLog(_ context.Context, log *domain.ExecutionLog) error {
	cp := *log
	cp.Input = append(json.RawMessage(nil), log.Input...)
	r.created = append(r.created, &cp)
	return nil
}

func (r *runRepository) UpdateExecutionLog(_ context.Context, cmd domain.UpdateExecutionLogCommand) error {
	cp := cmd
	cp.Output = append(json.RawMessage(nil), cmd.Output...)
	r.updates = append(r.updates, cp)
	return nil
}

type runRecordsRepository struct {
	domainrecords.Repository
	created []*domainrecords.Record
}

func (r *runRecordsRepository) Create(_ context.Context, record *domainrecords.Record) error {
	r.created = append(r.created, record)
	return nil
}

type runOutboxRepository struct {
	domainoutbox.Repository
	events []*domainoutbox.OutboxEvent
}

func (r *runOutboxRepository) Enqueue(_ context.Context, event *domainoutbox.OutboxEvent) error {
	r.events = append(r.events, event)
	return nil
}

type runUnitOfWork struct {
	appuow.UnitOfWork
	repo    domain.Repository
	records *runRecordsRepository
	outbox  *runOutboxRepository
}

func (u *runUnitOfWork) Actions() domain.Repository { return u.repo }
func (u *runUnitOfWork) Records() domainrecords.Repository {
	return u.records
}
func (u *runUnitOfWork) Outbox() domainoutbox.Repository { return u.outbox }
func (u *runUnitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func newRunFixture(code string) (Service, *runRepository, *runUnitOfWork) {
	repo := &runRepository{
		action: &domain.Action{
			ID:             runActionID,
			OrganizationID: runOrgID,
			Name:           "manual-run",
			TriggerType:    domain.TriggerPreLogin,
			Status:         domain.ActionStatusActive,
			Revision:       1,
		},
		version: &domain.ActionVersion{
			ID:       "version-1",
			ActionID: runActionID,
			Version:  7,
			Code:     code,
		},
	}
	uow := &runUnitOfWork{
		repo:    repo,
		records: &runRecordsRepository{},
		outbox:  &runOutboxRepository{},
	}
	fixedTime := time.Date(2026, 11, 28, 10, 30, 0, 0, time.UTC)
	svc := NewService(uow, &stubUUIDClock{}, &stubUUIDClock{NowVal: fixedTime})
	return svc, repo, uow
}

func runContext() context.Context {
	return WithActorID(context.Background(), runActorID)
}

func assertRunAudit(t *testing.T, uow *runUnitOfWork, event string, version int) {
	t.Helper()
	require.Len(t, uow.records.created, 1)
	require.Len(t, uow.outbox.events, 1)
	record := uow.records.created[0]
	assert.Equal(t, runOrgID, record.OrganizationID)
	assert.Equal(t, runActorID, record.ActorID)
	assert.Equal(t, event, record.Action)
	assert.Equal(t, "action", record.ResourceType)
	assert.Equal(t, runActionID, record.ResourceID)
	outboxEvent := uow.outbox.events[0]
	assert.Equal(t, event, outboxEvent.EventType)
	assert.Equal(t, "action", outboxEvent.AggregateType)
	assert.Equal(t, runActionID, outboxEvent.AggregateID)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(outboxEvent.Payload, &payload))
	assert.Equal(t, runActionID, payload["action_id"])
	assert.Equal(t, float64(version), payload["version"])
	assert.Equal(t, "pre_login", payload["trigger_type"])
	assert.NotContains(t, payload, "input")
	assert.NotContains(t, payload, "output")
}

func TestServiceRun_ActiveActionExecutesAndRecordsLifecycle(t *testing.T) {
	svc, repo, uow := newRunFixture(fxEchoBack)
	input := json.RawMessage(`{"subject":"alice"}`)

	result, err := svc.Run(runContext(), runOrgID, runActionID, input)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, "id-1", result.ID)
	assert.Equal(t, runActionID, result.ActionID)
	assert.Equal(t, 7, result.Version)
	assert.Equal(t, string(ExecStatusSuccess), result.Status)
	assert.JSONEq(t, string(input), string(result.Input))
	assert.JSONEq(t, string(input), string(result.Output))
	assert.Nil(t, result.Error)
	assert.Equal(t, runFixedTime, result.CreatedAt)
	require.NotNil(t, result.ExecutedAt)
	require.Len(t, repo.created, 1)
	assert.Equal(t, ExecStatusPending, repo.created[0].Status)
	assert.Equal(t, 7, repo.created[0].Version)
	require.Len(t, repo.updates, 2)
	assert.Equal(t, ExecStatusRunning, repo.updates[0].Status)
	assert.Equal(t, ExecStatusSuccess, repo.updates[1].Status)
	assert.Equal(t, "id-1", repo.updates[0].LogID)
	assert.Equal(t, "id-1", repo.updates[1].LogID)
	assertRunAudit(t, uow, "actions.execution.succeeded", 7)
}

func TestServiceRun_EmptyInputDefaultsToObject(t *testing.T) {
	svc, repo, uow := newRunFixture(fxEchoIdle)

	result, err := svc.Run(runContext(), runOrgID, runActionID, nil)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, string(ExecStatusSuccess), result.Status)
	assert.JSONEq(t, `{}`, string(result.Input))
	require.Len(t, repo.created, 1)
	assert.JSONEq(t, `{}`, string(repo.created[0].Input))
	assertRunAudit(t, uow, "actions.execution.succeeded", 7)
}

func TestServiceRun_ExecutionFailureIsRecordedAndAudited(t *testing.T) {
	cases := []struct {
		name string
		code string
	}{
		{name: "guest deny", code: fxDenyGuest},
		{name: "guest trap", code: fxUnreachable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, uow := newRunFixture(tc.code)

			result, err := svc.Run(runContext(), runOrgID, runActionID, json.RawMessage(`{}`))

			require.NoError(t, err)
			require.NotNil(t, result)
			assert.Equal(t, string(ExecStatusFailed), result.Status)
			require.NotNil(t, result.Error)
			assert.NotEmpty(t, *result.Error)
			require.Len(t, repo.created, 1)
			require.Len(t, repo.updates, 2)
			assert.Equal(t, ExecStatusRunning, repo.updates[0].Status)
			assert.Equal(t, ExecStatusFailed, repo.updates[1].Status)
			assertRunAudit(t, uow, "actions.execution.failed", 7)
		})
	}
}

func TestServiceRun_MissingVersionReturnsFailedExecution(t *testing.T) {
	svc, repo, uow := newRunFixture(fxEchoIdle)
	repo.version = nil

	result, err := svc.Run(runContext(), runOrgID, runActionID, json.RawMessage(`{}`))

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, string(ExecStatusFailed), result.Status)
	assert.Zero(t, result.Version)
	require.NotNil(t, result.Error)
	require.Len(t, repo.created, 1)
	assert.Equal(t, ExecStatusFailed, repo.created[0].Status)
	assertRunAudit(t, uow, "actions.execution.failed", 0)
}

func TestServiceRun_InactiveActionDoesNotExecute(t *testing.T) {
	svc, repo, uow := newRunFixture(fxEchoIdle)
	repo.action.Status = domain.ActionStatusDraft

	result, err := svc.Run(runContext(), runOrgID, runActionID, json.RawMessage(`{}`))

	assert.Nil(t, result)
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
	assert.Empty(t, repo.created)
	assert.Empty(t, repo.updates)
	assert.Empty(t, uow.records.created)
	assert.Empty(t, uow.outbox.events)
}

func TestServiceRun_InvalidJSONDoesNotCreateExecution(t *testing.T) {
	svc, repo, uow := newRunFixture(fxEchoIdle)

	result, err := svc.Run(runContext(), runOrgID, runActionID, json.RawMessage(`{"broken":`))

	assert.Nil(t, result)
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
	assert.Empty(t, repo.created)
	assert.Empty(t, repo.updates)
	assert.Empty(t, uow.records.created)
	assert.Empty(t, uow.outbox.events)
}

func TestServiceRun_DefaultExecutorDeniesEgress(t *testing.T) {
	svc, _, _ := newRunFixture(fxEchoIdle)
	executor, ok := svc.Executor.(*WASMExecutor)
	require.True(t, ok)
	_, err := executor.Proxy.Get(context.Background(), "https://example.com/")
	require.True(t, errors.Is(err, ErrProxyDenied), "default executor proxy must deny egress, got %v", err)
}

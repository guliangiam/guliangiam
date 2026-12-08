package mock

import (
	"context"
	"errors"
	"testing"

	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestAuditUOWRepositoriesAreStableAndIsolated(t *testing.T) {
	ctx := context.Background()
	uow := &AuditUOW{}
	other := &AuditUOW{}
	record := &domainrecords.Record{ID: "record-stable"}
	event := &domainoutbox.OutboxEvent{ID: "event-stable"}

	records := uow.Records()
	outbox := uow.Outbox()
	require.Same(t, records, uow.Records())
	require.Same(t, outbox, uow.Outbox())
	assert.NotSame(t, records, other.Records())
	assert.NotSame(t, outbox, other.Outbox())

	require.NoError(t, uow.Records().Create(ctx, record))
	require.NoError(t, uow.Outbox().Enqueue(ctx, event))
	assert.Empty(t, other.Records().(*RecordingRecords).snapshot())
	assert.Empty(t, other.Outbox().(*RecordingOutbox).snapshot())
}

func TestAuditUOWFallbackRepositoriesAreStable(t *testing.T) {
	ctx := context.Background()
	uow := &AuditUOW{}
	var nilRecords domainrecords.Repository
	var typedNilRecords *RecordingRecords
	var nilOutbox domainoutbox.Repository
	var typedNilOutbox *RecordingOutbox
	record := &domainrecords.Record{ID: "record-fallback"}
	event := &domainoutbox.OutboxEvent{ID: "event-fallback"}

	records := uow.RecordsOrNoop(nilRecords)
	outbox := uow.OutboxOrNoop(nilOutbox)
	require.Same(t, records, uow.RecordsOrNoop(typedNilRecords))
	require.Same(t, outbox, uow.OutboxOrNoop(typedNilOutbox))
	require.NoError(t, records.Create(ctx, record))
	require.NoError(t, outbox.Enqueue(ctx, event))
	assert.Equal(t, []*domainrecords.Record{record}, uow.AuditRecords())
	assert.Equal(t, []*domainoutbox.OutboxEvent{event}, uow.AuditEvents())
}

func TestAuditUOWPreservesProvidedRepositories(t *testing.T) {
	uow := &AuditUOW{}
	records := &RecordingRecords{}
	outbox := &RecordingOutbox{}

	assert.Same(t, records, uow.RecordsOrNoop(records))
	assert.Same(t, outbox, uow.OutboxOrNoop(outbox))
}

func TestAuditUOWFallbackErrorsCanBeInjectedAndReset(t *testing.T) {
	ctx := context.Background()
	uow := &AuditUOW{}
	record := &domainrecords.Record{ID: "record-error"}
	event := &domainoutbox.OutboxEvent{ID: "event-error"}
	writeErr := errors.New("audit write failed")

	uow.SetAuditRecordsError(writeErr)
	uow.SetAuditOutboxError(writeErr)
	assert.ErrorIs(t, uow.RecordsOrNoop(nil).Create(ctx, record), writeErr)
	assert.ErrorIs(t, uow.OutboxOrNoop(nil).Enqueue(ctx, event), writeErr)
	assert.ErrorIs(t, uow.OutboxOrNoop(nil).EnqueueBatch(ctx, []*domainoutbox.OutboxEvent{event}), writeErr)

	uow.SetAuditRecordsError(nil)
	uow.SetAuditOutboxError(nil)
	assert.NoError(t, uow.RecordsOrNoop(nil).Create(ctx, record))
	assert.NoError(t, uow.OutboxOrNoop(nil).Enqueue(ctx, event))
}

func TestAuditUnitOfWorkCapturesWritesAndFailures(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := NewAuditUnitOfWork(ctrl)
	record := &domainrecords.Record{ID: "record-1"}
	event := &domainoutbox.OutboxEvent{ID: "event-1"}

	require.NoError(t, uow.Records().Create(context.Background(), record))
	require.NoError(t, uow.Outbox().Enqueue(context.Background(), event))
	assert.Equal(t, []*domainrecords.Record{record}, uow.AuditRecords())
	assert.Equal(t, []*domainoutbox.OutboxEvent{event}, uow.AuditEvents())

	writeErr := errors.New("audit write failed")
	uow.SetAuditRecordsError(writeErr)
	uow.SetAuditOutboxError(writeErr)
	assert.ErrorIs(t, uow.Records().Create(context.Background(), record), writeErr)
	assert.ErrorIs(t, uow.Outbox().Enqueue(context.Background(), event), writeErr)
	assert.ErrorIs(t, uow.Outbox().EnqueueBatch(context.Background(), []*domainoutbox.OutboxEvent{event}), writeErr)
}

func TestAuditAuthUnitOfWorkCapturesWritesAndFailures(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := NewAuditAuthUnitOfWork(ctrl)
	record := &domainrecords.Record{ID: "record-1"}
	event := &domainoutbox.OutboxEvent{ID: "event-1"}

	require.NoError(t, uow.Records().Create(context.Background(), record))
	require.NoError(t, uow.Outbox().Enqueue(context.Background(), event))
	assert.Equal(t, []*domainrecords.Record{record}, uow.AuditRecords())
	assert.Equal(t, []*domainoutbox.OutboxEvent{event}, uow.AuditEvents())

	writeErr := errors.New("audit write failed")
	uow.SetAuditRecordsError(writeErr)
	uow.SetAuditOutboxError(writeErr)
	assert.ErrorIs(t, uow.Records().Create(context.Background(), record), writeErr)
	assert.ErrorIs(t, uow.Outbox().Enqueue(context.Background(), event), writeErr)
}

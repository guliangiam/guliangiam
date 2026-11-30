package audit

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	domainuow "github.com/guliangiam/guliangiam/internal/domain/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/requestmeta"
)

type captureRecords struct {
	domainrecords.Repository
	created   []*domainrecords.Record
	createErr error
}

func (r *captureRecords) Create(_ context.Context, record *domainrecords.Record) error {
	r.created = append(r.created, record)
	return r.createErr
}

type captureOutbox struct {
	domainoutbox.Repository
	events     []*domainoutbox.OutboxEvent
	enqueueErr error
}

func (r *captureOutbox) Enqueue(_ context.Context, event *domainoutbox.OutboxEvent) error {
	r.events = append(r.events, event)
	return r.enqueueErr
}

type captureUOW struct {
	domainuow.UnitOfWork
	records domainrecords.Repository
	outbox  domainoutbox.Repository
}

func (u *captureUOW) Records() domainrecords.Repository { return u.records }
func (u *captureUOW) Outbox() domainoutbox.Repository   { return u.outbox }

type fixedAuditClock struct{ now time.Time }

func (c fixedAuditClock) Now() time.Time { return c.now }

type nilAuditClock struct{}

func (*nilAuditClock) Now() time.Time { return time.Now() }

type gomockShapeUOW struct {
	*captureUOW
	isgomock bool
}

func embedForTest(c clock.Clock, tx domainuow.UnitOfWork, payload map[string]any) error {
	return EmbedAuditEvent(
		c, tx, context.Background(),
		"", "", "", "", "",
		"org-1", "actor-1", "x", "x", "x",
		"x", "x", payload,
	)
}

func TestEmbedAuditEventMapsEveryField(t *testing.T) {
	records := &captureRecords{}
	outbox := &captureOutbox{}
	uow := &captureUOW{records: records, outbox: outbox}

	err := EmbedAuditEvent(
		clock.SystemClock{}, uow, context.Background(),
		"1.2.3.4", "test-agent", "management", "req-1", "trace-1",
		"org-1", "actor-1", "user.created", "user", "user-1",
		"user", "user.created",
		map[string]any{"source": "test"},
	)
	require.NoError(t, err)
	require.Len(t, records.created, 1)
	require.Len(t, outbox.events, 1)

	record := records.created[0]
	assert.Equal(t, "org-1", record.OrganizationID)
	assert.Equal(t, "actor-1", record.ActorID)
	assert.Equal(t, "user.created", record.Action)
	assert.Equal(t, "user", record.ResourceType)
	assert.Equal(t, "user-1", record.ResourceID)
	assert.Equal(t, "1.2.3.4", record.IP)
	assert.Equal(t, "test-agent", record.UserAgent)
	assert.Equal(t, "management", record.Surface)
	assert.Equal(t, "req-1", record.RequestID)
	assert.Equal(t, "trace-1", record.TraceID)
	assert.Equal(t, map[string]any{"source": "test"}, record.Metadata)
	assert.NotEmpty(t, record.ID)
	assert.False(t, record.CreatedAt.IsZero())

	event := outbox.events[0]
	require.NotNil(t, event.OrganizationID)
	assert.Equal(t, "org-1", *event.OrganizationID)
	assert.Equal(t, "user", event.AggregateType)
	assert.Equal(t, "user-1", event.AggregateID)
	assert.Equal(t, "user.created", event.EventType)
	assert.Equal(t, 1, event.EventVersion)
	assert.Contains(t, string(event.Payload), `"source":"test"`)
}

func TestEmbedAuditEventUsesInjectedClockForRecordAndOutbox(t *testing.T) {
	records := &captureRecords{}
	outbox := &captureOutbox{}
	fixed := time.Date(2020, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+8", 8*60*60))

	err := embedForTest(fixedAuditClock{now: fixed}, &captureUOW{records: records, outbox: outbox}, map[string]any{"k": "v"})
	require.NoError(t, err)
	require.Len(t, records.created, 1)
	require.Len(t, outbox.events, 1)
	assert.Equal(t, fixed.UTC(), records.created[0].CreatedAt)
	assert.Equal(t, fixed.UTC(), outbox.events[0].AvailableAt)
	assert.Equal(t, records.created[0].CreatedAt, outbox.events[0].AvailableAt)
}

func TestEmbedAuditEventPropagatesRepositoryFailures(t *testing.T) {
	writeErr := errors.New("audit write failed")
	t.Run("record failure prevents outbox", func(t *testing.T) {
		records := &captureRecords{createErr: writeErr}
		outbox := &captureOutbox{}

		err := embedForTest(clock.SystemClock{}, &captureUOW{records: records, outbox: outbox}, map[string]any{})
		require.ErrorIs(t, err, writeErr)
		assert.Len(t, records.created, 1)
		assert.Empty(t, outbox.events)
	})
	t.Run("outbox failure propagates", func(t *testing.T) {
		records := &captureRecords{}
		outbox := &captureOutbox{enqueueErr: writeErr}

		err := embedForTest(clock.SystemClock{}, &captureUOW{records: records, outbox: outbox}, map[string]any{})
		require.ErrorIs(t, err, writeErr)
		assert.Len(t, records.created, 1)
		assert.Len(t, outbox.events, 1)
	})
}

func TestEmbedAuditEventFallsBackToBuiltInOrganization(t *testing.T) {
	records := &captureRecords{}
	outbox := &captureOutbox{}
	uow := &captureUOW{records: records, outbox: outbox}

	err := EmbedAuditEvent(
		clock.SystemClock{}, uow, context.Background(),
		"", "", "management", "", "",
		"", "", "org.created", "organization", "org-1",
		"organization", "org.created",
		map[string]any{},
	)
	require.NoError(t, err)

	const builtInOrgUUID = "01a0ea76-0c00-7000-8000-000000000001"
	assert.Equal(t, builtInOrgUUID, records.created[0].OrganizationID)
	assert.Equal(t, builtInOrgUUID, *outbox.events[0].OrganizationID)
}

func TestEmbedAuditEventRequiresClockAndRepositories(t *testing.T) {
	tests := []struct {
		name string
		c    clock.Clock
		tx   domainuow.UnitOfWork
	}{
		{name: "nil clock", tx: &captureUOW{records: &captureRecords{}, outbox: &captureOutbox{}}},
		{name: "typed nil clock", c: (*nilAuditClock)(nil), tx: &captureUOW{records: &captureRecords{}, outbox: &captureOutbox{}}},
		{name: "nil transaction", c: clock.SystemClock{}},
		{name: "typed nil transaction", c: clock.SystemClock{}, tx: (*captureUOW)(nil)},
		{name: "nil records repository", c: clock.SystemClock{}, tx: &captureUOW{outbox: &captureOutbox{}}},
		{name: "typed nil records repository", c: clock.SystemClock{}, tx: &captureUOW{records: (*captureRecords)(nil), outbox: &captureOutbox{}}},
		{name: "nil outbox repository", c: clock.SystemClock{}, tx: &captureUOW{records: &captureRecords{}}},
		{name: "typed nil outbox repository", c: clock.SystemClock{}, tx: &captureUOW{records: &captureRecords{}, outbox: (*captureOutbox)(nil)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var err error
			require.NotPanics(t, func() { err = embedForTest(tt.c, tt.tx, map[string]any{}) })
			require.Error(t, err)
			assert.Equal(t, apperrors.CodeInternal, apperrors.FromError(err).Code)
		})
	}
}

func TestEmbedAuditEventWritesThroughGomockShapeWithoutBypass(t *testing.T) {
	records := &captureRecords{}
	outbox := &captureOutbox{}
	uow := &gomockShapeUOW{
		captureUOW: &captureUOW{records: records, outbox: outbox},
		isgomock:   true,
	}

	require.NoError(t, embedForTest(clock.SystemClock{}, uow, map[string]any{}))
	require.Len(t, records.created, 1)
	require.Len(t, outbox.events, 1)

	writeErr := errors.New("audit write failed")
	records.createErr = writeErr
	outbox.events = nil
	err := embedForTest(clock.SystemClock{}, uow, map[string]any{})
	require.ErrorIs(t, err, writeErr)
	assert.Len(t, records.created, 2)
	assert.Empty(t, outbox.events)
}

func TestEmbedAuditEventIDGenerationFailuresPreventWrites(t *testing.T) {
	original := randomRecordID
	t.Cleanup(func() { randomRecordID = original })
	idErr := errors.New("UUID generation failed")

	t.Run("record ID failure prevents all writes", func(t *testing.T) {
		records := &captureRecords{}
		outbox := &captureOutbox{}
		calls := 0
		randomRecordID = func() (string, error) {
			calls++
			return "", idErr
		}

		err := embedForTest(clock.SystemClock{}, &captureUOW{records: records, outbox: outbox}, map[string]any{})
		require.ErrorIs(t, err, idErr)
		assert.Equal(t, apperrors.CodeInternal, apperrors.FromError(err).Code)
		assert.Equal(t, 1, calls)
		assert.Empty(t, records.created)
		assert.Empty(t, outbox.events)
	})

	t.Run("outbox ID failure prevents outbox write", func(t *testing.T) {
		records := &captureRecords{}
		outbox := &captureOutbox{}
		calls := 0
		randomRecordID = func() (string, error) {
			calls++
			if calls == 1 {
				return "record-1", nil
			}
			return "", idErr
		}

		err := embedForTest(clock.SystemClock{}, &captureUOW{records: records, outbox: outbox}, map[string]any{})
		require.ErrorIs(t, err, idErr)
		assert.Equal(t, apperrors.CodeInternal, apperrors.FromError(err).Code)
		assert.Equal(t, 2, calls)
		assert.Len(t, records.created, 1)
		assert.Empty(t, outbox.events)
	})
}

func TestEmbedAuditEventMarshalErrorFailsBeforeWrites(t *testing.T) {
	records := &captureRecords{}
	outbox := &captureOutbox{}
	uow := &captureUOW{records: records, outbox: outbox}

	err := embedForTest(clock.SystemClock{}, uow, map[string]any{"bad": make(chan int)})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInternal, apperrors.FromError(err).Code)
	var unsupported *json.UnsupportedTypeError
	assert.True(t, errors.As(err, &unsupported))
	assert.Empty(t, records.created)
	assert.Empty(t, outbox.events)
}

// An application-layer caller passes no request metadata; the values stamped by
// the transport middleware on ctx must fill the blanks.
func TestEmbedAuditEventBackfillsRequestMetadata(t *testing.T) {
	records := &captureRecords{}
	uow := &captureUOW{records: records, outbox: &captureOutbox{}}
	ctx := requestmeta.With(context.Background(), requestmeta.Metadata{
		IP:        "203.0.113.7",
		UserAgent: "agent/1.0",
		Surface:   "management",
		RequestID: "req-1",
		TraceID:   "trace-1",
	})

	err := EmbedAuditEvent(
		clock.SystemClock{}, uow, ctx,
		"", "", "", "", "",
		"org-1", "actor-1", "application.created", "application", "app-1",
		"application", "application.created",
		map[string]any{},
	)
	require.NoError(t, err)
	require.Len(t, records.created, 1)

	record := records.created[0]
	assert.Equal(t, "203.0.113.7", record.IP)
	assert.Equal(t, "agent/1.0", record.UserAgent)
	assert.Equal(t, "management", record.Surface)
	assert.Equal(t, "req-1", record.RequestID)
	assert.Equal(t, "trace-1", record.TraceID)
}

// Explicit values always win: a protocol event that names its own surface must
// not be relabelled by the ambient request metadata.
func TestEmbedAuditEventKeepsExplicitMetadata(t *testing.T) {
	records := &captureRecords{}
	uow := &captureUOW{records: records, outbox: &captureOutbox{}}
	ctx := requestmeta.With(context.Background(), requestmeta.Metadata{
		IP:        "203.0.113.7",
		UserAgent: "agent/1.0",
		Surface:   "management",
		RequestID: "req-1",
		TraceID:   "trace-1",
	})

	err := EmbedAuditEvent(
		clock.SystemClock{}, uow, ctx,
		"1.2.3.4", "explicit-agent", "protocol", "req-explicit", "trace-explicit",
		"org-1", "actor-1", "oidc.login", "session", "session-1",
		"session", "oidc.login",
		map[string]any{},
	)
	require.NoError(t, err)
	require.Len(t, records.created, 1)

	record := records.created[0]
	assert.Equal(t, "1.2.3.4", record.IP)
	assert.Equal(t, "explicit-agent", record.UserAgent)
	assert.Equal(t, "protocol", record.Surface)
	assert.Equal(t, "req-explicit", record.RequestID)
	assert.Equal(t, "trace-explicit", record.TraceID)
}

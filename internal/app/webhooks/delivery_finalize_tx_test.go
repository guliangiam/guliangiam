package webhooks

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	recordsdomain "github.com/guliangiam/guliangiam/internal/domain/records"
	eventdomain "github.com/guliangiam/guliangiam/internal/domain/webhookevents"
	webhookdomain "github.com/guliangiam/guliangiam/internal/domain/webhooks"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformoutbox "github.com/guliangiam/guliangiam/internal/platform/outbox"
)

// journalEventRepo stages updates per transaction and applies them on commit
// only, so a callback that returns an error cannot leak writes into the ledger
// — the rollback property Postgres gives and the shared mock lacks.
type journalEventRepo struct {
	eventdomain.Repository
	rows   map[string]eventdomain.WebhookEvent
	staged map[string]eventdomain.WebhookEvent
}

func (r *journalEventRepo) begin() { r.staged = map[string]eventdomain.WebhookEvent{} }

func (r *journalEventRepo) commit() {
	for id, event := range r.staged {
		r.rows[id] = event
	}
}

func (r *journalEventRepo) GetByID(_ context.Context, id string) (*eventdomain.WebhookEvent, error) {
	event, ok := r.rows[id]
	if !ok {
		return nil, apperrors.NewNotFound("event not found")
	}
	return &event, nil
}

func (r *journalEventRepo) Update(_ context.Context, event *eventdomain.WebhookEvent) error {
	if _, ok := r.rows[event.ID]; !ok {
		return apperrors.NewNotFound("event not found")
	}
	r.staged[event.ID] = *event
	return nil
}

type failingRecordsRepo struct {
	recordsdomain.Repository
	err     error
	created []*recordsdomain.Record
}

func (r *failingRecordsRepo) Create(_ context.Context, record *recordsdomain.Record) error {
	r.created = append(r.created, record)
	return r.err
}

// finalizeTxBinder runs every handler transaction as begin/commit-or-discard and
// exposes the injected audit backend.
type finalizeTxBinder struct {
	*testUnitOfWork
	events  *journalEventRepo
	records *failingRecordsRepo
}

func (u *finalizeTxBinder) WebhookEvents() eventdomain.Repository { return u.events }
func (u *finalizeTxBinder) Records() recordsdomain.Repository     { return u.records }

func (u *finalizeTxBinder) WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx appuow.UnitOfWork) error) error {
	u.events.begin()
	if err := fn(ctx, u); err != nil {
		return err
	}
	u.events.commit()
	return nil
}

func newFinalizeFixture(auditErr error) (*finalizeTxBinder, *failingRecordsRepo) {
	events := &journalEventRepo{rows: map[string]eventdomain.WebhookEvent{
		"evt-1": {ID: "evt-1", WebhookID: "wh-1", EventType: "user.created", Status: "pending", CreatedAt: time.Now(), UpdatedAt: time.Now()},
	}}
	records := &failingRecordsRepo{err: auditErr}
	return &finalizeTxBinder{
		testUnitOfWork: &testUnitOfWork{webhookRepo: &mockWebhookRepo{
			webhooks: []*webhookdomain.Webhook{{ID: "wh-1", OrganizationID: "org-9", IsEnabled: false, URL: "https://example.com/hook"}},
		}},
		events:  events,
		records: records,
	}, records
}

// BE-024 regression: the terminal ledger write must not be hostage to the audit
// row. A disabled webhook is a permanent delivery failure; if the audit backend
// is unavailable the ledger still has to leave pending.
func TestDeliveryOutbox_AuditOutageKeepsFailedTerminalStatus(t *testing.T) {
	uow, records := newFinalizeFixture(apperrors.NewInternal("audit store unavailable"))
	h := NewDeliveryOutboxHandler(uow, nil, nil)

	err := h.Handle(context.Background(), deliveryTestItem(0, 5))
	require.Error(t, err)
	assert.True(t, platformoutbox.IsPermanent(err), "the delivery verdict must stay permanent")
	assert.Equal(t, "failed", uow.events.rows["evt-1"].Status)
	require.Len(t, records.created, 1)
	assert.Equal(t, "webhook_event.failed", records.created[0].Action)
}

// Counterpart: when the audit backend works, both facts persist and the ledger
// keeps the same terminal status (guards the split against losing the audit).
func TestDeliveryOutbox_HealthyAuditStillRecordsFailure(t *testing.T) {
	uow, records := newFinalizeFixture(nil)
	h := NewDeliveryOutboxHandler(uow, nil, nil)

	err := h.Handle(context.Background(), deliveryTestItem(0, 5))
	require.Error(t, err)
	assert.Equal(t, "failed", uow.events.rows["evt-1"].Status)
	require.Len(t, records.created, 1)
	assert.Equal(t, "webhook_event.failed", records.created[0].Action)
	assert.Equal(t, "org-9", records.created[0].OrganizationID)
}

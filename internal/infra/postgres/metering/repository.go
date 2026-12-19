package metering

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	domain "github.com/guliangiam/guliangiam/internal/domain/metering"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

type Repository struct{ db shared.DBTX }

func NewRepository(db shared.DBTX) Repository { return Repository{db: db} }

var _ domain.Repository = Repository{}

// The list/count pair of both list endpoints is assembled by querykit from one
// Table/Columns/Filter value, so the predicate cannot drift between the page and
// its total (DES-011 §2.2).
var (
	eventsTable   = querykit.MustTable("guliangiam", "metering_events")
	eventsColumns = querykit.MustCols(
		"id", "organization_id", "event_type", "subject", "quantity", "unit",
		"idempotency_key", "occurred_at", "metadata", "created_at",
	)
	aggregatesTable   = querykit.MustTable("guliangiam", "metering_aggregates")
	aggregatesColumns = querykit.MustCols(
		"id", "organization_id", "period", "subject", "metric", "quantity", "unit",
		"calculated_at", "created_at",
	)
	// The id tiebreaker keeps rows that share occurred_at/period in a defined
	// order so consecutive pages cannot repeat or skip a row.
	eventsOrder     = "ORDER BY occurred_at DESC, id ASC"
	aggregatesOrder = "ORDER BY period DESC, id ASC"
)

// ingestColumns is the column order of the bulk event insert.
var ingestColumns = querykit.MustCols(
	"id", "organization_id", "event_type", "subject", "quantity", "unit",
	"idempotency_key", "occurred_at", "metadata",
)

// ─── Events ──────────────────────────────────────────────────────────────

func (r Repository) ListEvents(ctx context.Context, q domain.ListEventsQuery) ([]*domain.MeteringEvent, int64, error) {
	page := querykit.NewPage(q.Page, q.PageSize)
	filter := querykit.NewFilter().
		Eq("organization_id", q.OrganizationID).
		EqPtr("event_type", q.EventType).
		EqPtr("subject", q.Subject)
	if q.From != nil {
		filter.Gte("occurred_at", *q.From)
	}
	if q.To != nil {
		filter.Lte("occurred_at", *q.To)
	}
	if err := filter.Err(); err != nil {
		return nil, 0, err
	}

	result, err := querykit.List(ctx, r.db, querykit.Query{
		Table:   eventsTable,
		Columns: eventsColumns,
		Filter:  filter,
		OrderBy: eventsOrder,
		Page:    &page,
	}, func(rows pgx.Rows) (*domain.MeteringEvent, error) {
		var m domain.MeteringEvent
		err := rows.Scan(&m.ID, &m.OrganizationID, &m.EventType, &m.Subject, &m.Quantity, &m.Unit,
			&m.IdempotencyKey, &m.OccurredAt, &m.Metadata, &m.CreatedAt)
		return &m, err
	})
	if err != nil {
		return nil, 0, err
	}
	return result.Items, result.Total, nil
}

func (r Repository) InsertEvent(ctx context.Context, ev *domain.MeteringEvent) (bool, error) {
	cmd, err := r.db.Exec(ctx, queryInsertEvent,
		ev.ID, ev.OrganizationID, ev.EventType, ev.Subject, ev.Quantity, ev.Unit,
		ev.IdempotencyKey, ev.OccurredAt, ev.Metadata)
	if err != nil {
		return false, err
	}
	return cmd.RowsAffected() > 0, nil
}

// IngestBatch writes the batch as chunked multi-row INSERTs with the same
// ON CONFLICT DO NOTHING idempotency as the single-row path. The returned counts
// come from the affected-row totals, so a duplicate inside the batch itself is
// counted as a duplicate too.
func (r Repository) IngestBatch(ctx context.Context, events []*domain.MeteringEvent) (inserted, duplicates int, err error) {
	if len(events) == 0 {
		return 0, 0, nil
	}
	rows := make([][]any, 0, len(events))
	for _, ev := range events {
		rows = append(rows, []any{
			ev.ID, ev.OrganizationID, ev.EventType, ev.Subject, ev.Quantity, ev.Unit,
			ev.IdempotencyKey, ev.OccurredAt, ev.Metadata,
		})
	}
	affected, err := querykit.BulkInsert(ctx, r.db, querykit.BulkSpec{
		Table:           eventsTable,
		Columns:         ingestColumns,
		Conflict:        querykit.ConflictDoNothing,
		ConflictColumns: querykit.MustCols("organization_id", "idempotency_key"),
	}, rows)
	if err != nil {
		// The chunks written before the failure are reported; the remaining
		// rows were never attempted, so they are not duplicates.
		return int(affected), 0, err
	}
	inserted = int(affected)
	duplicates = len(events) - inserted
	return inserted, duplicates, nil
}

// ─── Combos ──────────────────────────────────────────────────────────────

func (r Repository) ScanDistinctCombos(ctx context.Context, since time.Time) ([]domain.Combo, error) {
	rows, err := r.db.Query(ctx, queryScanDistinctCombos, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Combo
	for rows.Next() {
		var c domain.Combo
		if err := rows.Scan(&c.OrganizationID, &c.Subject, &c.EventType); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ─── Aggregates ──────────────────────────────────────────────────────────

func (r Repository) ListAggregates(ctx context.Context, q domain.ListAggregatesQuery) ([]*domain.MeteringAggregate, int64, error) {
	page := querykit.NewPage(q.Page, q.PageSize)
	filter := querykit.NewFilter().Eq("organization_id", q.OrganizationID)
	if q.Period != nil && *q.Period != "" {
		filter.Eq("period", string(*q.Period))
	}
	filter.EqPtr("subject", q.Subject).EqPtr("metric", q.Metric)
	if err := filter.Err(); err != nil {
		return nil, 0, err
	}

	result, err := querykit.List(ctx, r.db, querykit.Query{
		Table:   aggregatesTable,
		Columns: aggregatesColumns,
		Filter:  filter,
		OrderBy: aggregatesOrder,
		Page:    &page,
	}, func(rows pgx.Rows) (*domain.MeteringAggregate, error) {
		var a domain.MeteringAggregate
		err := rows.Scan(&a.ID, &a.OrganizationID, &a.Period, &a.Subject, &a.Metric,
			&a.Quantity, &a.Unit, &a.CalculatedAt, &a.CreatedAt)
		return &a, err
	})
	if err != nil {
		return nil, 0, err
	}
	return result.Items, result.Total, nil
}

func (r Repository) UpsertAggregate(ctx context.Context, agg *domain.MeteringAggregate) error {
	_, err := r.db.Exec(ctx, queryUpsertAggregate,
		agg.ID, agg.OrganizationID, string(agg.Period), agg.Subject, agg.Metric,
		agg.Quantity, agg.Unit)
	return err
}

func (r Repository) RefreshAggregate(ctx context.Context, cmd domain.RefreshAggregateCommand) (*domain.MeteringAggregate, error) {
	// id is the row primary key, not the upsert key: idempotency comes from
	// uq_metering_aggregates_org_period_subject_metric + ON CONFLICT DO UPDATE,
	// which keeps the id of an already-existing aggregate row.
	aggregateID, err := platformuuid.V7Generator{}.NewString()
	if err != nil {
		return nil, err
	}

	var a domain.MeteringAggregate
	args := []any{
		cmd.OrganizationID,
		cmd.Subject,
		cmd.Metric,
		string(cmd.Period),
		aggregateID,
		cmd.PeriodStart,
		cmd.PeriodEnd,
	}
	err = r.db.QueryRow(ctx, queryRefreshAggregate, args...).Scan(
		&a.ID, &a.OrganizationID, &a.Period, &a.Subject, &a.Metric, &a.Quantity,
		&a.Unit, &a.CalculatedAt, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

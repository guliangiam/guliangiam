// Package notificationledger 是 DES-017 / ADR-045 定稿通知台账的 Postgres 适配器。
//
// 承载表：notification_events / notification_deliveries /
// notification_delivery_attempts / notification_templates(+versions) /
// notification_channel_policies(+items) / notification_suppressions /
// notification_event_preferences（V34）。遗留 guliangiam.notifications 已冻结，
// 本包不读写它。
package notificationledger

import (
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
)

// Store owns one database handle and exposes the ledger repositories. In the
// UoW the handle is the live transaction, so inbox + ledger + attempts writes
// commit or roll back together.
type Store struct {
	db shared.DBTX
}

// New builds a ledger store over db (pool or transaction).
func New(db shared.DBTX) *Store {
	return &Store{db: db}
}

// Events returns the request-level idempotency repository.
func (s *Store) Events() domain.EventRepository { return eventRepo{store: s} }

// Deliveries returns the delivery ledger repository.
func (s *Store) Deliveries() domain.DeliveryRepository { return deliveryRepo{store: s} }

// Templates returns the template/version repository.
func (s *Store) Templates() domain.TemplateRepository { return templateRepo{store: s} }

// Policies returns the tenant channel-policy repository.
func (s *Store) Policies() domain.PolicyRepository { return policyRepo{store: s} }

// Suppressions returns the recipient suppression repository.
func (s *Store) Suppressions() domain.SuppressionRepository { return suppressionRepo{store: s} }

// EventPreferences returns the event-level user preference repository.
func (s *Store) EventPreferences() domain.EventPreferenceRepository {
	return eventPreferenceRepo{store: s}
}

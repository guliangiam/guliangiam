package notifications

import (
	"context"
	"time"
)

// EventRepository persists the request-level idempotency facts.
type EventRepository interface {
	// CreateIfAbsent inserts the event; on (organization_id, idempotency_key)
	// conflict it returns the existing row with created=false.
	CreateIfAbsent(ctx context.Context, event *Event) (*Event, bool, error)
	GetByID(ctx context.Context, organizationID, id string) (*Event, error)
}

// DeliveryRepository is the ledger port. Every method is tenant-explicit:
// MySQL has no RLS, so the implementation must always filter organization_id.
type DeliveryRepository interface {
	Create(ctx context.Context, delivery *Delivery) error
	// CreateIfAbsent returns the existing row (created=false) when the
	// (organization_id, idempotency_key) constraint already holds.
	CreateIfAbsent(ctx context.Context, delivery *Delivery) (*Delivery, bool, error)
	GetByID(ctx context.Context, organizationID, id string) (*Delivery, error)
	List(ctx context.Context, query DeliveryQuery) ([]*Delivery, int64, error)
	// Claim leases due pending/retry_wait rows with FOR UPDATE SKIP LOCKED.
	Claim(ctx context.Context, request ClaimRequest) ([]*Delivery, error)
	// ReclaimExpired returns expired processing leases to the retry queue.
	// Attempts are not consumed: a crash is not a failed send.
	ReclaimExpired(ctx context.Context, request ClaimRequest) (int64, error)
	// MarkSent confirms a delivery. false means the lease was lost (fencing
	// mismatch) and the caller must not treat the send as confirmed.
	MarkSent(ctx context.Context, fence ClaimFence, providerMessageID string, at time.Time) (bool, error)
	MarkRetry(ctx context.Context, fence ClaimFence, availableAt time.Time, class ErrorClass, code, message string) (bool, error)
	MarkUnknown(ctx context.Context, fence ClaimFence, class ErrorClass, code, message string) (bool, error)
	MarkDead(ctx context.Context, fence ClaimFence, class ErrorClass, code, message string, at time.Time) (bool, error)
	MarkSuppressed(ctx context.Context, fence ClaimFence, code, message string) (bool, error)
	// Requeue resets a dead/failed row to pending with a fresh attempt budget
	// while keeping its idempotency key (replay reuses dedup identity).
	Requeue(ctx context.Context, organizationID, id string, availableAt time.Time, code, message string) (*Delivery, error)
	AddAttempt(ctx context.Context, attempt *Attempt) error
	ListAttempts(ctx context.Context, organizationID, deliveryID string) ([]*Attempt, error)
	// CountByStatus is the queue-depth source for metrics.
	CountByStatus(ctx context.Context, organizationID string) (map[DeliveryStatus]int64, error)
	// ListStaleUnknown feeds the reconciliation job for unknown outcomes.
	ListStaleUnknown(ctx context.Context, updatedBefore time.Time, limit int) ([]*Delivery, error)
}

// TemplateListQuery filters the template management list.
type TemplateListQuery struct {
	OrganizationID string
	EventType      string
	Channel        string
	Locale         string
	Status         string
	Page           int
	PageSize       int
}

// TemplateWithVersion pairs a template key with one representative version
// (published when present, otherwise the newest draft).
type TemplateWithVersion struct {
	Template Template
	Version  *TemplateVersion
}

// TemplateRepository stores template identities and immutable versions.
type TemplateRepository interface {
	List(ctx context.Context, query TemplateListQuery) ([]*TemplateWithVersion, int64, error)
	GetByID(ctx context.Context, organizationID, id string) (*Template, []*TemplateVersion, error)
	CreateTemplate(ctx context.Context, template *Template) error
	CreateVersion(ctx context.Context, version *TemplateVersion) error
	GetVersion(ctx context.Context, organizationID, versionID string) (*TemplateVersion, error)
	// UpdateDraftVersion only succeeds while the version is draft; published
	// content is immutable.
	UpdateDraftVersion(ctx context.Context, version *TemplateVersion) error
	NextVersion(ctx context.Context, templateID string) (int, error)
	SubmitVersion(ctx context.Context, organizationID, versionID string) error
	PublishVersion(ctx context.Context, organizationID, versionID, reviewedBy string, at time.Time) error
	RetireVersion(ctx context.Context, organizationID, versionID string, at time.Time) error
	// FindPublished resolves tenant → platform for one key. A nil version with
	// nil error means "no published template".
	FindPublished(ctx context.Context, lookup TemplateLookup) (*TemplateVersion, error)
}

// PolicyRepository stores tenant channel overrides.
type PolicyRepository interface {
	List(ctx context.Context, organizationID string) ([]*ChannelPolicy, error)
	GetByEvent(ctx context.Context, organizationID, eventType string) (*ChannelPolicy, error)
	// Upsert replaces the policy row and its items atomically.
	Upsert(ctx context.Context, policy *ChannelPolicy) error
	Delete(ctx context.Context, organizationID, eventType string) error
	// Resolve returns the most specific policy: exact → "category.*" → "*".
	// A nil policy with nil error means "no override".
	Resolve(ctx context.Context, organizationID, eventType string) (*ChannelPolicy, error)
}

// SuppressionRepository stores channel-scoped blocks keyed by recipient HMAC.
type SuppressionRepository interface {
	// IsSuppressed 返回生效中的抑制原因；未抑制时 ok=false。
	//
	// reason 必须区分来源：user_optout 可被必达类别跳过，而 bounce/complaint/
	// provider_unsubscribe 等渠道反馈与 admin_block 对必达同样强制生效
	// （DES-017 §4.3）。只返回 bool 会让上层无法区分，从而误把用户退订当成
	// 渠道反馈、连必达类别一起拦下。
	IsSuppressed(ctx context.Context, organizationID string, channel Channel, recipientHash string, now time.Time) (reason SuppressionReason, suppressed bool, err error)
	Upsert(ctx context.Context, suppression *Suppression) error
	List(ctx context.Context, organizationID string, channel string) ([]*Suppression, error)
	Delete(ctx context.Context, organizationID, id string) error
}

// EventPreferenceRepository stores the event-level user overrides.
type EventPreferenceRepository interface {
	ListForUser(ctx context.Context, organizationID, userID string) ([]*EventPreference, error)
	UpsertMany(ctx context.Context, organizationID, userID string, preferences []*EventPreference) error
}

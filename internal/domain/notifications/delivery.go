package notifications

import "time"

// ─── 通知事实（请求级幂等载体）────────────────────────────────────────────

// Event is one publish request: "this thing happened, tell these people".
// (organization_id, idempotency_key) is unique, so a retried business action
// never creates a second notification fact.
type Event struct {
	ID              string
	OrganizationID  string
	IdempotencyKey  string
	EventType       string
	Source          string
	OccurredAt      time.Time
	VariablesDigest string
	CreatedAt       time.Time
}

// ─── 投递状态机 ───────────────────────────────────────────────────────────

// DeliveryStatus is the delivery ledger state. processing is a lease state,
// not a terminal one: a crashed process leaves the row to be reclaimed and the
// attempt budget is not consumed by a crash.
type DeliveryStatus string

const (
	DeliveryPending    DeliveryStatus = "pending"
	DeliveryProcessing DeliveryStatus = "processing"
	DeliverySent       DeliveryStatus = "sent"
	DeliveryRetryWait  DeliveryStatus = "retry_wait"
	DeliveryUnknown    DeliveryStatus = "unknown"
	DeliveryFailed     DeliveryStatus = "failed"
	DeliveryDead       DeliveryStatus = "dead"
	DeliverySuppressed DeliveryStatus = "suppressed"
)

// Terminal reports whether no further automatic attempt will be made.
func (s DeliveryStatus) Terminal() bool {
	switch s {
	case DeliverySent, DeliveryDead, DeliverySuppressed:
		return true
	}
	return false
}

// ErrorClass is the failure taxonomy persisted on attempts and used to decide
// retry vs terminal handling.
type ErrorClass string

const (
	ErrorClassPermanent   ErrorClass = "permanent"
	ErrorClassTransient   ErrorClass = "transient"
	ErrorClassRateLimited ErrorClass = "rate_limited"
	ErrorClassUnknown     ErrorClass = "unknown"
)

// RenderSource records how the delivery body was produced: "template" for a
// rendered template (DB version or registry canonical template) and "legacy"
// for caller-supplied title/content kept during the compatibility window.
type RenderSource string

const (
	RenderSourceTemplate RenderSource = "template"
	RenderSourceLegacy   RenderSource = "legacy"
)

// ─── 投递台账 ─────────────────────────────────────────────────────────────

// Delivery is one (event × recipient × channel) fact plus its execution state.
type Delivery struct {
	ID                 string
	OrganizationID     string
	EventID            string
	EventType          string
	UserID             string
	UserNotificationID string
	Channel            Channel
	ProviderID         string
	ProviderKind       string
	BindingID          string
	TemplateVersionID  string
	TemplateLocale     string
	RenderSource       RenderSource
	Subject            string
	Content            string
	Variables          map[string]any
	// Recipient is plaintext only in memory; at rest the repository seals it
	// into recipient_enc and stores recipient_masked for list reads.
	Recipient         string
	RecipientMasked   string
	IdempotencyKey    string
	FallbackOf        string
	Status            DeliveryStatus
	Attempts          int
	MaxAttempts       int
	AvailableAt       time.Time
	LockedBy          string
	LockedAt          *time.Time
	LeaseExpiresAt    *time.Time
	ProviderMessageID string
	LastErrorCode     string
	LastError         string
	DeadAt            *time.Time
	SentAt            *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Revision          int64
}

// Attempt is the append-only evidence of one send: which provider was called
// and what came back.
type Attempt struct {
	ID                string
	OrganizationID    string
	DeliveryID        string
	AttemptNo         int
	ProviderID        string
	ProviderKind      string
	Status            DeliveryStatus
	ErrorClass        ErrorClass
	ProviderMessageID string
	LatencyMS         int
	CreatedAt         time.Time
}

// DeliveryQuery narrows the management ledger list. Keyword only searches
// event type and channel-derived fields; recipient is never a search key.
//
// CreatedFrom/CreatedTo are inclusive bounds on created_at. They are pointers
// so "no bound" (nil) is distinguishable from the zero time, which a real
// request can send as 0001-01-01 and must still be honoured as a bound.
type DeliveryQuery struct {
	OrganizationID string
	Status         string
	Channel        string
	EventType      string
	UserID         string
	CreatedFrom    *time.Time
	CreatedTo      *time.Time
	Page           int
	PageSize       int
}

// ClaimRequest describes one claim round.
type ClaimRequest struct {
	// Owner is written to locked_by and must match on every fencing update.
	Owner string
	Limit int
	// Lease is the lock TTL. Callers must keep lease > item timeout × batch.
	Lease time.Duration
	Now   time.Time
}

// ClaimFence identifies the exact lease a worker holds. Confirming a delivery
// requires id + owner + revision + status = processing; zero affected rows
// means the lease was lost and the update must be treated as failed.
type ClaimFence struct {
	ID       string
	Owner    string
	Revision int64
}

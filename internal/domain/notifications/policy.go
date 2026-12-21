package notifications

import "time"

// ChannelPolicy is the tenant override for one event key. event_type supports
// "*" (whole tenant), "auth.*" (category) and an exact key; resolution is
// exact → category → "*".
type ChannelPolicy struct {
	ID                string
	OrganizationID    string
	EventType         string
	Enabled           bool
	MandatoryEscalate bool
	// FallbackEligible is a tri-state tenant override of the platform value.
	FallbackEligible *bool
	Items            []ChannelPolicyItem
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Revision         int64
}

// ChannelPolicyItem is one channel in the tenant's ordered plan.
type ChannelPolicyItem struct {
	ID             string
	PolicyID       string
	OrganizationID string
	Channel        Channel
	Position       int
	Priority       int
	Weight         int
	ProviderGroup  string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Revision       int64
}

// SuppressionReason distinguishes who blocked the address. Only user opt-out
// may be bypassed by a mandatory event; channel feedback (bounce/complaint)
// always wins, otherwise a complained address keeps receiving mail and the
// sending domain reputation degrades.
type SuppressionReason string

const (
	SuppressionUserOptOut           SuppressionReason = "user_optout"
	SuppressionBounce               SuppressionReason = "bounce"
	SuppressionComplaint            SuppressionReason = "complaint"
	SuppressionAdminBlock           SuppressionReason = "admin_block"
	SuppressionProviderUnsubscribe  SuppressionReason = "provider_unsubscribe"
)

// Suppression is one channel-scoped block keyed by the HMAC of the normalized
// recipient. organization_id empty means a platform-level suppression.
type Suppression struct {
	ID                  string
	OrganizationID      string
	ScopeOrganizationID string
	Channel             Channel
	RecipientHash       string
	Reason              SuppressionReason
	Source              string
	ExpiresAt           *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
	Revision            int64
}

// EventPreference is the event-level user override. A missing row falls back
// to the category-level notification_preferences.
type EventPreference struct {
	ID             string
	OrganizationID string
	UserID         string
	EventType      string
	Channel        Channel
	Enabled        bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Revision       int64
}

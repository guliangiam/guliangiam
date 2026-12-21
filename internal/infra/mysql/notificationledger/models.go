package notificationledger

import "time"

// 行模型与 Postgres 适配器保持一致；可空列在查询里用 COALESCE 归一到零值，
// 只有真正的“作用域可空”（platform 模板 / 全局抑制）保留指针语义。

type eventRow struct {
	ID              string
	OrganizationID  string
	IdempotencyKey  string
	EventType       string
	Source          string
	OccurredAt      time.Time
	VariablesDigest string
	CreatedAt       time.Time
}

type deliveryRow struct {
	ID                 string
	OrganizationID     string
	EventID            string
	EventType          string
	UserID             string
	UserNotificationID string
	Channel            string
	ProviderID         string
	ProviderKind       string
	BindingID          string
	TemplateVersionID  string
	TemplateLocale     string
	RenderSource       string
	Subject            string
	Content            string
	Variables          []byte
	RecipientEnc       string
	RecipientMasked    string
	IdempotencyKey     string
	FallbackOf         string
	Status             string
	Attempts           int
	MaxAttempts        int
	AvailableAt        time.Time
	LockedBy           string
	LockedAt           *time.Time
	LeaseExpiresAt     *time.Time
	ProviderMessageID  string
	LastErrorCode      string
	LastError          string
	DeadAt             *time.Time
	SentAt             *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Revision           int64
}

type attemptRow struct {
	ID                string
	OrganizationID    string
	DeliveryID        string
	AttemptNo         int
	ProviderID        string
	ProviderKind      string
	Status            string
	ErrorClass        string
	ProviderMessageID string
	LatencyMS         int
	CreatedAt         time.Time
}

type templateRow struct {
	ID                  string
	OrganizationID      *string
	ScopeOrganizationID string
	EventType           string
	Channel             string
	Locale              string
	CreatedAt           time.Time
	UpdatedAt           time.Time
	Revision            int64
}

type templateVersionRow struct {
	ID                  string
	TemplateID          string
	OrganizationID      *string
	ScopeOrganizationID string
	Version             int
	Status              string
	SubjectTemplate     *string
	BodyTemplate        string
	Format              string
	VariablesSchema     []byte
	SMSTemplateCode     *string
	LinkPattern         *string
	Checksum            string
	ReviewedBy          *string
	PublishedAt         *time.Time
	RetiredAt           *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
	Revision            int64
}

type policyRow struct {
	ID                string
	OrganizationID    string
	EventType         string
	IsEnabled         bool
	MandatoryEscalate bool
	FallbackEligible  *bool
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Revision          int64
}

type policyItemRow struct {
	ID             string
	PolicyID       string
	OrganizationID string
	Channel        string
	Position       int
	Priority       int
	Weight         int
	ProviderGroup  *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Revision       int64
}

type suppressionRow struct {
	ID                  string
	OrganizationID      *string
	ScopeOrganizationID string
	Channel             string
	RecipientHash       string
	Reason              string
	Source              string
	ExpiresAt           *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
	Revision            int64
}

type eventPreferenceRow struct {
	ID             string
	OrganizationID string
	UserID         string
	EventType      string
	Channel        string
	Enabled        bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Revision       int64
}

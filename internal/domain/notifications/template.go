package notifications

import "time"

// TemplateStatus is the version lifecycle state. Published versions are
// immutable; changes produce a new version.
type TemplateStatus string

const (
	TemplateDraft    TemplateStatus = "draft"
	TemplateInReview TemplateStatus = "in_review"
	TemplatePublished TemplateStatus = "published"
	TemplateRetired  TemplateStatus = "retired"
)

// Valid reports whether the value is inside the closed set.
func (s TemplateStatus) Valid() bool {
	switch s {
	case TemplateDraft, TemplateInReview, TemplatePublished, TemplateRetired:
		return true
	}
	return false
}

// CanTransition encodes the template state machine:
//
//	draft → in_review → published → retired
//	in_review → draft (reject)
func CanTransition(from, to TemplateStatus) bool {
	switch from {
	case TemplateDraft:
		return to == TemplateInReview
	case TemplateInReview:
		return to == TemplateDraft || to == TemplatePublished
	case TemplatePublished:
		return to == TemplateRetired
	default:
		return false
	}
}

// Template identifies a template key: (organization or platform, event type,
// channel, locale). Platform templates have an empty OrganizationID.
type Template struct {
	ID                   string
	OrganizationID       string
	ScopeOrganizationID  string
	EventType            string
	Channel              Channel
	Locale               string
	CreatedAt            time.Time
	UpdatedAt            time.Time
	Revision             int64
}

// TemplateVariable is one entry of the version's frozen variable schema.
type TemplateVariable struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	Example  string `json:"example,omitempty"`
}

// TemplateVersion is one immutable version row.
type TemplateVersion struct {
	ID                    string
	TemplateID            string
	OrganizationID        string
	ScopeOrganizationID   string
	Version               int
	Status                TemplateStatus
	SubjectTemplate       string
	BodyTemplate          string
	Format                string
	Variables             []TemplateVariable
	SMSTemplateCode       string
	LinkPattern           string
	Checksum              string
	ReviewedBy            string
	PublishedAt           *time.Time
	RetiredAt             *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
	Revision              int64
}

// TemplateLookup asks for the published version of one template key. The
// repository applies the resolution order: tenant → platform.
type TemplateLookup struct {
	OrganizationID string
	EventType      string
	Channel        Channel
	Locale         string
}

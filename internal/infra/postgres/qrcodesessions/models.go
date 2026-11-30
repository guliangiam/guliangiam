package qrcodesessions

import (
	"database/sql"
	"time"
)

type sessionRow struct {
	ID             string
	CodeID         string
	Code           string
	OrganizationID string
	ApplicationID  string
	ExpiresAt      time.Time
	Status         string
	UserID         sql.NullString
	Username       string
	IPAddress      string
	UserAgent      string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Revision       int64
}

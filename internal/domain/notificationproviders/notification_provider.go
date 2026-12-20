package notificationproviders

import "time"

type NotificationProvider struct {
	ID             string
	OrganizationID string
	Name           string
	ProviderType   string
	WebhookURL     string
	AccessToken    string
	Config         map[string]any
	// Secrets holds the decrypted credential rows of
	// notification_provider_secrets, keyed by secret_name. It is an in-memory
	// view: repositories fill it on read and persist it on write, and Config is
	// merged with it so runtime consumers (delivery factory, Push MFA) keep
	// reading credentials from the same map. nil means "leave the stored rows
	// untouched"; an empty non-nil map means "the provider has no secrets".
	Secrets   map[string]string
	IsEnabled bool
	CreatedAt time.Time
	UpdatedAt time.Time
	Revision  int64
}

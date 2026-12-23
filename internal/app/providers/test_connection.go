package providers

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	"github.com/guliangiam/guliangiam/internal/platform/smtpclient"
	platformssrf "github.com/guliangiam/guliangiam/internal/platform/ssrf"
)

var dialSMTPContext = dialProviderSMTPWithPolicy

func dialProviderSMTPWithPolicy(ctx context.Context, host string, port int, config *tls.Config, network ProviderNetworkPolicy) (*smtp.Client, error) {
	// The strict default rejects private/loopback relays. Self-hosted deployments
	// can explicitly opt in through PROVIDER_ALLOW_PRIVATE_TARGETS; metadata and
	// other dangerous ranges stay blocked. This policy is scoped to the
	// administrator-triggered connection test; mail sending is unchanged.
	dialer := func(ctx context.Context, networkName, address string) (net.Conn, error) {
		return platformssrf.SafeDialContext(ctx, networkName, address, 10*time.Second, network.probeDialAllowlist())
	}
	return smtpclient.DialContextWithDialer(ctx, host, port, config, dialer)
}

// Graded probe categories. The set is the P0-4 contract from DES-016 §14.2 /
// AC-PDX-005 and must stay in sync with the frontend result renderer.
const (
	ProbeCategoryOK                          = "ok"
	ProbeCategoryFieldValidationFailed       = "field_validation_failed"
	ProbeCategoryUnreachableTimeout          = "unreachable_timeout"
	ProbeCategoryUpstreamAuthFailed          = "upstream_auth_failed"
	ProbeCategoryUpstreamForbiddenOrNotFound = "upstream_forbidden_or_not_found"
	ProbeCategoryRateLimited                 = "rate_limited"
	ProbeCategoryStructuralOnly              = "unsupported_structural_only"
)

// Finer machine-readable reason codes that refine a category without growing
// the seven-value category enum (e.g. SSRF rejection is a security-driven
// field_validation_failed).
const (
	ProbeReasonSSRFBlocked        = "ssrf_blocked"
	ProbeReasonTimeout            = "timeout"
	ProbeReasonNetworkUnreachable = "network_unreachable"
	ProbeReasonUpstreamStatus     = "upstream_status"
	ProbeReasonStructuralOnly     = "structural_only"
)

// TestConnectionResult contains the result of a provider connection test.
type TestConnectionResult struct {
	ProviderID string `json:"providerId,omitempty"`
	Connected  bool   `json:"connected"`
	Error      string `json:"error,omitempty"`
	LatencyMs  int64  `json:"latencyMs,omitempty"`
	StatusCode int    `json:"statusCode,omitempty"`

	// Category is the closed graded-result enum (see constants above).
	Category string `json:"category,omitempty"`
	// ReasonCode optionally refines Category for dedicated UI copy.
	ReasonCode string `json:"reasonCode,omitempty"`
	// Summary is a non-secret, operator-readable diagnostic line.
	Summary string `json:"summary,omitempty"`
	// RequestID ties the probe to the request trace when one is available.
	RequestID string `json:"requestId,omitempty"`
	// Retryable/RetryAfterSeconds carry classified upstream retry guidance.
	Retryable         bool `json:"retryable,omitempty"`
	RetryAfterSeconds int  `json:"retryAfterSeconds,omitempty"`

	// cause preserves the underlying probe error for the classifier; it is
	// never serialized and never placed into audit payloads.
	cause error `json:"-"`
}

// TestConnection runs the family strategy and records its outcome in the same
// transaction as the lifecycle transition and audit/outbox event. The provider
// row is resolved through a tenant-scoped repository read before the strategy
// runs.
func (s Service) TestConnection(ctx context.Context, id, organizationID, actorID string) (*TestConnectionResult, error) {
	if err := requireOrganizationID(organizationID); err != nil {
		return nil, err
	}
	return s.unified().TestConnection(ctx, id, "", organizationID, actorID)
}

// TestConnectionUnsaved probes a not-yet-persisted provider configuration built
// from the create/edit form. The temporary secret lives only in the command and
// the in-memory aggregate; nothing is written to providers tables. The sole
// transactional write is the provider.test_unsaved audit/outbox event.
func (s Service) TestConnectionUnsaved(ctx context.Context, command CreateProviderCommand) (*TestConnectionResult, error) {
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return nil, err
	}
	return s.unified().TestConnectionUnsaved(ctx, command)
}

// testEmailConnection tests SMTP connectivity by dialing the mail server and attempting
// to start a TLS session. It does not send an actual email.
func testEmailConnection(ctx context.Context, p *domain.Provider) (*TestConnectionResult, error) {
	return testEmailConnectionWithPolicy(ctx, p, ProviderNetworkPolicy{})
}

func testEmailConnectionWithPolicy(ctx context.Context, p *domain.Provider, network ProviderNetworkPolicy) (*TestConnectionResult, error) {
	if p.Host == "" {
		return &TestConnectionResult{Connected: false, Error: "SMTP host is required"}, nil
	}

	addr := fmt.Sprintf("%s:%d", p.Host, p.Port)
	if p.Port == 0 {
		addr = fmt.Sprintf("%s:25", p.Host)
	}

	client, err := dialSMTPContext(ctx, p.Host, p.Port, nil, network)
	if err != nil {
		return &TestConnectionResult{
			Connected: false,
			Error:     fmt.Sprintf("failed to connect to SMTP server %s: %v", addr, err),
		}, nil
	}
	defer client.Close()

	// Attempt authentication if credentials are provided
	if p.Admin != "" && p.Password != "" {
		auth := smtp.PlainAuth("", p.Admin, p.Password, p.Host)
		if err := client.Auth(auth); err != nil {
			return &TestConnectionResult{
				Connected: false,
				Error:     fmt.Sprintf("SMTP authentication failed: %v", err),
			}, nil
		}
	}

	return &TestConnectionResult{Connected: true}, nil
}

package providers

import (
	appproviders "github.com/guliangiam/guliangiam/internal/app/providers"
	"github.com/guliangiam/guliangiam/internal/transport/http/presenter"
)

type ListProvidersResponse = presenter.ListResponse[appproviders.ProviderListItem]
type ProviderResponse = appproviders.ProviderDetail
type ProviderConfigResponse = appproviders.ProviderConfigDetail

type ProviderSecretStatusListResponse struct {
	Items []appproviders.ProviderSecretStatusItem `json:"items"`
}

// TestConnectionResponse is the graded probe contract from DES-016 §14.2.
// Category uses the closed seven-value enum; ReasonCode refines it for
// dedicated copy (e.g. ssrf_blocked). Connected/Error preserve the legacy
// shape for older clients.
type TestConnectionResponse struct {
	Connected         bool   `json:"connected"`
	Category          string `json:"category,omitempty"`
	ReasonCode        string `json:"reasonCode,omitempty"`
	Summary           string `json:"summary,omitempty"`
	Error             string `json:"error,omitempty"`
	UpstreamStatus    int    `json:"upstreamStatus,omitempty"`
	RequestID         string `json:"requestId,omitempty"`
	LatencyMs         int64  `json:"latencyMs,omitempty"`
	Retryable         bool   `json:"retryable,omitempty"`
	RetryAfterSeconds int    `json:"retryAfterSeconds,omitempty"`
}

func newTestConnectionResponse(result *appproviders.TestConnectionResult) *TestConnectionResponse {
	if result == nil {
		return &TestConnectionResponse{}
	}
	return &TestConnectionResponse{
		Connected:         result.Connected,
		Category:          result.Category,
		ReasonCode:        result.ReasonCode,
		Summary:           result.Summary,
		Error:             result.Error,
		UpstreamStatus:    result.StatusCode,
		RequestID:         result.RequestID,
		LatencyMs:         result.LatencyMs,
		Retryable:         result.Retryable,
		RetryAfterSeconds: result.RetryAfterSeconds,
	}
}

package providers

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	domainratelimit "github.com/guliangiam/guliangiam/internal/domain/ratelimit"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeProbeStrategy struct {
	result *TestConnectionResult
	err    error
}

func (f fakeProbeStrategy) Family() domain.Family { return domain.FamilyIdentity }
func (f fakeProbeStrategy) Validate(_ *Provider) error {
	return nil
}
func (f fakeProbeStrategy) TestConnection(_ context.Context, _ *Provider) (*TestConnectionResult, error) {
	return f.result, f.err
}
func (f fakeProbeStrategy) Sanitize(_ *Provider) map[string]any { return map[string]any{} }
func (f fakeProbeStrategy) BeforeActivate(_ context.Context, _ appuow.UnitOfWork, _ *Provider) error {
	return nil
}

func TestClassifyProbeOutcomeMatrix(t *testing.T) {
	tests := []struct {
		name           string
		result         *TestConnectionResult
		err            error
		wantCategory   string
		wantReason     string
		wantConnected  bool
		wantRetryAfter int
	}{
		{
			name:          "2xx round trip is ok",
			result:        &TestConnectionResult{StatusCode: 204, Connected: true},
			wantCategory:  ProbeCategoryOK,
			wantConnected: true,
		},
		{
			name:         "401 maps to upstream auth failed",
			result:       &TestConnectionResult{StatusCode: 401},
			wantCategory: ProbeCategoryUpstreamAuthFailed,
			wantReason:   ProbeReasonUpstreamStatus,
		},
		{
			name:         "403 maps to forbidden-or-not-found",
			result:       &TestConnectionResult{StatusCode: 403},
			wantCategory: ProbeCategoryUpstreamForbiddenOrNotFound,
			wantReason:   ProbeReasonUpstreamStatus,
		},
		{
			name:         "404 maps to forbidden-or-not-found",
			result:       &TestConnectionResult{StatusCode: 404},
			wantCategory: ProbeCategoryUpstreamForbiddenOrNotFound,
		},
		{
			name:         "429 maps to rate limited",
			result:       &TestConnectionResult{StatusCode: 429},
			wantCategory: ProbeCategoryRateLimited,
		},
		{
			name:         "504 maps to timeout",
			result:       &TestConnectionResult{StatusCode: 504},
			wantCategory: ProbeCategoryUnreachableTimeout,
			wantReason:   ProbeReasonTimeout,
		},
		{
			name:         "400 maps to field validation",
			result:       &TestConnectionResult{StatusCode: 400},
			wantCategory: ProbeCategoryFieldValidationFailed,
		},
		{
			name:          "ssrf rejection is field validation with ssrf reason",
			result:        &TestConnectionResult{},
			err:           apperrors.NewForbiddenf("ssrf: blocked target 169.254.169.254"),
			wantCategory:  ProbeCategoryFieldValidationFailed,
			wantReason:    ProbeReasonSSRFBlocked,
			wantConnected: false,
		},
		{
			name:         "deadline exceeded is timeout",
			result:       &TestConnectionResult{},
			err:          context.DeadlineExceeded,
			wantCategory: ProbeCategoryUnreachableTimeout,
			wantReason:   ProbeReasonTimeout,
		},
		{
			name:         "structural-only marker is never success",
			result:       &TestConnectionResult{Connected: false, Error: "structural validation only; connectivity NOT verified"},
			wantCategory: ProbeCategoryStructuralOnly,
			wantReason:   ProbeReasonStructuralOnly,
		},
		{
			name:           "classified 429 error carries retry-after",
			result:         &TestConnectionResult{},
			err:            withRetryMeta(apperrors.NewTooManyRequests("upstream slow down"), 7),
			wantCategory:   ProbeCategoryRateLimited,
			wantConnected:  false,
			wantRetryAfter: 7,
		},
		{
			name:         "dns failure is network unreachable",
			result:       &TestConnectionResult{Error: "provider endpoint is unreachable", cause: errors.New("dial tcp: lookup db.internal: no such host")},
			wantCategory: ProbeCategoryUnreachableTimeout,
			wantReason:   ProbeReasonNetworkUnreachable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyProbeOutcome(tt.result, tt.err)
			assert.Equal(t, tt.wantCategory, got.Category)
			if tt.wantReason != "" {
				assert.Equal(t, tt.wantReason, got.ReasonCode)
			}
			assert.Equal(t, tt.wantConnected, got.Connected)
			if tt.wantRetryAfter > 0 {
				assert.Equal(t, tt.wantRetryAfter, got.RetryAfterSeconds)
				assert.True(t, got.Retryable)
			}
			assert.NotEmpty(t, got.Summary)
		})
	}
}

func withRetryMeta(err *apperrors.Error, seconds int) error {
	// The With* helpers mutate the pointer in place and return it for chaining;
	// consume the returned values so errcheck sees them handled. The metadata
	// itself is asserted through classifyProbeOutcome below.
	err = apperrors.WithRetryAfterSeconds(err, seconds)
	err = apperrors.WithRetryable(err, true)
	return err
}

func TestAcquireProbeSlotRateBucketDeniesWithRetryAfter(t *testing.T) {
	limiter := &domainratelimit.StubLimiter{
		AllowFunc: func(_ context.Context, key string, _ int, _ domainratelimit.Quota) (domainratelimit.Decision, error) {
			if key == "provider-probe:actor:org-1:actor-1" {
				return domainratelimit.Decision{Allowed: false, ResetAfter: 2500 * time.Millisecond}, nil
			}
			return domainratelimit.Decision{Allowed: true}, nil
		},
	}
	svc := &UnifiedService{ProbeLimiter: limiter}

	release, err := svc.acquireProbeSlot(context.Background(), "org-1", "actor-1")
	require.Error(t, err)
	assert.Nil(t, release)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, apperrors.CodeTooManyRequests, appErr.Code)
	seconds, ok := apperrors.RetryAfterSeconds(err)
	require.True(t, ok)
	assert.Equal(t, 2, seconds)
}

func TestAcquireProbeSlotTenantConcurrencyCap(t *testing.T) {
	svc := &UnifiedService{
		ProbeLimiter:             &domainratelimit.StubLimiter{AlwaysAllow: true},
		ProbeMaxConcurrentTenant: 1,
	}

	first, err := svc.acquireProbeSlot(context.Background(), "org-1", "actor-1")
	require.NoError(t, err)
	require.NotNil(t, first)

	second, err := svc.acquireProbeSlot(context.Background(), "org-1", "actor-2")
	require.Error(t, err)
	assert.Nil(t, second)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, apperrors.CodeTooManyRequests, appErr.Code)

	first()
	third, err := svc.acquireProbeSlot(context.Background(), "org-1", "actor-2")
	require.NoError(t, err)
	require.NotNil(t, third)
	third()
}

func TestTestConnectionUnsavedAuditsWithoutPersisting(t *testing.T) {
	repo := &mockProviderRepo{}
	records := &providerRecordRepo{}
	outbox := &providerOutboxRepo{}
	uow := &testUnitOfWork{providerRepo: repo, recordRepo: records, outboxRepo: outbox}
	svc := NewUnifiedService(clock.SystemClock{}, &uuidSequence{ids: []string{
		"draft-id-1", "record-1", "event-1",
	}}, uow)
	svc.Strategies = map[domain.Family]ProviderStrategy{
		domain.FamilyIdentity: fakeProbeStrategy{result: &TestConnectionResult{StatusCode: 200}},
	}

	command := CreateProviderCommand{
		OrganizationID: "org-1",
		ActorID:        "actor-1",
		Name:           "draft-probe",
		DisplayName:    "Draft Probe",
		Family:         string(domain.FamilyIdentity),
		Category:       "OAuth",
		ProviderType:   "custom",
		Kind:           "custom",
		ProviderURL:    "http://probe.example.com/metadata",
		// Sensitive form field must never reach audit/outbox metadata.
		Password: "super-secret-password",
	}

	result, err := svc.TestConnectionUnsaved(context.Background(), command)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, ProbeCategoryOK, result.Category)
	assert.True(t, result.Connected)

	// No provider row may be persisted by the collection-level probe.
	assert.Empty(t, repo.providers)

	require.Len(t, records.items, 1)
	audit := records.items[0]
	assert.Equal(t, "provider.test_unsaved", audit.Action)
	assert.Equal(t, unsavedProbeResourceID, audit.ResourceID)
	assert.Equal(t, "org-1", audit.OrganizationID)
	assert.Equal(t, "actor-1", audit.ActorID)
	assert.Equal(t, ProbeCategoryOK, audit.Metadata["category"])
	assert.Equal(t, "probe.example.com", audit.Metadata["endpoint_host"])

	encodedRecord, err := json.Marshal(audit)
	require.NoError(t, err)
	assert.NotContains(t, string(encodedRecord), "super-secret-password")

	require.Len(t, outbox.items, 1)
	assert.Equal(t, "provider.test_unsaved", outbox.items[0].EventType)
	encodedEvent, err := json.Marshal(outbox.items[0])
	require.NoError(t, err)
	assert.NotContains(t, string(encodedEvent), "super-secret-password")
}

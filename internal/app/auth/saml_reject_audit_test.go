package auth

import (
	"context"
	"encoding/base64"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	recordsdomain "github.com/guliangiam/guliangiam/internal/domain/records"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	audit "github.com/guliangiam/guliangiam/internal/platform/outbox/providers/audit"
)

// samlStagedRecords buffers writes until the transaction callback returns nil,
// which is how the production UnitOfWork behaves: a failed callback rolls the
// transaction back and every write made inside it disappears
// (internal/infra/postgres/uow/uow.go:561-572).
type samlStagedRecords struct {
	recordsdomain.Repository
	staged []*recordsdomain.Record
	sink   *samlAuditRecordRepository
}

func (r *samlStagedRecords) Create(_ context.Context, record *recordsdomain.Record) error {
	r.staged = append(r.staged, record)
	return nil
}

func (r *samlStagedRecords) commit() {
	r.sink.created = append(r.sink.created, r.staged...)
	r.staged = nil
}

type samlStagedOutbox struct {
	domainoutbox.Repository
	staged []*domainoutbox.OutboxEvent
	sink   *samlAuditOutboxRepository
}

func (r *samlStagedOutbox) Enqueue(_ context.Context, event *domainoutbox.OutboxEvent) error {
	r.staged = append(r.staged, event)
	return nil
}

func (r *samlStagedOutbox) commit() {
	r.sink.events = append(r.sink.events, r.staged...)
	r.staged = nil
}

// samlRollbackUoW runs the callback against staged writes and flushes them only
// on success, so a rejected login sees the same durability boundary as Postgres.
type samlRollbackUoW struct {
	appuow.UnitOfWork
	records *samlStagedRecords
	outbox  *samlStagedOutbox
}

func (u *samlRollbackUoW) Records() recordsdomain.Repository { return u.records }
func (u *samlRollbackUoW) Outbox() domainoutbox.Repository   { return u.outbox }

func (u *samlRollbackUoW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	err := fn(ctx, u)
	if err != nil {
		u.records.staged = nil
		u.outbox.staged = nil
		return err
	}
	u.records.commit()
	u.outbox.commit()
	return nil
}

func newSAMLRejectAuditFixture(t *testing.T) (Service, *samlAuditRecordRepository, *samlAuditOutboxRepository) {
	t.Helper()
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	provider := &providerdomain.Provider{
		ID:             "provider-1",
		OrganizationID: testOrgID,
		Name:           "corp-saml",
		Category:       "saml",
		ProviderType:   "saml",
		Enabled:        true,
		CallbackUrl:    "https://sp.example.com/acs",
	}
	recordRepo := &samlAuditRecordRepository{}
	outboxRepo := &samlAuditOutboxRepository{}
	uow := &samlRollbackUoW{
		UnitOfWork: &samlAuditUoW{
			loginTestUnitOfWork: newTestUow(newTestOrg(), newTestUser(), newTestApp()),
			providers:           samlAuditProviderRepository{provider: provider},
		},
		records: &samlStagedRecords{sink: recordRepo},
		outbox:  &samlStagedOutbox{sink: outboxRepo},
	}
	signer := samlACSTestSigner{issuedAt: now}
	return Service{
		Clock:            fakeClock{fixedTime: now},
		UUIDGenerator:    fakeUUIDGenerator{fixedID: "test-id"},
		UOW:              uow,
		RelayStateSigner: signer,
		SAMLReplayStore:  newSAMLAcstestReplayStore(),
	}, recordRepo, outboxRepo
}

// rejectSAMLExchange swaps the IDP exchange for a SAML rejection carrying the
// allow-listed metadata plus an assertion body that must never be persisted.
func rejectSAMLExchange(t *testing.T) {
	t.Helper()
	original := exchangeSocialCode
	exchangeSocialCode = func(context.Context, SocialProviderConfig, string) (*SocialUserInfo, error) {
		return nil, apperrors.NewWithMeta(apperrors.CodeUnauthorized, "saml rejected", map[string]any{
			"samlReason":   "audience_mismatch",
			"samlIssuer":   "https://idp.example.com",
			"rawAssertion": "<saml:Assertion>secret</saml:Assertion>",
		})
	}
	t.Cleanup(func() { exchangeSocialCode = original })
}

// A rejected SAML assertion must leave an audit trail. The login transaction is
// rolled back by the failure, so an audit written inside it never reaches the
// records table and the attacker probing the endpoint stays invisible.
func TestLoginWithProvider_SAMLRejectionAuditSurvivesRollback(t *testing.T) {
	rejectSAMLExchange(t)
	svc, recordRepo, outboxRepo := newSAMLRejectAuditFixture(t)
	signer := samlACSTestSigner{issuedAt: time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)}

	_, err := svc.LoginWithProvider(context.Background(), SocialLoginCommand{
		ProviderID:       "provider-1",
		Code:             base64.StdEncoding.EncodeToString([]byte("<Response/>")),
		State:            samlACSTestState(t, signer, testOrgSlug, "provider-1", "nonce-rollback"),
		OrganizationSlug: testOrgSlug,
		IPAddress:        "203.0.113.10",
		UserAgent:        "test-agent",
	})
	require.Error(t, err, "SAML 拒绝必须返回错误")
	require.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code,
		"审计写入不得改写客户端错误语义")

	require.Len(t, recordRepo.created, 1, "拒绝审计必须在外层事务回滚后仍然落库")
	record := recordRepo.created[0]
	assert.Equal(t, audit.EventAuthLoginFailed, record.Action)
	assert.Equal(t, "provider-1", record.ResourceID)
	assert.Equal(t, testOrgID, record.OrganizationID)

	require.Len(t, outboxRepo.events, 1, "拒绝事件的 Outbox 投递同样必须存活")
	assert.NotContains(t, string(outboxRepo.events[0].Payload), "rawAssertion")
	assert.NotContains(t, string(outboxRepo.events[0].Payload), "<saml:Assertion>")
}

// The browser ACS is the second entry into the same login body, so it inherits
// the same durability requirement: a rejected assertion reached through the ACS
// must be auditable even though its transaction is rolled back.
func TestCompleteSAMLSocialLogin_RejectionAuditSurvivesRollback(t *testing.T) {
	rejectSAMLExchange(t)
	svc, base, _, signer := newSAMLACSService(t, samlACSTestProvider())
	recordRepo := &samlAuditRecordRepository{}
	outboxRepo := &samlAuditOutboxRepository{}
	svc.UOW = &samlRollbackUoW{
		UnitOfWork: base,
		records:    &samlStagedRecords{sink: recordRepo},
		outbox:     &samlStagedOutbox{sink: outboxRepo},
	}

	_, err := svc.CompleteSAMLSocialLogin(context.Background(), validSAMLCommand(t, signer))
	require.Error(t, err, "SAML 拒绝必须返回错误")
	require.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code,
		"审计写入不得改写客户端错误语义")

	require.Len(t, recordRepo.created, 1, "ACS 拒绝审计必须在外层事务回滚后仍然落库")
	record := recordRepo.created[0]
	assert.Equal(t, audit.EventAuthLoginFailed, record.Action)
	assert.Equal(t, samlACSTestProviderID, record.ResourceID)
	assert.Equal(t, testOrgID, record.OrganizationID)

	require.Len(t, outboxRepo.events, 1, "ACS 拒绝事件的 Outbox 投递同样必须存活")
	assert.NotContains(t, string(outboxRepo.events[0].Payload), "rawAssertion")
	assert.NotContains(t, string(outboxRepo.events[0].Payload), "<saml:Assertion>")
}

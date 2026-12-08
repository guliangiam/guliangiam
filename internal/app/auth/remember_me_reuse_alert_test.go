package auth

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	audituow "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	rememberme "github.com/guliangiam/guliangiam/internal/domain/rememberme"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const reuseOrgID = "org-1"

// reuseCallerTx is the login transaction handed to VerifyRememberMeForLogin. A
// rejection makes the caller roll it back, so anything written here is lost.
type reuseCallerTx struct {
	audituow.AuditUOW
	repo rememberme.Repository
}

func (u *reuseCallerTx) RememberMe() rememberme.Repository { return u.repo }

func (u *reuseCallerTx) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

// reuseRootTx is the service's own unit of work: writes it receives survive the
// caller rollback.
type reuseRootTx struct {
	audituow.AuditUOW
	commits int
}

func (u *reuseRootTx) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	u.commits++
	return fn(ctx, u)
}

// failingRememberMeRepo injects revocation errors into the pure fake repository.
type failingRememberMeRepo struct {
	*fakeRememberMeRepo
	revokeFamilyErr error
	revokeTokenErr  error
}

func (f *failingRememberMeRepo) RevokeFamily(ctx context.Context, id string, at time.Time, reason string) error {
	if f.revokeFamilyErr != nil {
		return f.revokeFamilyErr
	}
	return f.fakeRememberMeRepo.RevokeFamily(ctx, id, at, reason)
}

func (f *failingRememberMeRepo) RevokeTokensByFamily(ctx context.Context, familyID string, at time.Time) error {
	if f.revokeTokenErr != nil {
		return f.revokeTokenErr
	}
	return f.fakeRememberMeRepo.RevokeTokensByFamily(ctx, familyID, at)
}

func newReuseFixture(t *testing.T, revokeFamilyErr, revokeTokenErr error) (*Service, *reuseCallerTx, *reuseRootTx, string) {
	t.Helper()
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	repo := &failingRememberMeRepo{
		fakeRememberMeRepo: newFakeRememberMeRepo(),
		revokeFamilyErr:    revokeFamilyErr,
		revokeTokenErr:     revokeTokenErr,
	}
	family := &rememberme.Family{ID: "family-1", OrganizationID: reuseOrgID, UserID: "user-1", ExpiresAt: now.Add(RememberMeTTL)}
	repo.families[family.ID] = family

	plaintext, hash, prefix, err := generateRememberMeToken()
	require.NoError(t, err)
	consumed := now.Add(-time.Minute)
	repo.tokens[hash] = &rememberme.Token{
		ID: "token-1", FamilyID: family.ID, OrganizationID: reuseOrgID,
		TokenHash: hash, TokenPrefix: prefix, ExpiresAt: family.ExpiresAt, ConsumedAt: &consumed,
	}

	root := &reuseRootTx{}
	return &Service{Clock: clock.SystemClock{}, UOW: root}, &reuseCallerTx{repo: repo}, root, plaintext
}

func reuseAlertEvents(tx *reuseRootTx) []map[string]any {
	var payloads []map[string]any
	for _, event := range tx.AuditEvents() {
		if event.EventType != "auth.remember_me.reuse_detected" {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal(event.Payload, &payload); err == nil {
			payloads = append(payloads, payload)
		}
	}
	return payloads
}

// S-05: a replayed single-use token must leave durable evidence. The login path
// rejects with 401, which rolls the caller transaction back, so the reuse alert
// has to be committed on the service's own unit of work.
func TestVerifyRememberMeForLogin_ReuseAlertSurvivesRolledBackLoginTx(t *testing.T) {
	svc, caller, root, plaintext := newReuseFixture(t, nil, nil)

	_, _, err := svc.VerifyRememberMeForLogin(context.Background(), caller, reuseOrgID, "user-1", plaintext, time.Now().UTC())
	require.Error(t, err, "a replayed token is still rejected")
	assertErrorCode(t, err, apperrors.CodeUnauthorized)

	require.Len(t, reuseAlertEvents(root), 1, "the reuse alert must be committed outside the doomed login transaction")
	assert.NotContains(t, reuseAlertEvents(root)[0], "revocation_failed", "a clean revocation leaves no failure marker")
	assert.Empty(t, caller.AuditEvents(), "the reuse alert must not depend on the caller transaction")
}

// BE-023: the client keeps seeing 401, but a revocation that failed must become
// a durable high-severity alert instead of only a Warn log line.
func TestVerifyRememberMeForLogin_RevocationFailureIsAlertedIndependently(t *testing.T) {
	svc, caller, root, plaintext := newReuseFixture(t, errors.New("revoke family failed"), errors.New("revoke tokens failed"))

	_, _, err := svc.VerifyRememberMeForLogin(context.Background(), caller, reuseOrgID, "user-1", plaintext, time.Now().UTC())
	require.Error(t, err)
	assertErrorCode(t, err, apperrors.CodeUnauthorized)

	payloads := reuseAlertEvents(root)
	require.Len(t, payloads, 1)
	failed, ok := payloads[0]["revocation_failed"].([]any)
	require.True(t, ok, "the alert must name the revocation steps that failed: %v", payloads[0])
	assert.ElementsMatch(t, []any{"revoke_family", "revoke_tokens"}, failed)
}

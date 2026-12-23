package verifications

import (
	"context"
	"testing"
	"time"

	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// boundPurposeSet is the closed purpose namespace enforced by
// PurposeMatches. Every value must stay isolated from every other value:
// a code issued for one flow can never be consumed by another flow.
func boundPurposeSet() []string {
	return []string{
		verificationsdomain.PurposeLogin,
		verificationsdomain.PurposeMFA,
		verificationsdomain.PurposeMFASetup,
		verificationsdomain.PurposePasswordReset,
		verificationsdomain.PurposeSignup,
		verificationsdomain.PurposeContactBinding,
		verificationsdomain.PurposeContactVerification,
		verificationsdomain.PurposeGeneral,
	}
}

func consumeBoundCode(service *Service, orgID, purpose, code string) error {
	return service.ConsumeVerificationCodeForPurpose(
		context.Background(), orgID, VerificationTypeEmail,
		"shared@example.com", code, "", purpose,
	)
}

// TestPurposeBinding_CrossPurposeMatrix is the OPEN-API-98④ negative matrix:
// every issued purpose × every different consume purpose must be rejected and
// the pending proof must remain unconsumed.
func TestPurposeBinding_CrossPurposeMatrix(t *testing.T) {
	for _, issuedPurpose := range boundPurposeSet() {
		for _, consumePurpose := range boundPurposeSet() {
			if issuedPurpose == consumePurpose {
				continue
			}
			name := issuedPurpose + "_code_rejected_by_" + consumePurpose
			t.Run(name, func(t *testing.T) {
				service, repo, code := issueBoundCode(t, issuedPurpose, "user-a")

				err := consumeBoundCode(service, testOrganizationID, consumePurpose, code)
				require.Error(t, err, "a %s code must not unlock %s", issuedPurpose, consumePurpose)
				assert.Equal(t, "pending", repo.active.Status,
					"a rejected cross-purpose attempt must not consume or invalidate the proof")

				// The owning flow can still consume the untouched proof.
				require.NoError(t, consumeBoundCode(service, testOrganizationID, issuedPurpose, code))
				assert.Equal(t, "consumed", repo.active.Status)
			})
		}
	}
}

// TestPurposeBinding_CrossTenantRejected: a code issued in one tenant cannot be
// consumed under another organization id even when the purpose matches.
func TestPurposeBinding_CrossTenantRejected(t *testing.T) {
	service, repo, code := issueBoundCode(t, verificationsdomain.PurposeLogin, "user-a")
	otherTenant := "00000000-0000-0000-0000-000000000002"

	err := consumeBoundCode(service, otherTenant, verificationsdomain.PurposeLogin, code)
	require.Error(t, err)
	assert.Equal(t, "pending", repo.active.Status, "cross-tenant use must not consume the code")

	// Positive control: the same code works for the owning tenant.
	require.NoError(t, consumeBoundCode(service, testOrganizationID, verificationsdomain.PurposeLogin, code))
	assert.Equal(t, "consumed", repo.active.Status)
}

// TestPurposeBinding_ExpiredCodeRejected mirrors the SQL expires_at predicate
// at the app-level fake: an expired proof is neither matched nor consumed.
func TestPurposeBinding_ExpiredCodeRejected(t *testing.T) {
	fixedNow := fakeClock{}.Now()

	t.Run("past expiry is rejected and stays unconsumed", func(t *testing.T) {
		service, repo, code := issueBoundCode(t, verificationsdomain.PurposeLogin, "user-a")
		repo.enforceExpiry = true
		repo.now = fixedNow
		repo.active.ExpiresAt = fixedNow.Add(-time.Minute)

		err := consumeBoundCode(service, testOrganizationID, verificationsdomain.PurposeLogin, code)
		require.Error(t, err)
		assert.Equal(t, "pending", repo.active.Status)
	})

	t.Run("inside TTL still succeeds with expiry enforcement on", func(t *testing.T) {
		service, repo, code := issueBoundCode(t, verificationsdomain.PurposeLogin, "user-a")
		repo.enforceExpiry = true
		repo.now = fixedNow
		repo.active.ExpiresAt = fixedNow.Add(5 * time.Minute)

		require.NoError(t, consumeBoundCode(service, testOrganizationID, verificationsdomain.PurposeLogin, code))
		assert.Equal(t, "consumed", repo.active.Status)
	})
}

// TestPurposeBinding_ReplayAfterConsumeRejected: one-time codes are single-use.
// Repeating the exact same code for the same purpose, or presenting it to a
// different purpose after consumption, must both fail.
func TestPurposeBinding_ReplayAfterConsumeRejected(t *testing.T) {
	purposes := []string{
		verificationsdomain.PurposeLogin,
		verificationsdomain.PurposeMFA,
		verificationsdomain.PurposePasswordReset,
		verificationsdomain.PurposeSignup,
		verificationsdomain.PurposeContactBinding,
		verificationsdomain.PurposeGeneral,
	}
	for _, purpose := range purposes {
		t.Run(purpose, func(t *testing.T) {
			service, repo, code := issueBoundCode(t, purpose, "user-a")

			require.NoError(t, consumeBoundCode(service, testOrganizationID, purpose, code))
			require.Equal(t, "consumed", repo.active.Status)

			err := consumeBoundCode(service, testOrganizationID, purpose, code)
			require.Error(t, err, "same-purpose replay must be rejected")

			otherPurpose := verificationsdomain.PurposePasswordReset
			if purpose == verificationsdomain.PurposePasswordReset {
				otherPurpose = verificationsdomain.PurposeLogin
			}
			err = consumeBoundCode(service, testOrganizationID, otherPurpose, code)
			require.Error(t, err, "post-consume cross-purpose replay must be rejected")
		})
	}
}

// TestPublicVerifyCode_CrossPurposeRejectedAndNotConsumed covers the public
// /auth/verification-code/verify surface: the purpose claimed by the client
// must match the server-bound purpose and a failed preflight never consumes.
func TestPublicVerifyCode_CrossPurposeRejectedAndNotConsumed(t *testing.T) {
	service, repo, code := issueBoundCode(t, verificationsdomain.PurposeLogin, "user-a")

	err := service.VerifyCode(context.Background(), VerifyCodeCommand{
		OrganizationID: testOrganizationID,
		Type:           VerificationTypeEmail,
		Recipient:      "shared@example.com",
		Code:           code,
		Purpose:        verificationsdomain.PurposePasswordReset,
	})
	require.Error(t, err)
	assert.Equal(t, "pending", repo.active.Status, "a failed public verify must leave the proof pending")

	require.NoError(t, service.VerifyCode(context.Background(), VerifyCodeCommand{
		OrganizationID: testOrganizationID,
		Type:           VerificationTypeEmail,
		Recipient:      "shared@example.com",
		Code:           code,
		Purpose:        verificationsdomain.PurposeLogin,
	}))
	assert.Equal(t, "pending", repo.active.Status, "business proofs stay pending for their transactional consumer")
}

// TestPublicSendPurpose_UnknownValuesCollapseToGeneral pins the closed
// public-send allowlist: clients cannot mint a privileged purpose namespace.
func TestPublicSendPurpose_UnknownValuesCollapseToGeneral(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"login", verificationsdomain.PurposeLogin},
		{" LOGIN ", verificationsdomain.PurposeLogin},
		{"mfa", verificationsdomain.PurposeMFA},
		{"password_reset", verificationsdomain.PurposePasswordReset},
		{"signup", verificationsdomain.PurposeSignup},
		{"contact_binding", verificationsdomain.PurposeContactBinding},
		{"mfa_setup", verificationsdomain.PurposeGeneral},
		{"contact_verification", verificationsdomain.PurposeGeneral},
		{"admin", verificationsdomain.PurposeGeneral},
		{"", verificationsdomain.PurposeGeneral},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, verificationsdomain.PublicSendPurpose(tc.input), "input %q", tc.input)
	}
}

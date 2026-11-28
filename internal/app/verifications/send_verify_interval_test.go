package verifications

import (
	"context"
	"testing"
	"time"

	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pendingCode(issued time.Time) *verificationsdomain.Verification {
	return &verificationsdomain.Verification{
		ID:             "verification-interval",
		OrganizationID: testOrganizationID,
		Type:           VerificationTypePhone,
		Recipient:      "+8613800000003",
		Code:           "123456",
		Status:         "pending",
		CreatedAt:      issued,
		ExpiresAt:      issued.Add(verificationCodeTimeout),
	}
}

// A resend clicked before the minimum interval must be refused before anything
// reaches the provider: the delivery is what costs the organization money.
func TestSendVerification_ResendWithinIntervalNeverReachesProvider(t *testing.T) {
	sender := &captureSmsSender{}
	service, repo := newTestService(&fakeSenderResolver{sms: sender})
	issued := fakeClock{}.Now().Add(-10 * time.Second)
	repo.active = pendingCode(issued)

	_, err := service.SendVerification(context.Background(), SendVerificationCommand{
		OrganizationID: testOrganizationID,
		Type:           VerificationTypePhone,
		Recipient:      "+8613800000003",
	})
	require.Error(t, err)
	appErr := apperrors.FromError(err)
	assert.Equal(t, apperrors.CodeTooManyRequests, appErr.Code)
	assert.Equal(t, 429, appErr.HTTPStatus())
	retryAfter, ok := apperrors.RetryAfterSeconds(err)
	assert.True(t, ok, "a throttled resend must tell the client how long to wait")
	assert.Equal(t, minSendIntervalSeconds-10, retryAfter)
	assert.Zero(t, sender.calls, "a throttled resend must not call the SMS provider")
	assert.Empty(t, repo.created, "a throttled resend must not store a code")
}

// Once the interval has elapsed the same recipient may receive a fresh code, and
// the previous pending row is superseded by the normal flow.
func TestSendVerification_AfterIntervalResends(t *testing.T) {
	sender := &captureSmsSender{}
	service, repo := newTestService(&fakeSenderResolver{sms: sender})
	repo.active = pendingCode(fakeClock{}.Now().Add(-2 * time.Minute))

	_, err := service.SendVerification(context.Background(), SendVerificationCommand{
		OrganizationID: testOrganizationID,
		Type:           VerificationTypePhone,
		Recipient:      "+8613800000003",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, sender.calls)
	require.Len(t, repo.created, 1)
}

// A recipient with no pending row (first send, or the previous code was already
// consumed) is not throttled.
func TestSendVerification_FirstSendIsNotThrottled(t *testing.T) {
	sender := &captureSmsSender{}
	service, repo := newTestService(&fakeSenderResolver{sms: sender})

	_, err := service.SendVerification(context.Background(), SendVerificationCommand{
		OrganizationID: testOrganizationID,
		Type:           VerificationTypePhone,
		Recipient:      "+8613800000003",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, sender.calls)
	require.Len(t, repo.created, 1)
}

func TestSendVerification_EmailResendWithinInterval(t *testing.T) {
	sender := &captureEmailSender{}
	service, repo := newTestService(&fakeSenderResolver{email: sender})
	row := pendingCode(fakeClock{}.Now().Add(-time.Second))
	row.Type = VerificationTypeEmail
	row.Recipient = "user@example.com"
	repo.active = row

	_, err := service.SendVerification(context.Background(), SendVerificationCommand{
		OrganizationID: testOrganizationID,
		Type:           VerificationTypeEmail,
		Recipient:      "user@example.com",
	})
	require.Error(t, err)
	assert.Equal(t, 429, apperrors.FromError(err).HTTPStatus())
	assert.Zero(t, sender.calls)
}

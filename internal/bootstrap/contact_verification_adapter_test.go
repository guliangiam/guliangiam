package bootstrap

import (
	"context"
	"testing"

	appverifications "github.com/guliangiam/guliangiam/internal/app/verifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
)

func TestContactVerificationAdapterReportsPublicChannelField(t *testing.T) {
	adapter := newContactVerificationAdapter(&appverifications.Service{})
	err := adapter.Consume(context.Background(), "org-1", "sms", "user@example.com", "123456")
	require.Error(t, err)
	appErr := apperrors.FromError(err)
	require.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
	require.Equal(t, "channel", appErr.Meta["field"])
}

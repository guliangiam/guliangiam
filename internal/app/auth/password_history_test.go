package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestCreatePasswordHistoryHash(t *testing.T) {
	hash1, err := createPasswordHistoryHash("password123")
	require.NoError(t, err)

	hash2, err := createPasswordHistoryHash("password123")
	require.NoError(t, err)

	// argon2id uses random salt, so same password produces different hashes.
	assert.NotEqual(t, hash1, hash2, "argon2id with random salt should produce different hashes for same password")

	hash3, err := createPasswordHistoryHash("different")
	require.NoError(t, err)

	assert.NotEqual(t, hash1, hash3, "different passwords should produce different hashes")
}

func TestCreatePasswordHistoryHash_Argon2idFormat(t *testing.T) {
	hash, err := createPasswordHistoryHash("my-secret-password")
	require.NoError(t, err)

	// argon2id encoded hash should start with "$argon2id$"
	assert.True(t, hash != "" && hash[:10] == "$argon2id$", "hash should have argon2id prefix")
	assert.NotContains(t, hash, "my-secret-password", "hash should not contain plaintext password")
}

func TestVerifyPasswordHistoryHash_Argon2id(t *testing.T) {
	password := "test-password-argon2id"

	hash, err := createPasswordHistoryHash(password)
	require.NoError(t, err)

	matched, err := verifyPasswordHistoryHash(password, hash)
	require.NoError(t, err)
	assert.True(t, matched, "password should match its argon2id hash")

	matched, err = verifyPasswordHistoryHash("wrong-password", hash)
	require.NoError(t, err)
	assert.False(t, matched, "wrong password should not match")
}

func TestVerifyPasswordHistoryHash_LegacySHA256(t *testing.T) {
	password := "test-password-sha256"

	// Generate a legacy SHA-256 hash using the deprecated function.
	legacyHash := hashPasswordForHistorySHA256(password)

	// Verify that the new verify function can still check legacy hashes.
	matched, err := verifyPasswordHistoryHash(password, legacyHash)
	require.NoError(t, err)
	assert.True(t, matched, "password should match its legacy SHA-256 hash")

	matched, err = verifyPasswordHistoryHash("wrong-password", legacyHash)
	require.NoError(t, err)
	assert.False(t, matched, "wrong password should not match legacy hash")
}

func TestVerifyPasswordHistoryHash_LegacySHA256Format(t *testing.T) {
	// Legacy SHA-256 hashes should be 64-char hex strings.
	legacyHash := hashPasswordForHistorySHA256("some-password")
	assert.Len(t, legacyHash, 64, "SHA-256 hex should be 64 chars")
	assert.False(t, legacyHash != "" && legacyHash[:10] == "$argon2id$", "legacy hash should not have argon2id prefix")
}

func TestPasswordHistoryValidation(t *testing.T) {
	const (
		matchingPassword = "Hist0ry!A2026Lp4$"
		otherPassword    = "Hist0ry!B2026Lp4$"
		// Valid prefix and parameters, but the hash contains invalid base64.
		malformedHash = "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$%%%"
	)
	matchingHash, err := createPasswordHistoryHash(matchingPassword)
	require.NoError(t, err)

	validators := map[string]func(context.Context, *Service, *historyUoW, string) error{
		"service check": func(ctx context.Context, service *Service, _ *historyUoW, password string) error {
			return service.CheckPasswordHistory(ctx, CheckPasswordHistoryCommand{
				UserID:   testUserID,
				Password: password,
				Limit:    5,
			})
		},
		"reuse validation": func(ctx context.Context, _ *Service, uow *historyUoW, password string) error {
			return ValidatePasswordNotReused(ctx, uow, testUserID, password, 5)
		},
		"transaction policy check": func(ctx context.Context, service *Service, uow *historyUoW, password string) error {
			return service.ValidatePasswordPolicyWithHistory(ctx, uow, testOrgID, testUserID, testUsername, password)
		},
	}
	tests := []struct {
		name       string
		password   string
		storedHash string
		algorithm  string
		wantCode   apperrors.Code
	}{
		{name: "argon2id match", password: matchingPassword, storedHash: matchingHash, wantCode: apperrors.CodeUnprocessableEntity},
		{name: "legacy match", password: matchingPassword, storedHash: hashPasswordForHistorySHA256(matchingPassword), wantCode: apperrors.CodeUnprocessableEntity},
		{name: "no match", password: otherPassword, storedHash: matchingHash},
		{name: "verification error", password: otherPassword, storedHash: malformedHash, wantCode: apperrors.CodeInternal},
		{name: "malformed legacy hash", password: otherPassword, storedHash: "not-a-hash", wantCode: apperrors.CodeInternal},
		{name: "empty hash", password: otherPassword, wantCode: apperrors.CodeInternal},
		{name: "unknown algorithm", password: otherPassword, storedHash: matchingHash, algorithm: "unknown", wantCode: apperrors.CodeInternal},
	}

	for validatorName, validate := range validators {
		t.Run(validatorName, func(t *testing.T) {
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					service, uow := newHistoryStack(5)
					uow.users.history = []userdomain.PasswordHistoryEntry{{
						UserID:       testUserID,
						PasswordHash: tt.storedHash,
						PasswordAlgo: tt.algorithm,
					}}

					err := validate(context.Background(), service, uow, tt.password)
					if tt.wantCode == "" {
						require.NoError(t, err)
						return
					}
					var appErr *apperrors.Error
					require.True(t, errors.As(err, &appErr), "error = %v, want *apperrors.Error", err)
					assert.Equal(t, tt.wantCode, appErr.Code)
					if tt.wantCode == apperrors.CodeUnprocessableEntity {
						assert.Equal(t, "password_history", appErr.Meta["rule"])
					}
				})
			}
		})
	}
}

func TestPasswordHistoryMatchBeforeCorruptionFailsClosed(t *testing.T) {
	service, uow := newHistoryStack(5)
	matchingHash, err := createPasswordHistoryHash("Hist0ry!A2026Lp4$")
	require.NoError(t, err)
	uow.users.history = []userdomain.PasswordHistoryEntry{
		{UserID: testUserID, PasswordHash: matchingHash, PasswordAlgo: userdomain.PasswordAlgorithmArgon2ID},
		{UserID: testUserID, PasswordHash: "", PasswordAlgo: userdomain.PasswordAlgorithmArgon2ID},
	}
	validators := map[string]func() error{
		"service check": func() error {
			return service.CheckPasswordHistory(context.Background(), CheckPasswordHistoryCommand{UserID: testUserID, Password: "Hist0ry!A2026Lp4$", Limit: 5})
		},
		"reuse validation": func() error {
			return ValidatePasswordNotReused(context.Background(), uow, testUserID, "Hist0ry!A2026Lp4$", 5)
		},
		"transaction policy check": func() error {
			return service.ValidatePasswordPolicyWithHistory(context.Background(), uow, testOrgID, testUserID, testUsername, "Hist0ry!A2026Lp4$")
		},
	}
	for name, validate := range validators {
		t.Run(name, func(t *testing.T) {
			var appErr *apperrors.Error
			require.ErrorAs(t, validate(), &appErr)
			assert.Equal(t, apperrors.CodeInternal, appErr.Code)
		})
	}
}

func TestPasswordHistoryLookupFailureFailsClosedForExplicitValidators(t *testing.T) {
	service, uow := newHistoryStack(5)
	uow.users.failRead = errors.New("history store unavailable")
	before := counterValue(t, "password_history_fail_open_total")

	if err := service.CheckPasswordHistory(context.Background(), CheckPasswordHistoryCommand{
		UserID: testUserID, Password: "Hist0ry!B2026Lp4$", Limit: 5,
	}); err == nil {
		t.Fatal("service history check must fail when history cannot be read")
	}
	if err := ValidatePasswordNotReused(context.Background(), uow, testUserID, "Hist0ry!B2026Lp4$", 5); err == nil {
		t.Fatal("explicit reuse validation must fail when history cannot be read")
	}
	if err := service.ValidatePasswordPolicyWithHistory(context.Background(), uow, testOrgID, testUserID, testUsername, "Hist0ry!B2026Lp4$"); err == nil {
		t.Fatal("transaction policy check must fail when history cannot be read")
	}
	if delta := counterValue(t, "password_history_fail_open_total") - before; delta != 0 {
		t.Fatalf("explicit validators must not increment fail-open metric: delta = %v", delta)
	}
}

func TestChangePasswordFailsClosedOnHistoryVerificationError(t *testing.T) {
	service, uow := newHistoryStack(5)
	notifications := &capturingNotificationPublisher{}
	service.Notifications = notifications
	uow.users.history = []userdomain.PasswordHistoryEntry{{
		UserID:       testUserID,
		PasswordHash: "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$%%%",
	}}

	_, _, err := service.ChangePassword(context.Background(), ChangePasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		OldPassword:      testPassword,
		NewPassword:      "Hist0ry!B2026Lp4$",
	})

	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr), "error = %v, want *apperrors.Error", err)
	assert.Equal(t, apperrors.CodeInternal, appErr.Code)
	assert.Nil(t, uow.users.updated, "password credential must not be updated")
	assert.Equal(t, testPasswordHash, uow.users.user.Credentials.PasswordHash)
	assert.Len(t, uow.users.history, 1, "no history entry may be appended")
	assert.Zero(t, uow.sessions.revocations, "no session may be revoked")
	assert.Zero(t, uow.tokens.revocations, "no token may be revoked")
	assert.Zero(t, uow.records.created, "no audit record may be written")
	assert.Zero(t, uow.outbox.enqueued, "no outbox event may be written")
	assert.Empty(t, notifications.commands, "no notification may be sent")
}

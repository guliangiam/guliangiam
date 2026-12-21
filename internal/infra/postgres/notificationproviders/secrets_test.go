package notificationproviders

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/guliangiam/guliangiam/internal/platform/crypto"
)

// 读取：子表同键覆盖 config 明文，并填充 domain.Secrets。
func TestRepository_GetByID_SecretRowOverridesConfig(t *testing.T) {
	const secretRowID = "00000000-0000-0000-0000-0000000000aa"
	sealed, err := crypto.GlobalFieldEncryptor().EncryptColumn(
		notificationProviderSecretAAD(secretRowID), "new-bot-token")
	require.NoError(t, err)

	mockDB := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return shared.NewMockRow([]any{
				"np-001", "org-001", "ses", "email", "https://hooks.example.com",
				"", []byte(`{"botToken":"stale","host":"h"}`), true, nil, nil, int64(1),
			}, nil)
		},
		QueryFn: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			require.Equal(t, queryListNotificationProviderSecrets, sql)
			return shared.NewMockRows([][]any{{"np-001", secretRowID, "botToken", sealed}}), nil
		},
	}

	provider, err := NewRepository(mockDB).GetByID(context.Background(), "np-001")
	require.NoError(t, err)
	assert.Equal(t, "new-bot-token", provider.Config["botToken"], "子表优先于 config 明文")
	assert.Equal(t, "h", provider.Config["host"])
	assert.Equal(t, map[string]string{"botToken": "new-bot-token"}, provider.Secrets)
}

// 写入：Create 只写子表，config 不再承载凭据；空串 secret 不产生行。
func TestRepository_Create_WritesSecretRows(t *testing.T) {
	const providerID = "provider-secret"
	var (
		statements []string
		args       [][]any
	)
	mockDB := &shared.MockDBTX{
		ExecFn: func(_ context.Context, sql string, values ...any) (pgconn.CommandTag, error) {
			statements = append(statements, sql)
			args = append(args, values)
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}

	provider := &domain.NotificationProvider{
		ID: providerID, OrganizationID: "org-1", Name: "smtp", ProviderType: "email",
		Config:  map[string]any{"host": "smtp.example.com"},
		Secrets: map[string]string{"app_secret": "s3cr3t-value", "password": ""},
	}
	require.NoError(t, NewRepository(mockDB).Create(context.Background(), provider))

	require.Len(t, statements, 3, "provider insert + secret upsert + stale-row delete")
	assert.Equal(t, queryInsertNotificationProvider, statements[0])
	assert.Equal(t, queryUpsertNotificationProviderSecret, statements[1])
	assert.Equal(t, queryDeleteNotificationProviderSecrets, statements[2])

	upsert := args[1]
	require.Len(t, upsert, 7)
	assert.Equal(t, "app_secret", upsert[3])
	sealed, ok := upsert[4].(string)
	require.True(t, ok)
	require.True(t, crypto.IsEnvelopeToken(sealed))
	opened, err := crypto.GlobalFieldEncryptor().DecryptEnvelopeFieldWithAAD(
		notificationProviderSecretAAD(upsert[0].(string)), sealed)
	require.NoError(t, err)
	assert.Equal(t, "s3cr3t-value", opened)
	assert.Equal(t, domain.FingerprintSecret("s3cr3t-value"), upsert[5])
	assert.Equal(t, []string{"app_secret"}, args[2][2], "只有非空凭据留在保留列表")
}

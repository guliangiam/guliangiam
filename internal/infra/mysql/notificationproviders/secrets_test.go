package notificationproviders

import (
	"context"
	"database/sql/driver"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	"github.com/guliangiam/guliangiam/internal/platform/crypto"
)

// captureIDArg 记录生成的密钥行 id，供后续参数用同一 id 做 AAD 校验。
type captureIDArg struct {
	target *string
}

func (c captureIDArg) Match(value driver.Value) bool {
	text, ok := value.(string)
	if !ok {
		return false
	}
	if _, err := uuid.Parse(text); err != nil {
		return false
	}
	*c.target = text
	return true
}

// secretEnvelopeArg 断言写入值是 envelope，且能用给定行 id 的 AAD 解回明文。
type secretEnvelopeArg struct {
	plaintext string
	rowID     func() string
}

func (e secretEnvelopeArg) Match(value driver.Value) bool {
	stored, ok := value.(string)
	if !ok || !crypto.IsEnvelopeToken(stored) {
		return false
	}
	opened, err := crypto.GlobalFieldEncryptor().DecryptEnvelopeFieldWithAAD(
		notificationProviderSecretAAD(e.rowID()), stored)
	return err == nil && opened == e.plaintext
}

func sealedSecret(t *testing.T, rowID, plaintext string) string {
	t.Helper()
	sealed, err := crypto.GlobalFieldEncryptor().EncryptColumn(notificationProviderSecretAAD(rowID), plaintext)
	require.NoError(t, err)
	return sealed
}

// 读取：新表同键覆盖 config 明文，并填充 domain.Secrets。
func TestNP_GetByID_SecretRowOverridesConfig(t *testing.T) {
	db, mock := newMockDBNP(t)
	defer db.Close()

	const secretRowID = "00000000-0000-0000-0000-0000000000aa"
	mock.ExpectQuery(regexp.QuoteMeta(queryGetNotificationProviderByID)).
		WithArgs(testNPID).
		WillReturnRows(sqlmock.NewRows(npCols()).AddRow(newNPRow(t)...))
	expectSecretsRows(mock, []driver.Value{testNPID, secretRowID, "botToken", sealedSecret(t, secretRowID, "new-bot-token")})

	r := NewRepository(db)
	p, err := r.GetByID(context.Background(), testNPID)
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, "new-bot-token", p.Config["botToken"], "子表优先于 config 明文")
	assert.Equal(t, map[string]string{"botToken": "new-bot-token"}, p.Secrets)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// List：一次 IN 查询覆盖整页，仍然以子表优先。
func TestNP_List_AppliesSecretRows(t *testing.T) {
	db, mock := newMockDBNP(t)
	defer db.Close()

	const secretRowID = "00000000-0000-0000-0000-0000000000bb"
	countArgs := []driver.Value{"", "", "", "", "", nil, nil}
	mock.ExpectQuery(regexp.QuoteMeta(queryCountNotificationProviders)).WithArgs(countArgs...).
		WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(int64(1)))
	listArgs := append(append([]driver.Value{}, countArgs...), 20, 0)
	mock.ExpectQuery(regexp.QuoteMeta(queryListNotificationProviders)).WithArgs(listArgs...).
		WillReturnRows(sqlmock.NewRows(npCols()).AddRow(newNPRow(t)...))
	expectSecretsRows(mock, []driver.Value{testNPID, secretRowID, "botToken", sealedSecret(t, secretRowID, "listed-token")})

	r := NewRepository(db)
	items, total, err := r.List(context.Background(), domain.ListQuery{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	assert.Equal(t, "listed-token", items[0].Config["botToken"])
	assert.NoError(t, mock.ExpectationsWereMet())
}

// 写入：Create 为每个非空 secret 生成一行（空串不写行），并删除未提交的旧行。
func TestNP_Create_WritesSecretRows(t *testing.T) {
	db, mock := newMockDBNP(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryInsertNotificationProvider)).
		WithArgs(testNPID, testOrgIDNP, testNPID, "my-lark", "lark",
			"https://open.larksuite.com/webhook", envelopeSecretArg{plaintext: "token-123"},
			[]byte(`{"region":"cn"}`), true, fixedNowNP, fixedNowNP, int64(1)).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectQuery(regexp.QuoteMeta(queryListNotificationProviderSecretIDs)).
		WithArgs(testNPID, testOrgIDNP).
		WillReturnRows(sqlmock.NewRows([]string{"secret_name", "id"}))

	var rowID string
	mock.ExpectExec(regexp.QuoteMeta(queryUpsertNotificationProviderSecret)).
		WithArgs(captureIDArg{target: &rowID}, testOrgIDNP, testNPID, "app_secret",
			secretEnvelopeArg{plaintext: "s3cr3t-value", rowID: func() string { return rowID }},
			domain.FingerprintSecret("s3cr3t-value"), fixedNowNP).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectExec(regexp.QuoteMeta(queryDeleteNotificationProviderSecretsPrefix+" AND secret_name NOT IN (?)")).
		WithArgs(testNPID, testOrgIDNP, "app_secret").
		WillReturnResult(sqlmock.NewResult(1, 0))

	r := NewRepository(db)
	err := r.Create(context.Background(), &domain.NotificationProvider{
		ID: testNPID, OrganizationID: testOrgIDNP, Name: "my-lark", ProviderType: "lark",
		WebhookURL: "https://open.larksuite.com/webhook", AccessToken: "token-123",
		Config: map[string]any{"region": "cn"},
		// 空串等于删除：不应产生任何行。
		Secrets:   map[string]string{"app_secret": "s3cr3t-value", "password": ""},
		IsEnabled: true, CreatedAt: fixedNowNP, UpdatedAt: fixedNowNP, Revision: int64(1),
	})
	require.NoError(t, err)
	assert.NotEmpty(t, rowID)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// 写入：Update 复用既有行 id，保证 AAD 绑定不被破坏。
func TestNP_Update_ReusesExistingSecretRowID(t *testing.T) {
	db, mock := newMockDBNP(t)
	defer db.Close()

	const existingRowID = "00000000-0000-0000-0000-0000000000cc"
	mock.ExpectExec(regexp.QuoteMeta(queryUpdateNotificationProvider)).
		WithArgs("my-lark", "lark", "https://open.larksuite.com/webhook",
			envelopeSecretArg{plaintext: "token-123"}, []byte(`{}`), true, fixedNowNP,
			testNPID, int64(1), testOrgIDNP).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(regexp.QuoteMeta(querySelectRevisionNotificationProvider)).
		WithArgs(testNPID, testOrgIDNP).
		WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(int64(2)))
	mock.ExpectQuery(regexp.QuoteMeta(queryListNotificationProviderSecretIDs)).
		WithArgs(testNPID, testOrgIDNP).
		WillReturnRows(sqlmock.NewRows([]string{"secret_name", "id"}).
			AddRow("app_secret", existingRowID))

	mock.ExpectExec(regexp.QuoteMeta(queryUpsertNotificationProviderSecret)).
		WithArgs(existingRowID, testOrgIDNP, testNPID, "app_secret",
			secretEnvelopeArg{plaintext: "rotated-value", rowID: func() string { return existingRowID }},
			domain.FingerprintSecret("rotated-value"), fixedNowNP).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(queryDeleteNotificationProviderSecretsPrefix+" AND secret_name NOT IN (?)")).
		WithArgs(testNPID, testOrgIDNP, "app_secret").
		WillReturnResult(sqlmock.NewResult(1, 0))

	r := NewRepository(db)
	err := r.Update(context.Background(), &domain.NotificationProvider{
		ID: testNPID, OrganizationID: testOrgIDNP, Name: "my-lark", ProviderType: "lark",
		WebhookURL: "https://open.larksuite.com/webhook", AccessToken: "token-123",
		Config:    map[string]any{},
		Secrets:   map[string]string{"app_secret": "rotated-value"},
		IsEnabled: true, UpdatedAt: fixedNowNP, Revision: int64(2),
	})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// 写入：空 map 表示清空——不 upsert，删除该 Provider 的全部密钥行。
func TestNP_Update_EmptySecretMapClearsRows(t *testing.T) {
	db, mock := newMockDBNP(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryUpdateNotificationProvider)).
		WithArgs("my-lark", "lark", "https://open.larksuite.com/webhook",
			envelopeSecretArg{plaintext: "token-123"}, []byte(`{}`), true, fixedNowNP,
			testNPID, int64(1), testOrgIDNP).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(regexp.QuoteMeta(querySelectRevisionNotificationProvider)).
		WithArgs(testNPID, testOrgIDNP).
		WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(int64(2)))
	mock.ExpectQuery(regexp.QuoteMeta(queryListNotificationProviderSecretIDs)).
		WithArgs(testNPID, testOrgIDNP).
		WillReturnRows(sqlmock.NewRows([]string{"secret_name", "id"}))
	mock.ExpectExec(regexp.QuoteMeta(queryDeleteNotificationProviderSecretsPrefix)).
		WithArgs(testNPID, testOrgIDNP).
		WillReturnResult(sqlmock.NewResult(1, 2))

	r := NewRepository(db)
	err := r.Update(context.Background(), &domain.NotificationProvider{
		ID: testNPID, OrganizationID: testOrgIDNP, Name: "my-lark", ProviderType: "lark",
		WebhookURL: "https://open.larksuite.com/webhook", AccessToken: "token-123",
		Config:    map[string]any{},
		Secrets:   map[string]string{},
		IsEnabled: true, UpdatedAt: fixedNowNP, Revision: int64(2),
	})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// 写入：nil 表示不动既有行（只改非敏感列时不触碰密钥子表）。
func TestNP_Update_NilSecretsLeaveRowsUntouched(t *testing.T) {
	db, mock := newMockDBNP(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryUpdateNotificationProvider)).
		WithArgs("my-lark", "lark", "https://open.larksuite.com/webhook",
			envelopeSecretArg{plaintext: "token-123"}, []byte(`{}`), true, fixedNowNP,
			testNPID, int64(1), testOrgIDNP).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(regexp.QuoteMeta(querySelectRevisionNotificationProvider)).
		WithArgs(testNPID, testOrgIDNP).
		WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(int64(2)))

	r := NewRepository(db)
	err := r.Update(context.Background(), &domain.NotificationProvider{
		ID: testNPID, OrganizationID: testOrgIDNP, Name: "my-lark", ProviderType: "lark",
		WebhookURL: "https://open.larksuite.com/webhook", AccessToken: "token-123",
		Config:    map[string]any{},
		IsEnabled: true, UpdatedAt: fixedNowNP, Revision: int64(2),
	})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

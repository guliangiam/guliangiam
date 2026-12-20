package notificationproviders

// notification_provider_secrets 是 MySQL 侧的凭据载体，语义与 PG 完全一致：
// 读取时新表覆盖 config 同键（缺失则回落到 config 明文），写入时只写新表。
// 与 PG 的差异只有方言：ON DUPLICATE KEY UPDATE 替代 ON CONFLICT，NOT IN (?)
// 展开替代 NOT (secret_name = ANY(?))，行 id 仍复用既有行以保持 AAD 绑定。

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/google/uuid"

	domain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	"github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	notificationProviderSecretTable  = "guliangiam.notification_provider_secrets"
	notificationProviderSecretColumn = "value_enc"
)

func notificationProviderSecretAAD(secretRowID string) crypto.AADContext {
	return crypto.AADContext{
		Table:   notificationProviderSecretTable,
		Column:  notificationProviderSecretColumn,
		PKValue: secretRowID,
	}
}

// loadProviderSecrets 返回按 provider 分组的明文凭据；一次 IN 查询服务整页，
// 避免 List 变成 N+1。
func (r Repository) loadProviderSecrets(ctx context.Context, providerIDs []string) (map[string]map[string]string, error) {
	if len(providerIDs) == 0 || !notificationProviderEncryptedMapper.IsEnabled() {
		return nil, nil
	}

	args := make([]interface{}, len(providerIDs))
	for i, id := range providerIDs {
		args[i] = id
	}
	query := queryListNotificationProviderSecretsPrefix + placeholdersN(len(providerIDs)) + queryListNotificationProviderSecretsSuffix
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]map[string]string, len(providerIDs))
	for rows.Next() {
		var providerID, rowID, name, stored string
		if err := rows.Scan(&providerID, &rowID, &name, &stored); err != nil {
			return nil, err
		}
		plaintext, err := openProviderSecret(rowID, stored)
		if err != nil {
			return nil, err
		}
		if out[providerID] == nil {
			out[providerID] = make(map[string]string, 1)
		}
		out[providerID][name] = plaintext
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, rowsErr
	}
	return out, nil
}

// applyProviderSecrets 把子表明文合并进 provider 视图：config 收到同名值
// （新表优先），Secrets 暴露写路径的权威集合。
func applyProviderSecrets(provider *domain.NotificationProvider, secrets map[string]string) {
	if len(secrets) == 0 {
		return
	}
	if provider.Config == nil {
		provider.Config = make(map[string]any, len(secrets))
	}
	for name, value := range secrets {
		provider.Config[name] = value
	}
	provider.Secrets = secrets
}

// applyPageSecrets 为整页 provider 补齐凭据。
func (r Repository) applyPageSecrets(ctx context.Context, providers []*domain.NotificationProvider) error {
	if len(providers) == 0 {
		return nil
	}
	ids := make([]string, 0, len(providers))
	for _, provider := range providers {
		ids = append(ids, provider.ID)
	}
	byProvider, err := r.loadProviderSecrets(ctx, ids)
	if err != nil {
		return err
	}
	for _, provider := range providers {
		applyProviderSecrets(provider, byProvider[provider.ID])
	}
	return nil
}

// replaceProviderSecrets 把 provider.Secrets 作为该 Provider 的完整凭据集合：
// 非空值逐条 upsert，本次未提交的旧行删除。nil 表示不动既有行。
func (r Repository) replaceProviderSecrets(ctx context.Context, provider *domain.NotificationProvider) error {
	if provider.Secrets == nil {
		return nil
	}
	existing, err := r.secretRowIDs(ctx, provider)
	if err != nil {
		return err
	}

	names := make([]string, 0, len(provider.Secrets))
	for name, plaintext := range provider.Secrets {
		if plaintext != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	for _, name := range names {
		// 信封绑定行 id；既有行必须复用原 id，否则覆盖写后无法解密。
		rowID := existing[name]
		if rowID == "" {
			rowID = uuid.NewString()
		}
		sealed, err := sealProviderSecret(rowID, provider.Secrets[name])
		if err != nil {
			return err
		}
		if _, err := r.db.ExecContext(ctx, queryUpsertNotificationProviderSecret,
			rowID, provider.OrganizationID, provider.ID, name, sealed,
			domain.FingerprintSecret(provider.Secrets[name]), provider.UpdatedAt,
		); err != nil {
			return err
		}
	}

	deleteQuery := queryDeleteNotificationProviderSecretsPrefix
	deleteArgs := make([]interface{}, 0, len(names)+2)
	deleteArgs = append(deleteArgs, provider.ID, provider.OrganizationID)
	if len(names) > 0 {
		deleteQuery += " AND secret_name NOT IN (" + placeholdersN(len(names)) + ")"
		for _, name := range names {
			deleteArgs = append(deleteArgs, name)
		}
	}
	if _, err := r.db.ExecContext(ctx, deleteQuery, deleteArgs...); err != nil {
		return err
	}
	return nil
}

// secretRowIDs 读取既有 secret_name → 行 id，供 upsert 保持 AAD 绑定。
func (r Repository) secretRowIDs(ctx context.Context, provider *domain.NotificationProvider) (map[string]string, error) {
	rows, err := r.db.QueryContext(ctx, queryListNotificationProviderSecretIDs, provider.ID, provider.OrganizationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]string, len(provider.Secrets))
	for rows.Next() {
		var name, rowID string
		if err := rows.Scan(&name, &rowID); err != nil {
			return nil, err
		}
		out[name] = rowID
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, rowsErr
	}
	return out, nil
}

func sealProviderSecret(secretRowID, plaintext string) (string, error) {
	sealed, err := notificationProviderEncryptedMapper.EncryptColumn(notificationProviderSecretAAD(secretRowID), plaintext)
	if err != nil {
		return "", apperrors.WrapInternalf(err, "encrypt %s.%s", notificationProviderSecretTable, notificationProviderSecretColumn)
	}
	return sealed, nil
}

// openProviderSecret 只接受 envelope；明文属于数据不变式破坏，按失败关闭处理。
func openProviderSecret(secretRowID, stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	plaintext, err := notificationProviderEncryptedMapper.DecryptEnvelopeColumn(notificationProviderSecretAAD(secretRowID), stored)
	if err == nil {
		return plaintext, nil
	}
	if errors.Is(err, crypto.ErrNotEnvelope) {
		return "", apperrors.NewInternalf(
			"%s.%s for secret row %s is not envelope-encrypted; restore the row from backup",
			notificationProviderSecretTable, notificationProviderSecretColumn, secretRowID)
	}
	return "", apperrors.WrapInternalf(err, "decrypt %s.%s for secret row %s",
		notificationProviderSecretTable, notificationProviderSecretColumn, secretRowID)
}

// placeholdersN 生成 n 个 "?" 的占位符串（n 只来自切片长度，值仍走参数绑定）。
func placeholdersN(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

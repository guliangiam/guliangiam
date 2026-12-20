package notificationledger

import (
	"encoding/json"
	"errors"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
	"github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// AAD 与 Postgres 适配器保持逐字一致（Table 带 guliangiam. 前缀），
// 这样同一行数据在两种方言下的密文信封语义相同，迁移/对账不会读不回来。
const (
	deliveryTable = "guliangiam.notification_deliveries"
	recipientCol  = "recipient_enc"
)

// recipientMapper 复用 v2 信封（AAD = v2|table|column|id）：密文不能被搬到
// 另一行或另一列打开。未配置密钥时保持明文，与其它 mysql 加密列一致。
var recipientMapper = mysqlshared.NewEncryptedFieldMapper()

func recipientAAD(id string) crypto.AADContext {
	return crypto.AADContext{Table: deliveryTable, Column: recipientCol, PKValue: id}
}

func sealRecipient(id, plaintext string) (string, error) {
	if !recipientMapper.IsEnabled() {
		return plaintext, nil
	}
	sealed, err := recipientMapper.EncryptColumn(recipientAAD(id), plaintext)
	if err != nil {
		return "", apperrors.WrapInternal(err, "seal notification recipient")
	}
	return sealed, nil
}

func openRecipient(id, stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	plaintext, err := recipientMapper.DecryptEnvelopeColumn(recipientAAD(id), stored)
	if err != nil {
		if errors.Is(err, crypto.ErrNotEnvelope) {
			// 密钥已配置但该行是明文：数据完整性错误，不能静默当明文用。
			if recipientMapper.IsEnabled() {
				return "", apperrors.NewInternalf(
					"%s.%s for delivery %s is not envelope-encrypted", deliveryTable, recipientCol, id)
			}
			return stored, nil
		}
		return "", apperrors.WrapInternal(err, "open notification recipient")
	}
	return plaintext, nil
}

func toDelivery(row deliveryRow) (*domain.Delivery, error) {
	delivery := &domain.Delivery{
		ID:                 row.ID,
		OrganizationID:     row.OrganizationID,
		EventID:            row.EventID,
		EventType:          row.EventType,
		UserID:             row.UserID,
		UserNotificationID: row.UserNotificationID,
		Channel:            domain.Channel(row.Channel),
		ProviderID:         row.ProviderID,
		ProviderKind:       row.ProviderKind,
		BindingID:          row.BindingID,
		TemplateVersionID:  row.TemplateVersionID,
		TemplateLocale:     row.TemplateLocale,
		RenderSource:       domain.RenderSource(row.RenderSource),
		Subject:            row.Subject,
		Content:            row.Content,
		RecipientMasked:    row.RecipientMasked,
		IdempotencyKey:     row.IdempotencyKey,
		FallbackOf:         row.FallbackOf,
		Status:             domain.DeliveryStatus(row.Status),
		Attempts:           row.Attempts,
		MaxAttempts:        row.MaxAttempts,
		AvailableAt:        row.AvailableAt,
		LockedBy:           row.LockedBy,
		LockedAt:           row.LockedAt,
		LeaseExpiresAt:     row.LeaseExpiresAt,
		ProviderMessageID:  row.ProviderMessageID,
		LastErrorCode:      row.LastErrorCode,
		LastError:          row.LastError,
		DeadAt:             row.DeadAt,
		SentAt:             row.SentAt,
		CreatedAt:          row.CreatedAt,
		UpdatedAt:          row.UpdatedAt,
		Revision:           row.Revision,
	}
	if len(row.Variables) > 0 {
		if err := json.Unmarshal(row.Variables, &delivery.Variables); err != nil {
			return nil, apperrors.WrapInternal(err, "decode notification delivery variables")
		}
	}
	return delivery, nil
}

// toDeliveryWithRecipient 只用于投递与重放路径；管理面列表走 masked 列。
func toDeliveryWithRecipient(row deliveryRow) (*domain.Delivery, error) {
	delivery, err := toDelivery(row)
	if err != nil {
		return nil, err
	}
	recipient, err := openRecipient(row.ID, row.RecipientEnc)
	if err != nil {
		return nil, err
	}
	delivery.Recipient = recipient
	return delivery, nil
}

func toEvent(row eventRow) *domain.Event {
	return &domain.Event{
		ID:              row.ID,
		OrganizationID:  row.OrganizationID,
		IdempotencyKey:  row.IdempotencyKey,
		EventType:       row.EventType,
		Source:          row.Source,
		OccurredAt:      row.OccurredAt,
		VariablesDigest: row.VariablesDigest,
		CreatedAt:       row.CreatedAt,
	}
}

func toAttempt(row attemptRow) *domain.Attempt {
	return &domain.Attempt{
		ID:                row.ID,
		OrganizationID:    row.OrganizationID,
		DeliveryID:        row.DeliveryID,
		AttemptNo:         row.AttemptNo,
		ProviderID:        row.ProviderID,
		ProviderKind:      row.ProviderKind,
		Status:            domain.DeliveryStatus(row.Status),
		ErrorClass:        domain.ErrorClass(row.ErrorClass),
		ProviderMessageID: row.ProviderMessageID,
		LatencyMS:         row.LatencyMS,
		CreatedAt:         row.CreatedAt,
	}
}

func toTemplate(row templateRow) domain.Template {
	template := domain.Template{
		ID:                  row.ID,
		ScopeOrganizationID: row.ScopeOrganizationID,
		EventType:           row.EventType,
		Channel:             domain.Channel(row.Channel),
		Locale:              row.Locale,
		CreatedAt:           row.CreatedAt,
		UpdatedAt:           row.UpdatedAt,
		Revision:            row.Revision,
	}
	if row.OrganizationID != nil {
		template.OrganizationID = *row.OrganizationID
	}
	return template
}

func toTemplateVersion(row templateVersionRow) (*domain.TemplateVersion, error) {
	version := &domain.TemplateVersion{
		ID:                  row.ID,
		TemplateID:          row.TemplateID,
		ScopeOrganizationID: row.ScopeOrganizationID,
		Version:             row.Version,
		Status:              domain.TemplateStatus(row.Status),
		BodyTemplate:        row.BodyTemplate,
		Format:              row.Format,
		Checksum:            row.Checksum,
		PublishedAt:         row.PublishedAt,
		RetiredAt:           row.RetiredAt,
		CreatedAt:           row.CreatedAt,
		UpdatedAt:           row.UpdatedAt,
		Revision:            row.Revision,
	}
	if row.OrganizationID != nil {
		version.OrganizationID = *row.OrganizationID
	}
	if row.SubjectTemplate != nil {
		version.SubjectTemplate = *row.SubjectTemplate
	}
	if row.SMSTemplateCode != nil {
		version.SMSTemplateCode = *row.SMSTemplateCode
	}
	if row.LinkPattern != nil {
		version.LinkPattern = *row.LinkPattern
	}
	if row.ReviewedBy != nil {
		version.ReviewedBy = *row.ReviewedBy
	}
	if len(row.VariablesSchema) > 0 {
		if err := json.Unmarshal(row.VariablesSchema, &version.Variables); err != nil {
			return nil, apperrors.WrapInternal(err, "decode notification template variables")
		}
	}
	return version, nil
}

func toPolicy(row policyRow, items []policyItemRow) *domain.ChannelPolicy {
	policy := &domain.ChannelPolicy{
		ID:                row.ID,
		OrganizationID:    row.OrganizationID,
		EventType:         row.EventType,
		Enabled:           row.IsEnabled,
		MandatoryEscalate: row.MandatoryEscalate,
		FallbackEligible:  row.FallbackEligible,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
		Revision:          row.Revision,
	}
	policy.Items = make([]domain.ChannelPolicyItem, 0, len(items))
	for _, item := range items {
		group := ""
		if item.ProviderGroup != nil {
			group = *item.ProviderGroup
		}
		policy.Items = append(policy.Items, domain.ChannelPolicyItem{
			ID:             item.ID,
			PolicyID:       item.PolicyID,
			OrganizationID: item.OrganizationID,
			Channel:        domain.Channel(item.Channel),
			Position:       item.Position,
			Priority:       item.Priority,
			Weight:         item.Weight,
			ProviderGroup:  group,
			CreatedAt:      item.CreatedAt,
			UpdatedAt:      item.UpdatedAt,
			Revision:       item.Revision,
		})
	}
	return policy
}

func toSuppression(row suppressionRow) *domain.Suppression {
	suppression := &domain.Suppression{
		ID:                  row.ID,
		ScopeOrganizationID: row.ScopeOrganizationID,
		Channel:             domain.Channel(row.Channel),
		RecipientHash:       row.RecipientHash,
		Reason:              domain.SuppressionReason(row.Reason),
		Source:              row.Source,
		ExpiresAt:           row.ExpiresAt,
		CreatedAt:           row.CreatedAt,
		UpdatedAt:           row.UpdatedAt,
		Revision:            row.Revision,
	}
	if row.OrganizationID != nil {
		suppression.OrganizationID = *row.OrganizationID
	}
	return suppression
}

func toEventPreference(row eventPreferenceRow) *domain.EventPreference {
	return &domain.EventPreference{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		UserID:         row.UserID,
		EventType:      row.EventType,
		Channel:        domain.Channel(row.Channel),
		Enabled:        row.Enabled,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
		Revision:       row.Revision,
	}
}

// nullableArg 把空串转成 SQL NULL：MySQL 的 CHAR(36) 可空外键列不能接受 ”。
func nullableArg(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// scopeOrganizationID 复刻 PG 的 COALESCE(NULLIF($n,”), 零 UUID)：
// 模板与抑制的 scope 列对平台级对象使用全零 UUID。
func scopeOrganizationID(organizationID string) string {
	if organizationID == "" {
		return "00000000-0000-0000-0000-000000000000"
	}
	return organizationID
}

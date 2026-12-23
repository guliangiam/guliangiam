package notifications

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	guuid "github.com/google/uuid"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/outbox/providers/audit"
)

// 422 语义错误 details 的键名（经 route.WriteError 序列化到错误信封
// error.details，契约见 openapi ErrorResponse.details）。集中成常量避免
// goconst 重复字面量，也让字段级原因的键与测试断言保持单一来源。
const (
	detailKeyField   = "field"
	detailKeyIndex   = "index"
	detailKeyValue   = "value"
	detailKeyReason  = "reason"
	detailKeyAllowed = "allowed"
)

// detailKeyField 的常见取值：被拒字段在错误 details 中的稳定名称。
const (
	detailFieldChannel = "channel"
	detailFieldLink    = "link"
)

// channelPolicyAuditNamespace 为删除策略派生确定性审计资源 ID。
//
// outbox.aggregate_id 是 UUID 列：把事件键（"*" 或 "notifications.broadcast.sent"）
// 直接当 resource_id 会在写 outbox 时触发 invalid input syntax for type uuid，
// 使策略 upsert/delete 恒 500。审计语义保留在 payload 的 event_type 字段。
var channelPolicyAuditNamespace = guuid.MustParse("2f6f1c8e-9a3d-4c57-8f21-6b0d5e7a4c93")

// channelPolicyAuditResourceID 为某租户的事件键生成稳定的审计资源 ID。
func channelPolicyAuditResourceID(organizationID, eventType string) string {
	return guuid.NewSHA1(channelPolicyAuditNamespace,
		[]byte(organizationID+":"+eventType)).String()
}

// channelPolicyItemNamespace 为策略项派生确定性主键。
//
// notification_channel_policy_items.id 是 UUID 列：此前新增策略项没有赋值，
// 空串直接触发 `invalid input syntax for type uuid: ""`，PUT 策略恒 500。
// 以 (租户, 事件键, 渠道) 派生后，同一策略重复提交得到同一项 ID，
// 删除重建也不会产生漂移的标识。
var channelPolicyItemNamespace = guuid.MustParse("6b2d9f14-3c78-4e0a-9b55-1a7c8d2e4f60")

func channelPolicyItemID(organizationID, eventType string, channel domain.Channel) string {
	return guuid.NewSHA1(channelPolicyItemNamespace,
		[]byte(organizationID+":"+eventType+":"+string(channel))).String()
}

// 治理面用例：模板中心、渠道策略、尝试明细、死信重放、测试发送、事件级订阅。
// 所有写操作都在同一事务内写审计（DES-017 §12.2），审计载荷不含收件人原值。

// ─── 模板 ──────────────────────────────────────────────────────────────────

// TemplateDTO 是模板键与代表版本的投影。
type TemplateDTO struct {
	ID             string                `json:"id"`
	OrganizationID string                `json:"organizationId"`
	EventType      string                `json:"eventType"`
	Channel        string                `json:"channel"`
	Locale         string                `json:"locale"`
	Version        *TemplateVersionDTO   `json:"version,omitempty"`
	Versions       []*TemplateVersionDTO `json:"versions,omitempty"`
	CreatedAt      string                `json:"createdAt"`
	UpdatedAt      string                `json:"updatedAt"`
	Revision       int64                 `json:"revision"`
}

// TemplateVariableDTO 是版本冻结的变量 schema 项。
type TemplateVariableDTO struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	Example  string `json:"example,omitempty"`
}

// TemplateVersionDTO 是一个不可变版本。
type TemplateVersionDTO struct {
	ID              string                `json:"id"`
	TemplateID      string                `json:"templateId"`
	Version         int                   `json:"version"`
	Status          string                `json:"status"`
	SubjectTemplate string                `json:"subjectTemplate"`
	BodyTemplate    string                `json:"bodyTemplate"`
	Format          string                `json:"format"`
	Variables       []TemplateVariableDTO `json:"variables"`
	SMSTemplateCode string                `json:"smsTemplateCode"`
	LinkPattern     string                `json:"linkPattern"`
	Checksum        string                `json:"checksum"`
	ReviewedBy      string                `json:"reviewedBy"`
	PublishedAt     *time.Time            `json:"publishedAt"`
	RetiredAt       *time.Time            `json:"retiredAt"`
	CreatedAt       string                `json:"createdAt"`
	UpdatedAt       string                `json:"updatedAt"`
}

// TemplateListQuery 过滤模板列表。
type TemplateListQuery struct {
	OrganizationID string
	EventType      string
	Channel        string
	Locale         string
	Status         string
	Page           int
	PageSize       int
}

// ListTemplates 列出模板（含代表版本）。
func (s Service) ListTemplates(ctx context.Context, query TemplateListQuery) ([]*TemplateDTO, int64, error) {
	scoped, err := s.ledger()
	if err != nil {
		return nil, 0, err
	}
	items, total, err := scoped.NotificationTemplates().List(ctx, domain.TemplateListQuery{
		OrganizationID: query.OrganizationID,
		EventType:      query.EventType,
		Channel:        query.Channel,
		Locale:         query.Locale,
		Status:         query.Status,
		Page:           query.Page,
		PageSize:       query.PageSize,
	})
	if err != nil {
		return nil, 0, err
	}
	dtos := make([]*TemplateDTO, 0, len(items))
	for _, item := range items {
		dtos = append(dtos, toTemplateDTO(item))
	}
	return dtos, total, nil
}

// GetTemplate 返回模板与全部版本。
func (s Service) GetTemplate(ctx context.Context, organizationID, id string) (*TemplateDTO, error) {
	scoped, err := s.ledger()
	if err != nil {
		return nil, err
	}
	template, versions, err := scoped.NotificationTemplates().GetByID(ctx, organizationID, id)
	if err != nil {
		return nil, err
	}
	dto := &TemplateDTO{
		ID:             template.ID,
		OrganizationID: template.OrganizationID,
		EventType:      template.EventType,
		Channel:        string(template.Channel),
		Locale:         template.Locale,
		CreatedAt:      template.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      template.UpdatedAt.Format(time.RFC3339),
		Revision:       template.Revision,
	}
	for _, version := range versions {
		item := toTemplateVersionDTO(version)
		dto.Versions = append(dto.Versions, item)
		if dto.Version == nil && version.Status == domain.TemplatePublished {
			dto.Version = item
		}
	}
	if dto.Version == nil && len(dto.Versions) > 0 {
		dto.Version = dto.Versions[0]
	}
	return dto, nil
}

// TemplateContentInput 是创建/更新版本的正文。
type TemplateContentInput struct {
	SubjectTemplate string
	BodyTemplate    string
	Format          string
	Variables       []TemplateVariableDTO
	SMSTemplateCode string
	LinkPattern     string
}

// CreateTemplateCommand 创建模板键 + 第一版 draft。
type CreateTemplateCommand struct {
	OrganizationID string
	EventType      string
	Channel        string
	Locale         string
	Content        TemplateContentInput
	Actor          Actor
}

// CreateTemplate 创建一个模板键及其 v1 draft。同键已存在时直接追加新 draft 版本。
func (s Service) CreateTemplate(ctx context.Context, command CreateTemplateCommand) (*TemplateDTO, error) {
	eventType := strings.TrimSpace(command.EventType)
	if eventType == "" || !IsRegisteredEvent(eventType) {
		return nil, errUnknownEvent(eventType)
	}
	channel, ok := domain.ParseChannel(command.Channel)
	if !ok {
		return nil, unsupportedChannelError(detailFieldChannel, -1, command.Channel)
	}
	locale := defaultLocale(command.Locale)
	if err := validateTemplateContent(command.Content, channel); err != nil {
		return nil, err
	}

	now := s.Clock.Now()
	templateID, err := s.newID("notification template")
	if err != nil {
		return nil, err
	}
	versionID, err := s.newID("notification template version")
	if err != nil {
		return nil, err
	}

	var created *domain.Template
	var createdVersion *domain.TemplateVersion
	err = s.withinTx(ctx, func(ctx context.Context, tx appuow.UnitOfWork, core appuow.NotificationCoreUoW) error {
		repo := core.NotificationTemplates()
		existing, findErr := findTemplate(ctx, repo, command.OrganizationID, eventType, channel, locale)
		if findErr != nil {
			return findErr
		}
		var template *domain.Template
		if existing != nil {
			template = existing
		} else {
			template = &domain.Template{
				ID:             templateID,
				OrganizationID: command.OrganizationID,
				EventType:      eventType,
				Channel:        channel,
				Locale:         locale,
				CreatedAt:      now,
				UpdatedAt:      now,
			}
			if createErr := repo.CreateTemplate(ctx, template); createErr != nil {
				return createErr
			}
		}
		next, nextErr := repo.NextVersion(ctx, template.ID)
		if nextErr != nil {
			return nextErr
		}
		version := buildTemplateVersion(versionID, template, next, command.Content, now)
		if createErr := repo.CreateVersion(ctx, version); createErr != nil {
			return createErr
		}
		created = template
		createdVersion = version
		return s.auditWrite(ctx, tx, command.Actor, command.OrganizationID,
			"notification_templates", "notification_templates.created", template.ID, eventType,
			map[string]any{"channel": string(channel), "locale": locale, "version": next})
	})
	if err != nil {
		return nil, err
	}
	return &TemplateDTO{
		ID:             created.ID,
		OrganizationID: created.OrganizationID,
		EventType:      created.EventType,
		Channel:        string(created.Channel),
		Locale:         created.Locale,
		Version:        toTemplateVersionDTO(createdVersion),
		Versions:       []*TemplateVersionDTO{toTemplateVersionDTO(createdVersion)},
		CreatedAt:      created.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      created.UpdatedAt.Format(time.RFC3339),
		Revision:       created.Revision,
	}, nil
}

// UpdateTemplateDraftCommand 只允许改 draft 版本。
type UpdateTemplateDraftCommand struct {
	OrganizationID string
	// TemplateID 是路径上的模板 ID；VersionID 必须属于该模板，
	// 否则返回 404（跨模板改版本与不存在不可区分）。
	TemplateID string
	VersionID  string
	Content    TemplateContentInput
	Actor      Actor
}

// UpdateTemplateDraft 修改 draft 版本内容（published 不可原地修改）。
func (s Service) UpdateTemplateDraft(ctx context.Context, command UpdateTemplateDraftCommand) error {
	return s.withinTx(ctx, func(ctx context.Context, tx appuow.UnitOfWork, core appuow.NotificationCoreUoW) error {
		repo := core.NotificationTemplates()
		version, err := repo.GetVersion(ctx, command.OrganizationID, command.VersionID)
		if err != nil {
			return err
		}
		if version.TemplateID != command.TemplateID {
			return apperrors.NewNotFound("notification template version not found")
		}
		if version.Status != domain.TemplateDraft {
			return apperrors.NewConflict("only draft template versions can be edited")
		}
		template, _, getErr := repo.GetByID(ctx, command.OrganizationID, version.TemplateID)
		if getErr != nil {
			return getErr
		}
		if err := validateTemplateContent(command.Content, template.Channel); err != nil {
			return err
		}
		version.SubjectTemplate = command.Content.SubjectTemplate
		version.BodyTemplate = command.Content.BodyTemplate
		version.Format = defaultFormat(command.Content.Format)
		version.Variables = toDomainVariables(command.Content.Variables)
		version.SMSTemplateCode = command.Content.SMSTemplateCode
		version.LinkPattern = command.Content.LinkPattern
		version.Checksum = templateChecksum(version)
		if updateErr := repo.UpdateDraftVersion(ctx, version); updateErr != nil {
			return updateErr
		}
		return s.auditWrite(ctx, tx, command.Actor, command.OrganizationID,
			"notification_templates", "notification_templates.updated", version.ID, "",
			map[string]any{"version": version.Version})
	})
}

// TransitionTemplateVersion 执行 submit/publish/retire 状态迁移。
//
// templateID 来自路径，用于校验 versionID 的归属：同一路径不再混用
// "模板 ID" 与 "版本 ID" 两种语义。
func (s Service) TransitionTemplateVersion(ctx context.Context, action, organizationID, templateID, versionID, reviewedBy string, actor Actor) error {
	action = strings.ToLower(strings.TrimSpace(action))
	now := s.Clock.Now()
	return s.withinTx(ctx, func(ctx context.Context, tx appuow.UnitOfWork, core appuow.NotificationCoreUoW) error {
		repo := core.NotificationTemplates()
		version, err := repo.GetVersion(ctx, organizationID, versionID)
		if err != nil {
			return err
		}
		if version.TemplateID != templateID {
			return apperrors.NewNotFound("notification template version not found")
		}
		switch action {
		case "submit":
			if err := repo.SubmitVersion(ctx, organizationID, versionID); err != nil {
				return err
			}
		case "publish":
			if err := repo.PublishVersion(ctx, organizationID, versionID, reviewedBy, now); err != nil {
				return err
			}
		case "retire":
			if err := repo.RetireVersion(ctx, organizationID, versionID, now); err != nil {
				return err
			}
		default:
			// 422 语义校验（开发规范 4.14.1）：action 路径参数可解析，但不在
			// submit/publish/retire 闭集内；调用方更换动作即可成功。
			return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity,
				fmt.Sprintf("unsupported template action %q", action),
				map[string]any{
					detailKeyField:   "action",
					detailKeyValue:   action,
					detailKeyReason:  "unsupported_template_action",
					detailKeyAllowed: []string{"submit", "publish", "retire"},
				})
		}
		return s.auditWrite(ctx, tx, actor, organizationID,
			"notification_templates", "notification_templates."+action, versionID, "",
			map[string]any{"reviewed_by": reviewedBy})
	})
}

// PreviewTemplateCommand 渲染样例。
type PreviewTemplateCommand struct {
	OrganizationID string
	EventKey       string
	UserID         string
	Locale         string
	Variables      map[string]any
	Title          string
	Content        string
	Link           string
}

// PreviewTemplate 复用发布器的渲染链（不写台账）。
func (s Service) PreviewTemplate(ctx context.Context, command PreviewTemplateCommand) (*PreviewResult, error) {
	if s.Publisher == nil {
		return nil, apperrors.NewInternal("notification publisher is not configured")
	}
	return s.Publisher.Preview(ctx, PreviewRequest{
		EventKey:       command.EventKey,
		OrganizationID: command.OrganizationID,
		UserID:         command.UserID,
		Variables:      command.Variables,
		Locale:         command.Locale,
		Title:          command.Title,
		Content:        command.Content,
		Link:           command.Link,
	})
}

// ─── 渠道策略 ──────────────────────────────────────────────────────────────

// ChannelPolicyItemDTO 是策略中的一个渠道项。
type ChannelPolicyItemDTO struct {
	Channel       string `json:"channel"`
	Position      int    `json:"position"`
	Priority      int    `json:"priority"`
	Weight        int    `json:"weight"`
	ProviderGroup string `json:"providerGroup,omitempty"`
}

// ChannelPolicyDTO 是租户渠道覆盖。
type ChannelPolicyDTO struct {
	OrganizationID    string                 `json:"organizationId"`
	EventType         string                 `json:"eventType"`
	Enabled           bool                   `json:"enabled"`
	MandatoryEscalate bool                   `json:"mandatoryEscalate"`
	FallbackEligible  *bool                  `json:"fallbackEligible"`
	Items             []ChannelPolicyItemDTO `json:"items"`
	UpdatedAt         string                 `json:"updatedAt"`
	Revision          int64                  `json:"revision"`
}

// ListChannelPolicies 列出本租户覆盖。
func (s Service) ListChannelPolicies(ctx context.Context, organizationID string) ([]*ChannelPolicyDTO, error) {
	if err := requireOrganizationID(organizationID); err != nil {
		return nil, err
	}
	scoped, err := s.ledger()
	if err != nil {
		return nil, err
	}
	policies, err := scoped.NotificationPolicies().List(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	dtos := make([]*ChannelPolicyDTO, 0, len(policies))
	for _, policy := range policies {
		dtos = append(dtos, toChannelPolicyDTO(policy))
	}
	return dtos, nil
}

// UpsertChannelPolicyCommand 写入租户覆盖。
type UpsertChannelPolicyCommand struct {
	OrganizationID    string
	EventType         string
	Enabled           bool
	MandatoryEscalate bool
	FallbackEligible  *bool
	Items             []ChannelPolicyItemDTO
	Actor             Actor
}

// UpsertChannelPolicy 替换某事件键的覆盖与渠道项。
func (s Service) UpsertChannelPolicy(ctx context.Context, command UpsertChannelPolicyCommand) (*ChannelPolicyDTO, error) {
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return nil, err
	}
	eventType := strings.TrimSpace(command.EventType)
	if eventType == "" {
		return nil, apperrors.NewInvalidArgument("eventType is required")
	}
	if eventType != "*" && !IsRegisteredEvent(eventType) && !strings.HasSuffix(eventType, ".*") {
		return nil, errUnknownEvent(eventType)
	}

	now := s.Clock.Now()
	policyID, err := s.newID("notification channel policy")
	if err != nil {
		return nil, err
	}
	policy := &domain.ChannelPolicy{
		ID:                policyID,
		OrganizationID:    command.OrganizationID,
		EventType:         eventType,
		Enabled:           command.Enabled,
		MandatoryEscalate: command.MandatoryEscalate,
		FallbackEligible:  command.FallbackEligible,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	seen := map[Channel]bool{}
	for index, item := range command.Items {
		channel, ok := domain.ParseChannel(item.Channel)
		if !ok {
			return nil, unsupportedChannelError(
				fmt.Sprintf("items[%d].channel", index), index, item.Channel)
		}
		if seen[channel] {
			// 422 语义校验（开发规范 4.14.1）：请求体可解析、channel 也是合法闭集值，
			// 但同一策略 items 内渠道重复；调用方删掉重复项即可成功。details 定位到
			// 数组下标字段。消息保留 "must" 语义 marker：check-error-semantics 只扫描
			// 400 构造，若此处被回退成 NewInvalidArgument，会因 marker 立即被判失败。
			return nil, apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity,
				fmt.Sprintf("duplicate channel %q in policy; each channel must appear at most once in items", item.Channel),
				map[string]any{
					detailKeyField:  fmt.Sprintf("items[%d].channel", index),
					detailKeyIndex:  index,
					detailKeyValue:  item.Channel,
					detailKeyReason: "duplicate_channel_in_policy",
				})
		}
		seen[channel] = true
		position := item.Position
		if position == 0 && index > 0 {
			position = index
		}
		policy.Items = append(policy.Items, domain.ChannelPolicyItem{
			ID:             channelPolicyItemID(command.OrganizationID, eventType, channel),
			PolicyID:       policyID,
			OrganizationID: command.OrganizationID,
			Channel:        channel,
			Position:       position,
			Priority:       item.Priority,
			Weight:         item.Weight,
			ProviderGroup:  item.ProviderGroup,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
	}

	err = s.withinTx(ctx, func(ctx context.Context, tx appuow.UnitOfWork, core appuow.NotificationCoreUoW) error {
		if upsertErr := core.NotificationPolicies().Upsert(ctx, policy); upsertErr != nil {
			return upsertErr
		}
		// 审计 resource_id 必须是 UUID（outbox.aggregate_id 为 UUID 列），
		// 使用策略主键而不是事件键；事件键保留在 payload 里。
		return s.auditWrite(ctx, tx, command.Actor, command.OrganizationID,
			"notification_channel_policies", "notification_policies.upserted", policyID,
			"", map[string]any{
				"event_type": eventType,
				"channels":   len(policy.Items),
				"enabled":    command.Enabled,
			})
	})
	if err != nil {
		return nil, err
	}
	return toChannelPolicyDTO(policy), nil
}

// DeleteChannelPolicy 删除覆盖（回到平台默认）。
func (s Service) DeleteChannelPolicy(ctx context.Context, organizationID, eventType string, actor Actor) error {
	if err := requireOrganizationID(organizationID); err != nil {
		return err
	}
	return s.withinTx(ctx, func(ctx context.Context, tx appuow.UnitOfWork, core appuow.NotificationCoreUoW) error {
		if err := core.NotificationPolicies().Delete(ctx, organizationID, strings.TrimSpace(eventType)); err != nil {
			return err
		}
		// 删除没有策略主键可引用：用 (租户, 事件键) 派生稳定 UUID，
		// 避免把 "notifications.broadcast.sent" 这类键写进 UUID 列导致 500。
		return s.auditWrite(ctx, tx, actor, organizationID,
			"notification_channel_policies", "notification_policies.deleted",
			channelPolicyAuditResourceID(organizationID, eventType), "",
			map[string]any{"event_type": eventType})
	})
}

// ─── 事件级订阅 ────────────────────────────────────────────────────────────

// EventPreferenceDTO 是事件级用户偏好。
type EventPreferenceDTO struct {
	EventType string `json:"eventType"`
	Channel   string `json:"channel"`
	Enabled   bool   `json:"enabled"`
}

// ListEventPreferences 返回当前用户的订阅视图（含注册表默认）。
func (s Service) ListEventPreferences(ctx context.Context, organizationID, userID string) ([]*EventPreferenceDTO, error) {
	if err := requireOrganizationID(organizationID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(userID) == "" {
		return nil, apperrors.NewInvalidArgument("userId is required")
	}
	scoped, err := s.ledger()
	if err != nil {
		return nil, err
	}
	stored, err := scoped.NotificationEventPreferences().ListForUser(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}
	overrides := make(map[string]bool, len(stored))
	for _, preference := range stored {
		overrides[preference.EventType+"|"+string(preference.Channel)] = preference.Enabled
	}

	// 先展开注册表默认，再用用户覆盖覆盖，保证界面拿到的是完整视图。
	dtos := make([]*EventPreferenceDTO, 0, len(stored)+8)
	for _, eventKey := range RegisteredEvents() {
		for _, channel := range DefaultChannels(eventKey) {
			enabled := true
			if value, ok := overrides[eventKey+"|"+string(channel)]; ok {
				enabled = value
			}
			dtos = append(dtos, &EventPreferenceDTO{
				EventType: eventKey,
				Channel:   string(channel),
				Enabled:   enabled,
			})
		}
	}
	return dtos, nil
}

// UpdateEventPreferences 写入事件级偏好。
func (s Service) UpdateEventPreferences(ctx context.Context, organizationID, userID string, preferences []EventPreferenceDTO, actor Actor) error {
	if err := requireOrganizationID(organizationID); err != nil {
		return err
	}
	if strings.TrimSpace(userID) == "" {
		return apperrors.NewInvalidArgument("userId is required")
	}
	now := s.Clock.Now()
	items := make([]*domain.EventPreference, 0, len(preferences))
	for index, preference := range preferences {
		eventType := strings.TrimSpace(preference.EventType)
		if !IsRegisteredEvent(eventType) {
			return errUnknownEvent(eventType)
		}
		channel, ok := domain.ParseChannel(preference.Channel)
		if !ok {
			return unsupportedChannelError(
				fmt.Sprintf("items[%d].channel", index), index, preference.Channel)
		}
		items = append(items, &domain.EventPreference{
			OrganizationID: organizationID,
			UserID:         userID,
			EventType:      eventType,
			Channel:        channel,
			Enabled:        preference.Enabled,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
	}
	return s.withinTx(ctx, func(ctx context.Context, tx appuow.UnitOfWork, core appuow.NotificationCoreUoW) error {
		if err := core.NotificationEventPreferences().UpsertMany(ctx, organizationID, userID, items); err != nil {
			return err
		}
		return s.auditWrite(ctx, tx, actor, organizationID,
			"notification_event_preferences", "notification_subscriptions.updated", userID, "",
			map[string]any{"items": len(items)})
	})
}

// ─── 重放与测试发送 ────────────────────────────────────────────────────────

// RetryDelivery 重放一条死信/失败投递。
//
// 返回实际入队结果而不是投递快照：重放请求返回 200 只代表"已受理"，
// 调用方必须按 Enqueued/Failed 区分是否真正回到队列。
func (s Service) RetryDelivery(ctx context.Context, organizationID, deliveryID, reason string, actor Actor) (*ReplayResult, error) {
	if s.Publisher == nil {
		return nil, apperrors.NewInternal("notification publisher is not configured")
	}
	return s.Publisher.Replay(ctx, ReplayRequest{
		OrganizationID: organizationID,
		DeliveryIDs:    []string{deliveryID},
		Reason:         reason,
		Actor:          actor,
	})
}

// TestSendCommand 是测试发送命令：限目标、限渠道、写审计。
type TestSendCommand struct {
	OrganizationID string
	ProviderID     string
	Channel        string
	Recipient      string
	EventKey       string
	Subject        string
	Content        string
	Variables      map[string]any
	Actor          Actor
}

// SendTest 发送一条测试消息（不写收件箱，不做偏好判断）。
func (s Service) SendTest(ctx context.Context, command TestSendCommand) (*DirectSendResult, error) {
	if s.Publisher == nil {
		return nil, apperrors.NewInternal("notification publisher is not configured")
	}
	channel, ok := domain.ParseChannel(command.Channel)
	if !ok || !channel.IsExternal() {
		// 422 语义校验（开发规范 4.14.1）：channel 字段存在且请求体可解析，但取值不满足
		// 「测试发送必须走外部 provider 渠道」的规则——未知值或 in-app 收件箱渠道都无法
		// 触发 provider 测试发送；调用方更换 channel 即可成功。details.field 定位字段，
		// allowed 给出可改的外部渠道闭集。消息保留 "must" marker，回退为 400 时会被
		// check-error-semantics 捕获（原措辞 "requires an external channel" 不在 marker 集）。
		return nil, apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity,
			"test send requires an external channel; channel must be one of the external provider channels and must not be the in-app inbox",
			map[string]any{
				detailKeyField:   detailFieldChannel,
				detailKeyValue:   command.Channel,
				detailKeyReason:  "external_channel_required_for_test_send",
				detailKeyAllowed: externalChannelValues(),
			})
	}
	return s.Publisher.PublishDirect(ctx, DirectSendRequest{
		OrganizationID: command.OrganizationID,
		EventKey:       defaultIfEmpty(command.EventKey, "notifications.broadcast.sent"),
		Channel:        channel,
		ProviderID:     command.ProviderID,
		Recipients:     []string{command.Recipient},
		Subject:        command.Subject,
		Content:        command.Content,
		Variables:      command.Variables,
		Source:         "test",
		Actor:          command.Actor,
	})
}

// externalChannelValues 返回外部渠道的字符串取值，作为 422 details.allowed。
// 闭集与 domain.ExternalChannels() 保持单一来源，避免错误详情与域枚举漂移。
func externalChannelValues() []string {
	channels := domain.ExternalChannels()
	values := make([]string, 0, len(channels))
	for _, channel := range channels {
		values = append(values, string(channel))
	}
	return values
}

// channelValues 返回全部受支持渠道（含 inapp）的字符串取值，作为渠道闭集
// 校验失败时的 422 details.allowed；单一来源为 domain.SupportedChannels。
func channelValues() []string {
	values := make([]string, 0, len(domain.SupportedChannels))
	for _, channel := range domain.SupportedChannels {
		values = append(values, string(channel))
	}
	return values
}

// unsupportedChannelError 构造「channel 取值不在闭集内」的 422 语义错误
// （开发规范 4.14.1）。field 是请求字段路径，数组项由调用方格式化为
// items[i].channel 并传入非负 index（同时落 details.index，与重复渠道站点一致）；
// index < 0 表示标量字段。details 携带 field/index/value/reason/allowed。
func unsupportedChannelError(field string, index int, value string) error {
	meta := map[string]any{
		detailKeyField:   field,
		detailKeyValue:   value,
		detailKeyReason:  "unsupported_notification_channel",
		detailKeyAllowed: channelValues(),
	}
	if index >= 0 {
		meta[detailKeyIndex] = index
	}
	return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity,
		fmt.Sprintf("unsupported notification channel %q", value), meta)
}

// ─── 内部辅助 ──────────────────────────────────────────────────────────────

func (s Service) auditWrite(
	ctx context.Context,
	tx appuow.UnitOfWork,
	actor Actor,
	organizationID, resourceType, action, resourceID, eventType string,
	payload map[string]any,
) error {
	return audit.EmbedAuditEvent(
		s.Clock, tx, ctx,
		actor.IP, actor.UserAgent, actor.Surface, actor.RequestID, actor.TraceID,
		organizationID, actor.ID,
		action, resourceType, resourceID,
		"notification", defaultIfEmpty(eventType, action),
		payload,
	)
}

func defaultIfEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func defaultLocale(locale string) string {
	if strings.TrimSpace(locale) == "" {
		return "zh-CN"
	}
	return strings.TrimSpace(locale)
}

func defaultFormat(format string) string {
	switch strings.TrimSpace(strings.ToLower(format)) {
	case "html":
		return "html"
	case "markdown":
		return "markdown"
	default:
		return "text"
	}
}

func validateTemplateContent(content TemplateContentInput, channel Channel) error {
	if strings.TrimSpace(content.BodyTemplate) == "" {
		return apperrors.NewInvalidArgument("bodyTemplate is required")
	}
	if channel != ChannelSMS && channel != ChannelInApp && strings.TrimSpace(content.SubjectTemplate) == "" {
		return apperrors.NewInvalidArgument("subjectTemplate is required")
	}
	if strings.TrimSpace(content.LinkPattern) != "" {
		if err := validateRelativeLink(strings.TrimSpace(content.LinkPattern)); err != nil {
			return err
		}
	}
	for _, variable := range content.Variables {
		if strings.TrimSpace(variable.Name) == "" {
			return apperrors.NewInvalidArgument("template variable name is required")
		}
	}
	return nil
}

func toDomainVariables(items []TemplateVariableDTO) []domain.TemplateVariable {
	if len(items) == 0 {
		return nil
	}
	out := make([]domain.TemplateVariable, 0, len(items))
	for _, item := range items {
		out = append(out, domain.TemplateVariable{
			Name:     strings.TrimSpace(item.Name),
			Type:     defaultIfEmpty(item.Type, "string"),
			Required: item.Required,
			Example:  item.Example,
		})
	}
	return out
}

func buildTemplateVersion(id string, template *domain.Template, version int, content TemplateContentInput, now time.Time) *domain.TemplateVersion {
	item := &domain.TemplateVersion{
		ID:              id,
		TemplateID:      template.ID,
		OrganizationID:  template.OrganizationID,
		Version:         version,
		Status:          domain.TemplateDraft,
		SubjectTemplate: content.SubjectTemplate,
		BodyTemplate:    content.BodyTemplate,
		Format:          defaultFormat(content.Format),
		Variables:       toDomainVariables(content.Variables),
		SMSTemplateCode: content.SMSTemplateCode,
		LinkPattern:     content.LinkPattern,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	item.Checksum = templateChecksum(item)
	return item
}

// templateChecksum 冻结版本指纹，用于审校与回滚比对。
func templateChecksum(version *domain.TemplateVersion) string {
	variables := make([]string, 0, len(version.Variables))
	for _, item := range version.Variables {
		variables = append(variables, item.Name)
	}
	sort.Strings(variables)
	payload, _ := json.Marshal(map[string]any{
		"subject":   version.SubjectTemplate,
		"body":      version.BodyTemplate,
		"format":    version.Format,
		"variables": variables,
		"link":      version.LinkPattern,
		"sms":       version.SMSTemplateCode,
	})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func findTemplate(
	ctx context.Context,
	repo domain.TemplateRepository,
	organizationID, eventType string,
	channel Channel,
	locale string,
) (*domain.Template, error) {
	items, _, err := repo.List(ctx, domain.TemplateListQuery{
		OrganizationID: organizationID,
		EventType:      eventType,
		Channel:        string(channel),
		Locale:         locale,
		Page:           1,
		PageSize:       50,
	})
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.Template.EventType == eventType &&
			item.Template.Channel == channel &&
			item.Template.Locale == locale &&
			item.Template.OrganizationID == organizationID {
			template := item.Template
			return &template, nil
		}
	}
	return nil, nil
}

func toTemplateDTO(item *domain.TemplateWithVersion) *TemplateDTO {
	if item == nil {
		return nil
	}
	dto := &TemplateDTO{
		ID:             item.Template.ID,
		OrganizationID: item.Template.OrganizationID,
		EventType:      item.Template.EventType,
		Channel:        string(item.Template.Channel),
		Locale:         item.Template.Locale,
		CreatedAt:      item.Template.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      item.Template.UpdatedAt.Format(time.RFC3339),
		Revision:       item.Template.Revision,
	}
	if item.Version != nil {
		dto.Version = toTemplateVersionDTO(item.Version)
	}
	return dto
}

func toTemplateVersionDTO(version *domain.TemplateVersion) *TemplateVersionDTO {
	if version == nil {
		return nil
	}
	dto := &TemplateVersionDTO{
		ID:              version.ID,
		TemplateID:      version.TemplateID,
		Version:         version.Version,
		Status:          string(version.Status),
		SubjectTemplate: version.SubjectTemplate,
		BodyTemplate:    version.BodyTemplate,
		Format:          version.Format,
		SMSTemplateCode: version.SMSTemplateCode,
		LinkPattern:     version.LinkPattern,
		Checksum:        version.Checksum,
		ReviewedBy:      version.ReviewedBy,
		PublishedAt:     version.PublishedAt,
		RetiredAt:       version.RetiredAt,
		CreatedAt:       version.CreatedAt.Format(time.RFC3339),
		UpdatedAt:       version.UpdatedAt.Format(time.RFC3339),
	}
	for _, variable := range version.Variables {
		dto.Variables = append(dto.Variables, TemplateVariableDTO{
			Name:     variable.Name,
			Type:     variable.Type,
			Required: variable.Required,
			Example:  variable.Example,
		})
	}
	return dto
}

func toChannelPolicyDTO(policy *domain.ChannelPolicy) *ChannelPolicyDTO {
	if policy == nil {
		return nil
	}
	dto := &ChannelPolicyDTO{
		OrganizationID:    policy.OrganizationID,
		EventType:         policy.EventType,
		Enabled:           policy.Enabled,
		MandatoryEscalate: policy.MandatoryEscalate,
		FallbackEligible:  policy.FallbackEligible,
		UpdatedAt:         policy.UpdatedAt.Format(time.RFC3339),
		Revision:          policy.Revision,
	}
	for _, item := range policy.Items {
		dto.Items = append(dto.Items, ChannelPolicyItemDTO{
			Channel:       string(item.Channel),
			Position:      item.Position,
			Priority:      item.Priority,
			Weight:        item.Weight,
			ProviderGroup: item.ProviderGroup,
		})
	}
	return dto
}

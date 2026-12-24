package notifications

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/usernotifications"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/outbox/providers/audit"
	"github.com/guliangiam/guliangiam/internal/platform/redact"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// 统一发布入口（DES-017 §3.2 / ADR-045）。
//
// 四个历史入口（usernotifications.Publish、outbox handler、到期扫描、管理面直发
// 与 /messages/*）全部委托到这里，因此「渠道决策、模板渲染、幂等、频控、审计」
// 只有一处实现。

// Actor 是管理面写操作的来源证据。空值由 requestmeta 从请求上下文回填。
type Actor struct {
	ID        string
	IP        string
	UserAgent string
	Surface   string
	RequestID string
	TraceID   string
}

// Contacts 是一个用户在外部渠道上的可达地址。
type Contacts struct {
	Email    string
	Phone    string
	Bindings map[string]string
}

// ContactsResolver 由组合根实现：读取用户资料与已验证渠道绑定。
// 刻意不使用 usernotifications.Contacts，避免 app 包之间互相依赖。
type ContactsResolver interface {
	ResolveContacts(ctx context.Context, organizationID, userID string) (Contacts, error)
}

// LocaleResolver 解析用户语言与组织语言白名单，用于 locale 链裁决。
type LocaleResolver interface {
	UserLocale(ctx context.Context, organizationID, userID string) (userLocale string, organizationLocales []string, err error)
}

// Recipient 是一个收件人。显式地址优先于 ContactsResolver 解析结果。
type Recipient struct {
	UserID   string
	Email    string
	Phone    string
	Bindings map[string]string
	// Locale 是该收件人的显式语言（管理面预览/测试发送时使用）。
	Locale string
}

// PublishRequest 是一次发布。
type PublishRequest struct {
	EventKey       string
	OrganizationID string
	Recipients     []Recipient
	Variables      map[string]any
	OccurredAt     time.Time
	Source         string
	// IdempotencyKey 为空时由事件与来源派生；管理面直发可显式传入。
	IdempotencyKey string
	// SourceType/SourceID 是业务来源（工单 ID、邀请码 ID 等），用于收件箱去重。
	SourceType string
	SourceID   string
	// InstanceID 是事件实例标识（outbox 事件 ID / 请求 ID）。同一业务来源的
	// 多次真实动作（例如同一用户两次改密）必须各自产生一条通知事实，只有重投
	// 同一实例才幂等，因此它参与请求级幂等键派生。
	InstanceID string
	// 兼容窗口字段：模板未覆盖时回退使用，台账记录 render_source=legacy。
	Title   string
	Content string
	Link    string
	// PreferLegacy 表示调用方显式提供了完整文案（管理员广播等），此时优先于
	// 注册表模板；否则模板渲染会把显式文案丢掉、按缺失变量渲染为空。
	PreferLegacy bool
	// AllowReply 覆盖注册表的 allow_reply（nil 表示使用注册表值）。
	AllowReply *bool
	// Locale 对全部收件人生效（管理面预览/测试发送）。
	Locale string
	Actor  Actor
}

// EnqueuedDelivery 是本次入队的一条投递。
type EnqueuedDelivery struct {
	DeliveryID string
	UserID     string
	Channel    Channel
	Status     DeliveryStatus
	// InboxNotificationID 仅站内信渠道非空（收件箱主键）。
	InboxNotificationID string
}

// PublishResult 是发布结果。
type PublishResult struct {
	RequestID     string
	EventKey      string
	Created       bool
	IdempotentHit bool
	Enqueued      []EnqueuedDelivery
	Suppressed    []SuppressedChannel
}

// Publisher 是统一发布端口。
type Publisher struct {
	Clock    clock.Clock
	UUID     platformuuid.Generator
	UOW      appuow.UnitOfWork
	Contacts ContactsResolver
	Locales  LocaleResolver
	Quota    *QuotaLimiter
	Dedupe   *DedupeWindow
	// LinkBase 是受信链接基址（如 https://iam.example.com）。
	LinkBase string
	// MaxAttempts 是外部渠道的单行尝试预算。
	MaxAttempts int
	Logger      *slog.Logger
}

// NewPublisher 构造发布器。
func NewPublisher(
	clk clock.Clock,
	uuidGenerator platformuuid.Generator,
	unitOfWork appuow.UnitOfWork,
	limiter *QuotaLimiter,
	dedupe *DedupeWindow,
	linkBase string,
	logger *slog.Logger,
) *Publisher {
	if logger == nil {
		logger = slog.Default()
	}
	if limiter == nil {
		limiter = NewQuotaLimiter(nil, nil)
	}
	return &Publisher{
		Clock:       clk,
		UUID:        uuidGenerator,
		UOW:         unitOfWork,
		Quota:       limiter,
		Dedupe:      dedupe,
		LinkBase:    linkBase,
		MaxAttempts: 6,
		Logger:      logger.With("component", "notification-publisher"),
	}
}

// Publish 幂等创建一次通知事实并按渠道策略扇出。
func (p *Publisher) Publish(ctx context.Context, request PublishRequest) (*PublishResult, error) {
	eventKey := strings.TrimSpace(request.EventKey)
	entry, ok := LookupEvent(eventKey)
	if !ok {
		observePublish("", "unknown_event")
		return nil, errUnknownEvent(eventKey)
	}
	organizationID := strings.TrimSpace(request.OrganizationID)
	if organizationID == "" {
		return nil, apperrors.NewInvalidArgument("organizationId is required")
	}
	if len(request.Recipients) == 0 {
		return nil, apperrors.NewInvalidArgument("at least one recipient is required")
	}

	now := p.Clock.Now()
	occurredAt := request.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = now
	}

	eventID, err := p.UUID.NewString()
	if err != nil {
		return nil, apperrors.WrapInternal(err, "generate notification event id")
	}
	idempotencyKey := strings.TrimSpace(request.IdempotencyKey)
	if idempotencyKey == "" {
		idempotencyKey = deriveEventIdempotencyKey(eventKey, request.Source, request.SourceType, request.SourceID, request.InstanceID, eventID)
	}

	event := &domain.Event{
		ID:              eventID,
		OrganizationID:  organizationID,
		IdempotencyKey:  idempotencyKey,
		EventType:       eventKey,
		Source:          defaultString(request.Source, "application"),
		OccurredAt:      occurredAt,
		VariablesDigest: digestVariables(request.Variables),
		CreatedAt:       now,
	}

	// 收件人地址与语言在事务外解析：ContactsResolver 自己会开事务，
	// 嵌套事务会占用第二条连接并可能触发锁等待。
	recipients := p.prepareRecipients(ctx, organizationID, request)

	result := &PublishResult{EventKey: eventKey, Enqueued: []EnqueuedDelivery{}, Suppressed: []SuppressedChannel{}}

	err = p.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		core, ok := tx.(appuow.NotificationCoreUoW)
		if !ok {
			return apperrors.NewInternalf("unit of work %T does not expose notification ledger", tx)
		}
		inbox, ok := tx.(appuow.UserNotificationsUoW)
		if !ok {
			return apperrors.NewInternalf("unit of work %T does not expose user notifications", tx)
		}

		existing, created, createErr := core.NotificationEvents().CreateIfAbsent(ctx, event)
		if createErr != nil {
			return createErr
		}
		if !created {
			// 请求级幂等命中：同一业务动作重复提交不产生第二条通知事实，
			// 也不再扇出（外部渠道不会二次发送）。
			result.RequestID = existing.ID
			result.IdempotentHit = true
			observePublish(entry.Category, "idempotent")
			return nil
		}
		result.RequestID = event.ID
		result.Created = true

		policy, policyErr := core.NotificationPolicies().Resolve(ctx, organizationID, eventKey)
		if policyErr != nil {
			return policyErr
		}
		mandatory := entry.Mandatory || (policy != nil && policy.Enabled && policy.MandatoryEscalate)

		for _, recipient := range recipients {
			userID := strings.TrimSpace(recipient.UserID)
			locale := ResolveLocale(recipient.ExplicitLocale, recipient.UserLocale, recipient.OrganizationLocales)

			prefs, prefErr := p.loadPreferences(ctx, core, inbox.UserNotifications(), organizationID, userID, entry.Category)
			if prefErr != nil {
				return prefErr
			}

			suppressions := map[Channel]domain.SuppressionReason{}
			unavailable := map[Channel]string{}
			rateLimited := map[Channel]bool{}
			degradeAll := false

			for _, channel := range entry.DefaultChannels {
				if channel == ChannelInApp {
					continue
				}
				address := recipientAddress(recipient, channel)
				if address == "" {
					unavailable[channel] = "no_recipient"
					continue
				}
				reason, suppressed, supErr := core.NotificationSuppressions().IsSuppressed(
					ctx, organizationID, channel, crypto.HashTokenValue(normalizeAddress(address)), now)
				if supErr != nil {
					return supErr
				}
				if suppressed {
					// 必须保留仓储给出的真实原因：user_optout 可被必达类别跳过，
					// 而 bounce/complaint/admin_block 对必达同样强制生效。
					suppressions[channel] = reason
					continue
				}
				if degradeAll {
					rateLimited[channel] = true
					continue
				}
				decision := p.Quota.Check(ctx, organizationID, userID, channel)
				if decision.Failed {
					// 计数设施不可用：必达继续，非必达降级为仅站内信。
					observeQuotaDegraded(mandatory)
					if !mandatory {
						degradeAll = true
						rateLimited[channel] = true
						continue
					}
				}
				if !decision.Allowed {
					rateLimited[channel] = true
				}
			}

			plan, planErr := ComposeChannelPlan(PolicyInput{
				EventKey:            eventKey,
				TenantPolicy:        policy,
				EventPreferences:    prefs.event,
				CategoryPreferences: prefs.category,
				Suppressions:        suppressions,
				Unavailable:         unavailable,
				RateLimited:         rateLimited,
			})
			if planErr != nil {
				return planErr
			}

			for _, suppression := range plan.Suppressed {
				observeSuppressed(suppression.Reason)
				result.Suppressed = append(result.Suppressed, suppression)
			}
			if len(plan.Suppressed) > 0 {
				p.Logger.InfoContext(ctx, "notification channels suppressed",
					"event_key", eventKey,
					"user_id", userID,
					"suppressed", len(plan.Suppressed),
				)
			}

			for _, planned := range plan.Channels {
				enqueued, enqueueErr := p.enqueueChannel(ctx, core, inbox.UserNotifications(),
					event, entry, request, recipient, locale, planned)
				if enqueueErr != nil {
					return enqueueErr
				}
				result.Enqueued = append(result.Enqueued, *enqueued)
			}
		}

		if auditErr := p.embedPublishAudit(ctx, tx, request, event, result); auditErr != nil {
			return auditErr
		}
		observePublish(entry.Category, "ok")
		return nil
	})
	if err != nil {
		observePublish(entry.Category, "error")
		return nil, err
	}
	return result, nil
}

// preparedRecipient 是补全地址与语言后的收件人。
type preparedRecipient struct {
	UserID              string
	Email               string
	Phone               string
	Bindings            map[string]string
	ExplicitLocale      string
	UserLocale          string
	OrganizationLocales []string
}

func (p *Publisher) prepareRecipients(ctx context.Context, organizationID string, request PublishRequest) []preparedRecipient {
	prepared := make([]preparedRecipient, 0, len(request.Recipients))
	for _, recipient := range request.Recipients {
		item := preparedRecipient{
			UserID:         strings.TrimSpace(recipient.UserID),
			Email:          strings.TrimSpace(recipient.Email),
			Phone:          strings.TrimSpace(recipient.Phone),
			Bindings:       recipient.Bindings,
			ExplicitLocale: strings.TrimSpace(recipient.Locale),
		}
		if item.ExplicitLocale == "" {
			item.ExplicitLocale = strings.TrimSpace(request.Locale)
		}
		if item.UserID != "" && p.Contacts != nil {
			contacts, err := p.Contacts.ResolveContacts(ctx, organizationID, item.UserID)
			if err != nil {
				p.Logger.WarnContext(ctx, "failed to resolve notification contacts; external channels skipped",
					"organization_id", organizationID, "user_id", item.UserID, "error", err)
			} else {
				if item.Email == "" {
					item.Email = strings.TrimSpace(contacts.Email)
				}
				if item.Phone == "" {
					item.Phone = strings.TrimSpace(contacts.Phone)
				}
				if item.Bindings == nil {
					item.Bindings = contacts.Bindings
				}
			}
		}
		if item.UserID != "" && item.ExplicitLocale == "" && p.Locales != nil {
			userLocale, orgLocales, err := p.Locales.UserLocale(ctx, organizationID, item.UserID)
			if err != nil {
				p.Logger.WarnContext(ctx, "failed to resolve notification locale",
					"organization_id", organizationID, "user_id", item.UserID, "error", err)
			} else {
				item.UserLocale = userLocale
				item.OrganizationLocales = orgLocales
			}
		}
		prepared = append(prepared, item)
	}
	return prepared
}

type userPreferences struct {
	event    []*domain.EventPreference
	category map[Channel]bool
}

// loadPreferences 读取 L3 用户偏好：事件级（新表）与分类级（既有表）。
func (p *Publisher) loadPreferences(
	ctx context.Context,
	core appuow.NotificationCoreUoW,
	repo userdomain.Repository,
	organizationID, userID, category string,
) (userPreferences, error) {
	result := userPreferences{category: map[Channel]bool{}}
	if userID == "" {
		return result, nil
	}
	if core != nil {
		eventPrefs, err := core.NotificationEventPreferences().ListForUser(ctx, organizationID, userID)
		if err != nil {
			return result, err
		}
		result.event = eventPrefs
	}
	preferences, err := repo.ListPreferences(ctx, organizationID, userID)
	if err != nil {
		return result, err
	}
	for _, preference := range preferences {
		if preference == nil || preference.Category != category {
			continue
		}
		result.category[Channel(preference.Channel)] = preference.Enabled
	}
	return result, nil
}

// enqueueChannel 渲染一个渠道并写入投递台账行（站内信同时写收件箱）。
func (p *Publisher) enqueueChannel(
	ctx context.Context,
	core appuow.NotificationCoreUoW,
	inbox userdomain.Repository,
	event *domain.Event,
	entry CatalogEntry,
	request PublishRequest,
	recipient preparedRecipient,
	locale LocaleDecision,
	planned PlannedChannel,
) (*EnqueuedDelivery, error) {
	version, templateLocale := p.resolveTemplate(ctx, core, event.OrganizationID, entry, planned.Channel, locale)
	if templateLocale != "" && templateLocale != locale.Locale {
		observeLocaleFallback(locale.Locale, templateLocale)
	}

	rendered, err := Render(RenderInput{
		EventKey:      event.EventType,
		Channel:       planned.Channel,
		Locale:        locale.Locale,
		Variables:     request.Variables,
		LegacyTitle:   request.Title,
		LegacyContent: request.Content,
		LegacyLink:    request.Link,
		PreferLegacy:  request.PreferLegacy,
		Version:       version,
		LinkBase:      p.LinkBase,
	})
	if err != nil {
		return nil, err
	}
	observeRenderSource(rendered.RenderSource)
	if len(rendered.Unresolved) > 0 {
		p.Logger.WarnContext(ctx, "notification template variables unresolved",
			"event_key", event.EventType, "channel", planned.Channel, "count", len(rendered.Unresolved))
	}

	deliveryID, err := p.UUID.NewString()
	if err != nil {
		return nil, apperrors.WrapInternal(err, "generate notification delivery id")
	}
	now := p.Clock.Now()

	delivery := &domain.Delivery{
		ID:                deliveryID,
		OrganizationID:    event.OrganizationID,
		EventID:           event.ID,
		EventType:         event.EventType,
		UserID:            recipient.UserID,
		Channel:           planned.Channel,
		TemplateVersionID: rendered.TemplateVersionID,
		TemplateLocale:    rendered.TemplateLocale,
		RenderSource:      rendered.RenderSource,
		Subject:           rendered.Subject,
		Content:           rendered.Content,
		Variables:         rendered.Variables,
		Recipient:         recipientAddress(recipient, planned.Channel),
		IdempotencyKey:    deliveryIdempotencyKey(event.ID, recipientKey(recipient), planned.Channel),
		Status:            domain.DeliveryPending,
		MaxAttempts:       p.maxAttempts(),
		AvailableAt:       now,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	delivery.RecipientMasked = maskRecipient(planned.Channel, delivery.Recipient)

	status := domain.DeliveryPending
	if planned.Channel == ChannelInApp {
		// 站内信由事务保证成功：先写收件箱，再把台账行直接置为 sent。
		notificationID, idErr := p.UUID.NewString()
		if idErr != nil {
			return nil, apperrors.WrapInternal(idErr, "generate inbox notification id")
		}
		allowReply := entry.AllowReply
		if request.AllowReply != nil {
			allowReply = *request.AllowReply
		}
		var sourceID *string
		if request.SourceID != "" {
			value := request.SourceID
			sourceID = &value
		}
		inboxRow := &userdomain.Notification{
			ID:             notificationID,
			OrganizationID: event.OrganizationID,
			UserID:         recipient.UserID,
			Category:       entry.Category,
			EventType:      event.EventType,
			Title:          rendered.Subject,
			Content:        rendered.Content,
			Link:           safeLink(request.Link),
			SourceType:     request.SourceType,
			SourceID:       sourceID,
			AllowReply:     allowReply,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if createErr := inbox.Create(ctx, inboxRow); createErr != nil {
			return nil, createErr
		}
		delivery.UserNotificationID = notificationID
		delivery.Status = domain.DeliverySent
		delivery.Attempts = 1
		delivery.SentAt = &now
		status = domain.DeliverySent
	}

	existing, isNew, err := core.NotificationDeliveries().CreateIfAbsent(ctx, delivery)
	if err != nil {
		return nil, err
	}
	if !isNew {
		// 投递级幂等命中（同一事件被重复扇出）：复用既有行，不重复入队。
		return &EnqueuedDelivery{
			DeliveryID: existing.ID,
			UserID:     recipient.UserID,
			Channel:    planned.Channel,
			Status:     existing.Status,
		}, nil
	}
	observeDelivery(planned.Channel, status)
	observeQueueDepth(planned.Channel, status, 1)
	return &EnqueuedDelivery{
		DeliveryID:          delivery.ID,
		UserID:              recipient.UserID,
		Channel:             planned.Channel,
		Status:              status,
		InboxNotificationID: delivery.UserNotificationID,
	}, nil
}

// ─── 管理面直发（显式 Provider 运维能力）────────────────────────────────

// DirectSendRequest 是管理面直发：指定渠道与 Provider，向任意收件人地址投递。
//
// 与 Publish 的区别：直发没有平台用户上下文，因此**不写收件箱**（站内信仍需
// Publish）；渠道与 Provider 由操作者显式指定，属于受审计的运维逃生口。
type DirectSendRequest struct {
	OrganizationID string
	// EventKey 是台账的事件键；未登记时使用 "notifications.broadcast.sent"。
	EventKey   string
	Channel    Channel
	ProviderID string
	Recipients []string
	Subject    string
	Content    string
	Variables  map[string]any
	Source     string
	SourceType string
	SourceID   string
	Actor      Actor
}

// DirectSendResult 是直发结果。
type DirectSendResult struct {
	EventID    string   `json:"eventId"`
	Deliveries []string `json:"deliveries"`
}

// PublishDirect 写事件事实 + 投递台账行，不写收件箱、不阻塞在外部渠道上。
func (p *Publisher) PublishDirect(ctx context.Context, request DirectSendRequest) (*DirectSendResult, error) {
	organizationID := strings.TrimSpace(request.OrganizationID)
	if organizationID == "" {
		return nil, apperrors.NewInvalidArgument("organizationId is required")
	}
	channel := request.Channel
	if !channel.IsExternal() {
		// 422 语义校验（开发规范 4.14.1）：请求已绑定，但直发运维口的跨字段规则
		// 要求外部 provider 渠道；in-app 站内信必须走 Publish 写收件箱。调用方
		// 更换 channel 或改走发布接口即可成功。details 给出合法外部渠道闭集。
		return nil, apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity,
			"direct send requires an external channel; in-app messages must be published",
			map[string]any{
				detailKeyField:   detailFieldChannel,
				detailKeyValue:   string(channel),
				detailKeyReason:  "external_channel_required_for_direct_send",
				detailKeyAllowed: externalChannelValues(),
			})
	}
	recipients := make([]string, 0, len(request.Recipients))
	for _, recipient := range request.Recipients {
		if trimmed := strings.TrimSpace(recipient); trimmed != "" {
			recipients = append(recipients, trimmed)
		}
	}
	if len(recipients) == 0 {
		return nil, apperrors.NewInvalidArgument("at least one recipient is required")
	}
	if strings.TrimSpace(request.Subject) == "" && channel != ChannelSMS {
		return nil, apperrors.NewInvalidArgument("subject is required")
	}
	if strings.TrimSpace(request.Content) == "" {
		return nil, apperrors.NewInvalidArgument("content is required")
	}

	eventKey := strings.TrimSpace(request.EventKey)
	if eventKey == "" {
		eventKey = "notifications.broadcast.sent"
	}
	if !IsRegisteredEvent(eventKey) {
		return nil, errUnknownEvent(eventKey)
	}

	now := p.Clock.Now()
	eventID, err := p.UUID.NewString()
	if err != nil {
		return nil, apperrors.WrapInternal(err, "generate notification event id")
	}
	idempotencyKey := deriveEventIdempotencyKey(eventKey, request.Source, request.SourceType, request.SourceID, "", eventID)
	event := &domain.Event{
		ID:              eventID,
		OrganizationID:  organizationID,
		IdempotencyKey:  idempotencyKey,
		EventType:       eventKey,
		Source:          defaultString(request.Source, "management"),
		OccurredAt:      now,
		VariablesDigest: digestVariables(request.Variables),
		CreatedAt:       now,
	}

	result := &DirectSendResult{Deliveries: []string{}}
	err = p.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		core, ok := tx.(appuow.NotificationCoreUoW)
		if !ok {
			return apperrors.NewInternalf("unit of work %T does not expose notification ledger", tx)
		}
		existing, created, createErr := core.NotificationEvents().CreateIfAbsent(ctx, event)
		if createErr != nil {
			return createErr
		}
		if !created {
			return apperrors.NewConflictf("notification %s already published", existing.ID)
		}
		result.EventID = event.ID

		for _, recipient := range recipients {
			rendered, renderErr := Render(RenderInput{
				EventKey:      eventKey,
				Channel:       channel,
				Locale:        "zh-CN",
				Variables:     request.Variables,
				LegacyTitle:   request.Subject,
				LegacyContent: request.Content,
				// 直发的 subject/content 由操作者显式提供，优先于注册表模板，
				// 否则不带 variables 的直发会被模板必填变量校验判 400。
				PreferLegacy: true,
				LinkBase:     p.LinkBase,
			})
			if renderErr != nil {
				return renderErr
			}
			deliveryID, idErr := p.UUID.NewString()
			if idErr != nil {
				return apperrors.WrapInternal(idErr, "generate notification delivery id")
			}
			delivery := &domain.Delivery{
				ID:              deliveryID,
				OrganizationID:  organizationID,
				EventID:         event.ID,
				EventType:       eventKey,
				Channel:         channel,
				ProviderID:      strings.TrimSpace(request.ProviderID),
				RenderSource:    domain.RenderSourceLegacy,
				Subject:         rendered.Subject,
				Content:         rendered.Content,
				Variables:       rendered.Variables,
				Recipient:       recipient,
				RecipientMasked: maskRecipient(channel, recipient),
				IdempotencyKey:  deliveryIdempotencyKey(event.ID, recipient, channel),
				Status:          domain.DeliveryPending,
				MaxAttempts:     p.maxAttempts(),
				AvailableAt:     now,
				CreatedAt:       now,
				UpdatedAt:       now,
			}
			createdDelivery, isNew, createDeliveryErr := core.NotificationDeliveries().CreateIfAbsent(ctx, delivery)
			if createDeliveryErr != nil {
				return createDeliveryErr
			}
			if isNew {
				observeRenderSource(domain.RenderSourceLegacy)
				observeDelivery(channel, domain.DeliveryPending)
				result.Deliveries = append(result.Deliveries, delivery.ID)
				continue
			}
			result.Deliveries = append(result.Deliveries, createdDelivery.ID)
		}

		return audit.EmbedAuditEvent(
			p.Clock, tx, ctx,
			request.Actor.IP, request.Actor.UserAgent, request.Actor.Surface,
			request.Actor.RequestID, request.Actor.TraceID,
			organizationID, request.Actor.ID,
			"notifications.direct_sent", "notifications", event.ID,
			"notification", eventKey,
			map[string]any{"channel": string(channel), "provider_id": strings.TrimSpace(request.ProviderID), "recipients": len(recipients)},
		)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// resolveTemplate 按「租户 published → 平台 published → 注册表规范模板」解析。
func (p *Publisher) resolveTemplate(
	ctx context.Context,
	core appuow.NotificationCoreUoW,
	organizationID string,
	entry CatalogEntry,
	channel Channel,
	locale LocaleDecision,
) (*domain.TemplateVersion, string) {
	for _, candidate := range locale.Chain {
		version, err := core.NotificationTemplates().FindPublished(ctx, domain.TemplateLookup{
			OrganizationID: organizationID,
			EventType:      TemplateKey(entry.EventType),
			Channel:        channel,
			Locale:         candidate,
		})
		if err != nil {
			p.Logger.WarnContext(ctx, "failed to resolve notification template",
				"event_key", entry.EventType, "channel", channel, "locale", candidate, "error", err)
			return nil, ""
		}
		if version != nil {
			return version, candidate
		}
	}
	// 无 published 模板：使用注册表规范文案（render_source 仍为 template）。
	return nil, ""
}

// embedPublishAudit 写一条发布审计（不逐条记录收件人原值）。
func (p *Publisher) embedPublishAudit(
	ctx context.Context,
	tx appuow.UnitOfWork,
	request PublishRequest,
	event *domain.Event,
	result *PublishResult,
) error {
	payload := map[string]any{
		"event_key":  event.EventType,
		"source":     event.Source,
		"enqueued":   len(result.Enqueued),
		"suppressed": len(result.Suppressed),
		"channels":   distinctChannels(result.Enqueued),
	}
	return audit.EmbedAuditEvent(
		p.Clock, tx, ctx,
		request.Actor.IP, request.Actor.UserAgent, request.Actor.Surface,
		request.Actor.RequestID, request.Actor.TraceID,
		event.OrganizationID, request.Actor.ID,
		"notifications.published", "notifications", event.ID,
		"notification", event.EventType,
		payload,
	)
}

// ─── 重放 ──────────────────────────────────────────────────────────────────

// ReplayRequest 是死信重放请求。
type ReplayRequest struct {
	OrganizationID string
	DeliveryIDs    []string
	Reason         string
	Actor          Actor
}

// ReplayError 是一条未能重新入队的重放失败，保留可解释原因。
type ReplayError struct {
	DeliveryID string `json:"deliveryId"`
	Message    string `json:"message"`
}

// ReplayResult 是重放结果。
//
// Requested 是请求重放的条数，Enqueued 是实际回到 pending 队列的 id，
// Failed 是未入队 id，Errors 给出每条未入队的原因。只返回 200 不等于
// "已重新投递"：调用方必须按 Enqueued 判断，避免把幂等/状态不满足
// 的失败误报成成功。
type ReplayResult struct {
	Requested int           `json:"requested"`
	Enqueued  []string      `json:"enqueued"`
	Failed    []string      `json:"failed"`
	Errors    []ReplayError `json:"errors"`
}

// Replay 把 dead/failed 投递重置为 pending 并保留原幂等键。
func (p *Publisher) Replay(ctx context.Context, request ReplayRequest) (*ReplayResult, error) {
	organizationID := strings.TrimSpace(request.OrganizationID)
	reason := strings.TrimSpace(request.Reason)
	if organizationID == "" {
		return nil, apperrors.NewInvalidArgument("organizationId is required")
	}
	if reason == "" {
		// 重放是高风险操作，必须留原因。
		return nil, apperrors.NewInvalidArgument("replay reason is required")
	}
	if len(request.DeliveryIDs) == 0 {
		return nil, apperrors.NewInvalidArgument("at least one deliveryId is required")
	}

	now := p.Clock.Now()
	result := &ReplayResult{
		Requested: len(request.DeliveryIDs),
		Enqueued:  []string{},
		Failed:    []string{},
		Errors:    []ReplayError{},
	}
	err := p.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		core, ok := tx.(appuow.NotificationCoreUoW)
		if !ok {
			return apperrors.NewInternalf("unit of work %T does not expose notification ledger", tx)
		}
		for _, id := range request.DeliveryIDs {
			trimmed := strings.TrimSpace(id)
			requeued, requeueErr := core.NotificationDeliveries().Requeue(ctx, organizationID, trimmed, now, "replay", reason)
			if requeueErr != nil {
				result.Failed = append(result.Failed, trimmed)
				result.Errors = append(result.Errors, ReplayError{
					DeliveryID: trimmed,
					Message:    replayFailureMessage(requeueErr),
				})
				continue
			}
			// Requeue 只接受 dead/failed 行，成功后回到 pending。
			observeQueueDepth(requeued.Channel, domain.DeliveryDead, -1)
			observeQueueDepth(requeued.Channel, domain.DeliveryPending, 1)
			result.Enqueued = append(result.Enqueued, trimmed)
		}
		// 审计的 resource_id 同时写入 outbox.aggregate_id（UUID 列），因此必须
		// 是合法 UUID：优先用首条成功重放的投递 ID，全部失败时生成一个合法
		// 资源 ID —— 空串或逗号拼接的 id 列表都会让整笔重放 500。
		resourceID := ""
		if len(result.Enqueued) > 0 {
			resourceID = result.Enqueued[0]
		} else {
			generated, idErr := p.UUID.NewString()
			if idErr != nil {
				return apperrors.WrapInternal(idErr, "generate notification replay resource id")
			}
			resourceID = generated
		}
		return audit.EmbedAuditEvent(
			p.Clock, tx, ctx,
			request.Actor.IP, request.Actor.UserAgent, request.Actor.Surface,
			request.Actor.RequestID, request.Actor.TraceID,
			organizationID, request.Actor.ID,
			"notifications.replayed", "notifications", resourceID,
			"notification", "notifications.replayed",
			map[string]any{
				"requested": result.Requested, "enqueued": len(result.Enqueued),
				"failed": len(result.Failed), "reason": reason,
				"delivery_ids": request.DeliveryIDs,
			},
		)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// replayFailureMessage 只暴露平台错误的安全文案：不把底层 SQL/驱动错误
// 原样回给管理面（可能含表名与参数）。
func replayFailureMessage(err error) string {
	var appErr *apperrors.Error
	if errors.As(err, &appErr) {
		return appErr.Message
	}
	return "delivery is not replayable"
}

// ─── 预览 ──────────────────────────────────────────────────────────────────

// PreviewRequest 是渲染预览请求（不写台账）。
type PreviewRequest struct {
	EventKey       string
	OrganizationID string
	UserID         string
	Variables      map[string]any
	Locale         string
	Title          string
	Content        string
	Link           string
}

// PreviewChannel 是一个渠道的预览结果。
type PreviewChannel struct {
	Channel      Channel      `json:"channel"`
	Subject      string       `json:"subject"`
	Content      string       `json:"content"`
	RenderSource RenderSource `json:"renderSource"`
	Locale       string       `json:"locale"`
	Truncated    bool         `json:"truncated"`
}

// PreviewResult 是预览结果。
type PreviewResult struct {
	EventKey   string              `json:"eventKey"`
	Channels   []PreviewChannel    `json:"channels"`
	Mandatory  bool                `json:"mandatory"`
	Suppressed []SuppressedChannel `json:"suppressed"`
}

// Preview 渲染渠道计划与文案但不写台账，供管理面模板预览与测试发送前确认。
func (p *Publisher) Preview(ctx context.Context, request PreviewRequest) (*PreviewResult, error) {
	eventKey := strings.TrimSpace(request.EventKey)
	entry, ok := LookupEvent(eventKey)
	if !ok {
		return nil, errUnknownEvent(eventKey)
	}
	organizationID := strings.TrimSpace(request.OrganizationID)
	if organizationID == "" {
		return nil, apperrors.NewInvalidArgument("organizationId is required")
	}

	recipients := p.prepareRecipients(ctx, organizationID, PublishRequest{
		OrganizationID: organizationID,
		Recipients:     []Recipient{{UserID: request.UserID, Locale: request.Locale}},
		Locale:         request.Locale,
	})
	recipient := preparedRecipient{}
	if len(recipients) > 0 {
		recipient = recipients[0]
	}
	locale := ResolveLocale(recipient.ExplicitLocale, recipient.UserLocale, recipient.OrganizationLocales)

	unavailable := map[Channel]string{}
	for _, channel := range entry.DefaultChannels {
		if channel == ChannelInApp {
			continue
		}
		if recipientAddress(recipient, channel) == "" {
			unavailable[channel] = "no_recipient"
		}
	}
	plan, err := ComposeChannelPlan(PolicyInput{EventKey: eventKey, Unavailable: unavailable})
	if err != nil {
		return nil, err
	}

	result := &PreviewResult{EventKey: eventKey, Mandatory: plan.Mandatory, Suppressed: plan.Suppressed}
	var core appuow.NotificationCoreUoW
	if scoped, ok := p.UOW.(appuow.NotificationCoreUoW); ok {
		core = scoped
	}
	for _, planned := range plan.Channels {
		var version *domain.TemplateVersion
		templateLocale := ""
		if core != nil {
			version, templateLocale = p.resolveTemplate(ctx, core, organizationID, entry, planned.Channel, locale)
			if templateLocale != "" && templateLocale != locale.Locale {
				observeLocaleFallback(locale.Locale, templateLocale)
			}
		}
		rendered, renderErr := Render(RenderInput{
			EventKey:      eventKey,
			Channel:       planned.Channel,
			Locale:        locale.Locale,
			Variables:     request.Variables,
			LegacyTitle:   request.Title,
			LegacyContent: request.Content,
			LegacyLink:    request.Link,
			Version:       version,
			LinkBase:      p.LinkBase,
		})
		if renderErr != nil {
			return nil, renderErr
		}
		result.Channels = append(result.Channels, PreviewChannel{
			Channel:      planned.Channel,
			Subject:      rendered.Subject,
			Content:      rendered.Content,
			RenderSource: rendered.RenderSource,
			Locale:       locale.Locale,
			Truncated:    rendered.Truncated,
		})
	}
	return result, nil
}

// ─── 辅助 ──────────────────────────────────────────────────────────────────

func (p *Publisher) maxAttempts() int {
	if p.MaxAttempts <= 0 {
		return 6
	}
	return p.MaxAttempts
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

// deriveEventIdempotencyKey 派生请求级幂等键：有业务来源时把事件实例标识
// （outbox 事件 ID / 请求 ID）一并纳入，保证「同一业务对象的多次真实动作」
// 各产生一条事实，只有重投同一实例才命中幂等；无业务来源时用事件 ID。
func deriveEventIdempotencyKey(eventKey, source, sourceType, sourceID, instanceID, fallback string) string {
	if strings.TrimSpace(sourceID) != "" {
		return crypto.HashTokenValue(strings.Join([]string{
			eventKey, defaultString(source, "application"), sourceType, sourceID, instanceID,
		}, "|"))
	}
	return fallback
}

// deliveryIdempotencyKey 派生投递级幂等键：hash(event_id, user|recipient, channel)。
func deliveryIdempotencyKey(eventID, recipientKey string, channel Channel) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{eventID, recipientKey, string(channel)}, "|")))
	return hex.EncodeToString(sum[:])
}

func digestVariables(variables map[string]any) string {
	if len(variables) == 0 {
		return ""
	}
	keys := make([]string, 0, len(variables))
	for key := range variables {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	sum := sha256.New()
	for _, key := range keys {
		encoded, err := json.Marshal(variables[key])
		if err != nil {
			encoded = []byte("null")
		}
		sum.Write([]byte(key))
		sum.Write([]byte("="))
		sum.Write(encoded)
		sum.Write([]byte(";"))
	}
	return hex.EncodeToString(sum.Sum(nil))
}

func recipientKey(recipient preparedRecipient) string {
	if strings.TrimSpace(recipient.UserID) != "" {
		return recipient.UserID
	}
	return "anon"
}

func recipientAddress(recipient preparedRecipient, channel Channel) string {
	switch channel {
	case ChannelInApp:
		return strings.TrimSpace(recipient.UserID)
	case ChannelEmail:
		return strings.TrimSpace(recipient.Email)
	case ChannelSMS:
		return strings.TrimSpace(recipient.Phone)
	default:
		if recipient.Bindings == nil {
			return ""
		}
		return strings.TrimSpace(recipient.Bindings[string(channel)])
	}
}

func normalizeAddress(address string) string {
	value := strings.TrimSpace(address)
	if strings.Contains(value, "@") {
		return strings.ToLower(value)
	}
	return strings.ReplaceAll(value, " ", "")
}

// maskRecipient 生成管理面可读的脱敏收件人。站内信按用户 ID 脱敏，
// 外部渠道按邮箱/手机掩码规则处理。
func maskRecipient(channel Channel, recipient string) string {
	if channel == ChannelInApp {
		if len(recipient) <= 8 {
			return "user:***"
		}
		return "user:***" + recipient[len(recipient)-4:]
	}
	masked := redact.MaskRecipient(recipient)
	if masked == "" {
		return redact.Placeholder
	}
	return masked
}

// safeLink 只保留以单个 "/" 开头的相对路径；非法值不写进收件箱，
// 避免把开放重定向存成历史数据。
func safeLink(link string) string {
	trimmed := strings.TrimSpace(link)
	if trimmed == "" {
		return ""
	}
	if validateRelativeLink(trimmed) != nil {
		return ""
	}
	return trimmed
}

func distinctChannels(enqueued []EnqueuedDelivery) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(enqueued))
	for _, item := range enqueued {
		key := string(item.Channel)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	return out
}

// Package uow 定义 IAM 核心的事务与仓储访问端口。
//
// 边界（ADR / IAM 边界治理 A 档）：
//   - 本包只允许 import IAM 核心域；禁止 import AI Gateway 域
//     （aigateway/agents/mcpservers/metering/llm_api_keys）与 Commerce 域
//     （orders/payments/plans/pricings/products/subscriptions/coupons/transactions）。
//   - AI Gateway 的事务能力见 internal/app/uow/ai，Commerce 见 internal/app/uow/commerce；
//     两者以本包的 Accessors/UnitOfWork 为基础扩展，不反向污染本包。
//   - 这是守住 "IAM Core 不依赖 AI/Commerce" 的关键：所有 IAM 包经 app/uow 传递依赖本包。
package uow

import (
	"context"

	actions "github.com/guliangiam/guliangiam/internal/domain/actions"
	"github.com/guliangiam/guliangiam/internal/domain/adapters"
	"github.com/guliangiam/guliangiam/internal/domain/applications"
	"github.com/guliangiam/guliangiam/internal/domain/authorizationcodes"
	"github.com/guliangiam/guliangiam/internal/domain/b2b"
	"github.com/guliangiam/guliangiam/internal/domain/captchaproviders"
	"github.com/guliangiam/guliangiam/internal/domain/castickets"
	"github.com/guliangiam/guliangiam/internal/domain/certs"
	"github.com/guliangiam/guliangiam/internal/domain/consents"
	crosstenantops "github.com/guliangiam/guliangiam/internal/domain/cross_tenant_operations"
	"github.com/guliangiam/guliangiam/internal/domain/deviceauthcodes"
	"github.com/guliangiam/guliangiam/internal/domain/enforcers"
	"github.com/guliangiam/guliangiam/internal/domain/entries"
	"github.com/guliangiam/guliangiam/internal/domain/faceidproviders"
	"github.com/guliangiam/guliangiam/internal/domain/faceidsessions"
	"github.com/guliangiam/guliangiam/internal/domain/forms"
	"github.com/guliangiam/guliangiam/internal/domain/gateway"
	"github.com/guliangiam/guliangiam/internal/domain/groups"
	"github.com/guliangiam/guliangiam/internal/domain/idv"
	iga "github.com/guliangiam/guliangiam/internal/domain/iga"
	"github.com/guliangiam/guliangiam/internal/domain/invitations"
	"github.com/guliangiam/guliangiam/internal/domain/kerberostickets"
	"github.com/guliangiam/guliangiam/internal/domain/keys"
	"github.com/guliangiam/guliangiam/internal/domain/ldaps"
	"github.com/guliangiam/guliangiam/internal/domain/lockoutattempts"
	"github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	"github.com/guliangiam/guliangiam/internal/domain/models"
	"github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	"github.com/guliangiam/guliangiam/internal/domain/notifications"
	"github.com/guliangiam/guliangiam/internal/domain/organizations"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	"github.com/guliangiam/guliangiam/internal/domain/permissions"
	platformadmins "github.com/guliangiam/guliangiam/internal/domain/platform_admins"
	"github.com/guliangiam/guliangiam/internal/domain/providers"
	"github.com/guliangiam/guliangiam/internal/domain/qrcodesessions"
	"github.com/guliangiam/guliangiam/internal/domain/radiusaccountings"
	"github.com/guliangiam/guliangiam/internal/domain/radiusconfigs"
	"github.com/guliangiam/guliangiam/internal/domain/rebac"
	"github.com/guliangiam/guliangiam/internal/domain/records"
	"github.com/guliangiam/guliangiam/internal/domain/resources"
	"github.com/guliangiam/guliangiam/internal/domain/risk"
	"github.com/guliangiam/guliangiam/internal/domain/roles"
	"github.com/guliangiam/guliangiam/internal/domain/rules"
	"github.com/guliangiam/guliangiam/internal/domain/sessions"
	"github.com/guliangiam/guliangiam/internal/domain/syncers"
	"github.com/guliangiam/guliangiam/internal/domain/tenants"
	"github.com/guliangiam/guliangiam/internal/domain/tickets"
	"github.com/guliangiam/guliangiam/internal/domain/tokens"
	"github.com/guliangiam/guliangiam/internal/domain/usernotifications"
	"github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/domain/verifications"
	"github.com/guliangiam/guliangiam/internal/domain/web3identity"
	"github.com/guliangiam/guliangiam/internal/domain/webauthn"
	"github.com/guliangiam/guliangiam/internal/domain/webhookevents"
	"github.com/guliangiam/guliangiam/internal/domain/webhooks"
	workload "github.com/guliangiam/guliangiam/internal/domain/workload"
)

// ---------------------------------------------------------------------------
// 仓储访问器（Accessors）—— 不含 WithinTransaction。
//
// 拆出 Accessors 的原因：AI/Commerce 上下文的事务门面需要在外层组合
// "IAM 访问器 + 本上下文访问器"，并覆写 WithinTransaction 的回调参数类型。
// Go 接口方法签名不具备协变性，若 Accessors 内已含 WithinTransaction，
// 上层再声明同名的窄回调将构成重复方法定义（非法）。因此访问器与事务执行
// 在此分层：XxxAccessors 只暴露仓储，XxxUoW = XxxAccessors + WithinTransaction。
// ---------------------------------------------------------------------------

type IdentityAccessors interface {
	Users() users.Repository
	Organizations() organizations.Repository
	Groups() groups.Repository
	Roles() roles.Repository
	Permissions() permissions.Repository
	Invitations() invitations.Repository
	WebAuthnCredentials() webauthn.Repository
}

type IdentityUoW interface {
	IdentityAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

// PlatformAdminAccessors 平台管理员 + 作用域 + 跨租户 ticket CRUD。
// 对应 V5 platform_admins + platform_admin_scopes + cross_tenant_operations 表。
// 所有操作 RLS 要求 is_super_admin() — 走 TenantFilterSystem ctx。
type PlatformAdminAccessors interface {
	PlatformAdmins() platformadmins.PlatformAdminRepository
	PlatformAdminScopes() platformadmins.PlatformAdminScopeRepository
	CrossTenantOps() crosstenantops.TicketRepository
}

type PlatformAdminUoW interface {
	PlatformAdminAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

type AuthnAccessors interface {
	AuthorizationCodes() authorizationcodes.Repository
	DeviceAuthCodes() deviceauthcodes.Repository
	QRCodeSessions() qrcodesessions.Repository
	Web3Identities() web3identity.Repository
	FaceIDSessions() faceidsessions.Repository
	CASTickets() castickets.Repository
	KerberosTickets() kerberostickets.Repository
	LockoutAttempts() lockoutattempts.Repository
	MfaChallenges() mfachallenges.Repository
}

type AuthnUoW interface {
	AuthnAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

type AuthAccessors interface {
	IdentityAccessors
	AuthnAccessors
	Applications() applications.Repository
	Providers() providers.Repository
	Certs() certs.Repository
	Tokens() tokens.Repository
	Sessions() sessions.Repository
	Consents() consents.Repository
	Verifications() verifications.Repository
	Keys() keys.Repository
	CaptchaProviders() captchaproviders.Repository
	Records() records.Repository
	FaceIdProviders() faceidproviders.Repository
}

type AuthUoW interface {
	AuthAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

// AuditAccessors 审计面仓储。
// 注意：Transactions() 属于 Commerce 上下文，已迁出至 app/uow/commerce。
type AuditAccessors interface {
	Records() records.Repository
	Entries() entries.Repository
	WebhookEvents() webhookevents.Repository
	Rules() rules.Repository
}

type AuditUoW interface {
	AuditAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

// InfraAccessors 基础设施面仓储。
// 注意：Agents()/McpServers() 属于 AI Gateway 上下文，已迁出至 app/uow/ai；
// Tickets() 属于 IAM（domain/tickets），从原 CommerceUoW 迁入本处。
type InfraAccessors interface {
	Outbox() domainoutbox.Repository
	Adapters() adapters.Repository
	Enforcers() enforcers.Repository
	Forms() forms.Repository
	Models() models.Repository
	Syncers() syncers.Repository
	Webhooks() webhooks.Repository
	Ldaps() ldaps.Repository
	Gateway() gateway.Repository
	CaptchaProviders() captchaproviders.Repository
	NotificationProviders() notificationproviders.Repository
	Notifications() notifications.Repository
	FaceIdProviders() faceidproviders.Repository
	RadiusConfigs() radiusconfigs.Repository
	RadiusAccountings() radiusaccountings.Repository
	Resources() resources.Repository
	Tickets() tickets.Repository
}

type InfraUoW interface {
	InfraAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

type AuthzAccessors interface {
	Rebac() rebac.Repository
}

type AuthzUoW interface {
	AuthzAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

type RiskAccessors interface {
	Risk() risk.Repository
}

type RiskUoW interface {
	RiskAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

type IDVAccessors interface {
	IDV() idv.Repository
}

type IDVUoW interface {
	IDVAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

type ActionsAccessors interface {
	Actions() actions.Repository
}

type ActionsUoW interface {
	ActionsAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

type WorkloadAccessors interface {
	Workload() workload.Repository
}

type WorkloadUoW interface {
	WorkloadAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

type IGAAccessors interface {
	IGA() iga.Repository
	Sessions() sessions.Repository
}

type IGAUoW interface {
	IGAAccessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

// Accessors 是 IAM 核心全部仓储访问器的聚合（不含事务执行）。
// AI/Commerce 上下文以本接口为基础扩展各自的仓储方法。
type Accessors interface {
	IdentityAccessors
	PlatformAdminAccessors
	AuthnAccessors
	AuthAccessors
	AuditAccessors
	InfraAccessors
	AuthzAccessors
	RiskAccessors
	IDVAccessors
	ActionsAccessors
	WorkloadAccessors
	IGAAccessors
}

// TxRunner 是最小化事务执行接口。域UoW Service 可通过类型断言获取
// 实际 UoW 实现（postgresuow/mysqluow）均实现此接口。
type TxRunner interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

// EnsureTxRunner 从任意域UoW接口提取事务执行器。
// 如果底层实现未提供事务能力则返回 (nil, false)。
func EnsureTxRunner(uow any) (TxRunner, bool) {
	if tx, ok := uow.(TxRunner); ok {
		return tx, true
	}
	return nil, false
}

type UnitOfWork interface {
	Accessors
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
}

// TenantProvisioningUoW 是租户开通/退役的窄能力接口。
// 不并入 UnitOfWork：绝大多数域 UoW 不需要租户开通能力，强行加入会迫使
// 所有 fake/mock 实现 Tenants()。organizations 服务通过类型断言获取：
//
//	var tenantTx appuow.TenantProvisioningUoW
//	if tx, ok := someUoW.(appuow.TenantProvisioningUoW); ok { tenantTx = tx }
type TenantProvisioningUoW interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
	Tenants() tenants.Repository
	// Enforcers 用于开通租户时写入默认 enforcer（DEF-34）：没有 enforcer 行时，
	// 该组织用户的任何授权判定都会在 ResolveEnforcerUUID 处 500。
	Enforcers() enforcers.Repository
}

// SessionCacheUoW 是鉴权读路径的可选能力：缓存命中时直接返回会话，
// 调用方无需开启事务（RLS 只需要在未命中回源时设置租户上下文）。
// 只被实现该能力的 UoW 使用，其它实现自动回退到原有事务路径：
//
//	var cacheUoW appuow.SessionCacheUoW
//	if c, ok := uow.(appuow.SessionCacheUoW); ok { ... }
type SessionCacheUoW interface {
	// CachedSession returns a cached session only when it is present and still
	// usable (not expired, not revoked). It never touches the database.
	CachedSession(ctx context.Context, id string) (*sessions.Session, bool)
}

// UserNotificationsUoW 是个人通知中心的窄能力接口 —— 不嵌入 InfraUoW/UnitOfWork。
// 原因同 B2BUoW：个人收件箱只有 usernotifications 服务使用，强制所有 fake UoW
// 实现 UserNotifications() 会造成 30+ service_test.go 批量修改。
// infra/postgres/uow 与 infra/mysql/uow 的 UnitOfWork struct 已实现该方法，
// 组合根与 app 服务通过类型断言取得此能力：
//
//	var tx appuow.UserNotificationsUoW
//	if v, ok := someUoW.(appuow.UserNotificationsUoW); ok { tx = v }
type UserNotificationsUoW interface {
	UnitOfWork
	UserNotifications() usernotifications.Repository
}

// NotificationCoreUoW 是通知投递台账的窄能力接口 —— 不嵌入 InfraUoW/UnitOfWork。
// 原因与 UserNotificationsUoW 相同：通知台账只有通知发布器与投递 worker 使用，
// 强制所有 fake UoW 实现六个台账仓储会造成 30+ service_test.go 批量修改。
// 组合根与 app 服务通过类型断言取得此能力：
//
//	var tx appuow.NotificationCoreUoW
//	if v, ok := someUoW.(appuow.NotificationCoreUoW); ok { tx = v }
type NotificationCoreUoW interface {
	UnitOfWork
	NotificationEvents() notifications.EventRepository
	NotificationDeliveries() notifications.DeliveryRepository
	NotificationTemplates() notifications.TemplateRepository
	NotificationPolicies() notifications.PolicyRepository
	NotificationSuppressions() notifications.SuppressionRepository
	NotificationEventPreferences() notifications.EventPreferenceRepository
}

// B2BUoW 是独立接口 —— 不嵌入 UnitOfWork 组合接口。
// 原因：B2B 域（domain/b2b）还没有 app 层调用方，强制所有 fake UoW
// 实现 B2BDomains() 会导致 30+ service_test.go 批量修改。
// infra/postgres/uow 和 infra/mysql/uow 的 UnitOfWork struct 同时实现
// UnitOfWork + B2BUoW —— app/b2b/service.go 未来通过类型断言获取：
//
//	var b2bTx B2BUoW
//	if tx, ok := someUoW.(B2BUoW); ok { b2bTx = tx }
type B2BUoW interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx UnitOfWork) error) error
	B2BDomains() b2b.Repository
}

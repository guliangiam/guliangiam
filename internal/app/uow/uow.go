// ============================================================================
// Unit of Work 端口接口 — 归属 domain/uow
// ============================================================================
//
// IAM 核心的所有 UoW 子接口（IdentityUoW / AuthUoW / UnitOfWork / TxRunner / ...）
// 统一定义在 internal/domain/uow/uow.go（Clean Architecture 依赖反转：
// 接口归属 domain，infra/postgres/mysql/uow 提供实现）。
//
// 本包只重导出 IAM 核心能力，保持 IAM 消费者 import 路径不变。AI Gateway 与
// Commerce 的事务门面分别在 internal/app/uow/ai 与 internal/app/uow/commerce：
// 此处刻意不重导出它们，否则所有 IAM 包都会经本包传递依赖 AI/Commerce 域。
// ============================================================================

package uow

import (
	domainuow "github.com/guliangiam/guliangiam/internal/domain/uow"
)

// 所有 IAM UoW 接口从 domain/uow 重导出，保持 app 层消费者无需改动。
type (
	IdentityUoW      = domainuow.IdentityUoW
	AuthUoW          = domainuow.AuthUoW
	AuthnUoW         = domainuow.AuthnUoW
	AuditUoW         = domainuow.AuditUoW
	InfraUoW         = domainuow.InfraUoW
	AuthzUoW         = domainuow.AuthzUoW
	RiskUoW          = domainuow.RiskUoW
	IDVUoW           = domainuow.IDVUoW
	ActionsUoW       = domainuow.ActionsUoW
	WorkloadUoW      = domainuow.WorkloadUoW
	IGAUoW           = domainuow.IGAUoW
	PlatformAdminUoW = domainuow.PlatformAdminUoW
	// Accessors 是 IAM 核心全部仓储访问器的聚合（不含事务执行），
	// 供 AI/Commerce 事务门面扩展各自的仓储方法。
	Accessors  = domainuow.Accessors
	UnitOfWork = domainuow.UnitOfWork
	TxRunner   = domainuow.TxRunner
	// TenantProvisioningUoW 是租户开通/退役的窄能力接口（organizations 服务按需断言）。
	TenantProvisioningUoW = domainuow.TenantProvisioningUoW
	// SessionCacheUoW 是鉴权读路径的会话缓存能力（缓存命中时无需开启事务）。
	SessionCacheUoW = domainuow.SessionCacheUoW
	// UserNotificationsUoW 是个人通知中心的窄能力接口（app/usernotifications 按需断言）。
	UserNotificationsUoW = domainuow.UserNotificationsUoW
	// NotificationCoreUoW 是通知投递台账的窄能力接口（app/notifications 按需断言）。
	NotificationCoreUoW = domainuow.NotificationCoreUoW
)

// EnsureTxRunner 从任意域 UoW 接口提取事务执行器。
// 如果底层实现未提供事务能力则返回 (nil, false)。
func EnsureTxRunner(uow any) (TxRunner, bool) {
	if tx, ok := uow.(TxRunner); ok {
		return tx, true
	}
	return nil, false
}

// Package ai 定义 AI Gateway 上下文的事务门面。
//
// 在 IAM 核心端口（domain/uow.Accessors）之上追加 AI Gateway 域仓储，
// 并把 WithinTransaction 的回调参数收窄为 AIAccessors，使 AI 服务在事务
// 回调内可以直接使用 tx.UsageLogs() / tx.Agents() / tx.McpServers() / tx.Metering()。
//
// 为何需要门面：Go 接口方法不具备协变，infra 的真实 UoW 只有一个
// WithinTransaction（IAM 窄回调）。AI 服务看到的 AIUnitOfWork 由 NewUnitOfWork
// 包装真实 UoW 得到：回调内把 IAM 事务视图再包成 AIAccessors。
//
// 边界：本包只能 import AI Gateway 域；不得 import Commerce 域。
package ai

import (
	"context"

	"github.com/guliangiam/guliangiam/internal/domain/agents"
	aigateway "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	"github.com/guliangiam/guliangiam/internal/domain/mcpservers"
	metering "github.com/guliangiam/guliangiam/internal/domain/metering"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainuow "github.com/guliangiam/guliangiam/internal/domain/uow"
)

// AIAccessors 是 IAM 核心访问器 + AI Gateway 访问器的聚合（不含事务执行）。
type AIAccessors interface {
	domainuow.Accessors
	UsageLogs() aigateway.UsageLogsRepo
	Agents() agents.Repository
	McpServers() mcpservers.Repository
	Metering() metering.Repository
}

// AIUnitOfWork 是 AI Gateway 的事务门面：访问器 + 窄回调事务。
type AIUnitOfWork interface {
	AIAccessors
	WithinTransaction(ctx context.Context, fn func(context.Context, AIAccessors) error) error
}

// AIGatewayUoW 是 AI 数据面的最小事务能力：用量与 Outbox 必须共享同一 DBTX。
// 回调沿用 IAM 核心事务签名（不覆写），因此 infra 真实实现与现有测试夹具
// 无需包装即可满足；回调内需要 AI 仓储时再断言到本接口。
type AIGatewayUoW interface {
	UsageLogs() aigateway.UsageLogsRepo
	Outbox() domainoutbox.Repository
	WithinTransaction(ctx context.Context, fn func(context.Context, domainuow.UnitOfWork) error) error
}

// view 把 IAM 事务视图提升为 AIAccessors。底层真实实现（infra uow）总是
// 实现全部访问器；测试夹具可以只实现被调用到的那一个访问器，缺少对应
// 方法时以明确信息 panic。
type view struct {
	domainuow.Accessors
}

func (v view) UsageLogs() aigateway.UsageLogsRepo {
	if a, ok := v.Accessors.(interface {
		UsageLogs() aigateway.UsageLogsRepo
	}); ok {
		return a.UsageLogs()
	}
	panic("uow/ai: underlying unit of work does not expose UsageLogs")
}

func (v view) Agents() agents.Repository {
	if a, ok := v.Accessors.(interface{ Agents() agents.Repository }); ok {
		return a.Agents()
	}
	panic("uow/ai: underlying unit of work does not expose Agents")
}

func (v view) McpServers() mcpservers.Repository {
	if a, ok := v.Accessors.(interface{ McpServers() mcpservers.Repository }); ok {
		return a.McpServers()
	}
	panic("uow/ai: underlying unit of work does not expose McpServers")
}

func (v view) Metering() metering.Repository {
	if a, ok := v.Accessors.(interface{ Metering() metering.Repository }); ok {
		return a.Metering()
	}
	panic("uow/ai: underlying unit of work does not expose Metering")
}

// unitOfWork 组合访问器与 IAM 事务执行器，并覆写回调参数类型。
type unitOfWork struct {
	AIAccessors
	runner domainuow.UnitOfWork
}

func (u unitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, AIAccessors) error) error {
	return u.runner.WithinTransaction(ctx, func(ctx context.Context, tx domainuow.UnitOfWork) error {
		return fn(ctx, view{tx})
	})
}

// NewUnitOfWork 由 IAM 核心 UoW 构造 AI Gateway 事务门面。
func NewUnitOfWork(u domainuow.UnitOfWork) AIUnitOfWork {
	return unitOfWork{AIAccessors: view{u}, runner: u}
}

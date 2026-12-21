// Package commerce 定义 Commerce 上下文的事务门面。
//
// 在 IAM 核心端口（domain/uow.Accessors）之上追加 Commerce 域仓储，
// 并把 WithinTransaction 的回调参数收窄为 CommerceAccessors，使 Commerce
// 服务在事务回调内可以直接使用 tx.Orders() / tx.Payments() / tx.Transactions() 等。
//
// 边界：本包只能 import Commerce 域；不得 import AI Gateway 域。
package commerce

import (
	"context"

	"github.com/guliangiam/guliangiam/internal/domain/coupons"
	"github.com/guliangiam/guliangiam/internal/domain/orders"
	"github.com/guliangiam/guliangiam/internal/domain/payments"
	"github.com/guliangiam/guliangiam/internal/domain/plans"
	"github.com/guliangiam/guliangiam/internal/domain/pricings"
	"github.com/guliangiam/guliangiam/internal/domain/products"
	"github.com/guliangiam/guliangiam/internal/domain/subscriptions"
	"github.com/guliangiam/guliangiam/internal/domain/transactions"
	domainuow "github.com/guliangiam/guliangiam/internal/domain/uow"
)

// CommerceAccessors 是 IAM 核心访问器 + Commerce 访问器的聚合（不含事务执行）。
type CommerceAccessors interface {
	domainuow.Accessors
	Orders() orders.Repository
	Payments() payments.Repository
	Plans() plans.Repository
	Pricings() pricings.Repository
	Products() products.Repository
	Subscriptions() subscriptions.Repository
	Coupons() coupons.Repository
	CouponUsages() coupons.CouponUsageRepository
	Transactions() transactions.Repository
}

// CommerceUnitOfWork 是 Commerce 的事务门面：访问器 + 窄回调事务。
type CommerceUnitOfWork interface {
	CommerceAccessors
	WithinTransaction(ctx context.Context, fn func(context.Context, CommerceAccessors) error) error
}

// view 把 IAM 事务视图提升为 CommerceAccessors。底层真实实现（infra uow）
// 总是实现全部访问器；测试夹具可以只实现被调用到的那一个访问器，
// 缺少对应方法时以明确信息 panic（而不是要求夹具实现整个聚合）。
type view struct {
	domainuow.Accessors
}

func (v view) Orders() orders.Repository {
	if c, ok := v.Accessors.(interface{ Orders() orders.Repository }); ok {
		return c.Orders()
	}
	panic("uow/commerce: underlying unit of work does not expose Orders")
}

func (v view) Payments() payments.Repository {
	if c, ok := v.Accessors.(interface{ Payments() payments.Repository }); ok {
		return c.Payments()
	}
	panic("uow/commerce: underlying unit of work does not expose Payments")
}

func (v view) Plans() plans.Repository {
	if c, ok := v.Accessors.(interface{ Plans() plans.Repository }); ok {
		return c.Plans()
	}
	panic("uow/commerce: underlying unit of work does not expose Plans")
}

func (v view) Pricings() pricings.Repository {
	if c, ok := v.Accessors.(interface{ Pricings() pricings.Repository }); ok {
		return c.Pricings()
	}
	panic("uow/commerce: underlying unit of work does not expose Pricings")
}

func (v view) Products() products.Repository {
	if c, ok := v.Accessors.(interface{ Products() products.Repository }); ok {
		return c.Products()
	}
	panic("uow/commerce: underlying unit of work does not expose Products")
}

func (v view) Subscriptions() subscriptions.Repository {
	if c, ok := v.Accessors.(interface {
		Subscriptions() subscriptions.Repository
	}); ok {
		return c.Subscriptions()
	}
	panic("uow/commerce: underlying unit of work does not expose Subscriptions")
}

func (v view) Coupons() coupons.Repository {
	if c, ok := v.Accessors.(interface{ Coupons() coupons.Repository }); ok {
		return c.Coupons()
	}
	panic("uow/commerce: underlying unit of work does not expose Coupons")
}

func (v view) CouponUsages() coupons.CouponUsageRepository {
	if c, ok := v.Accessors.(interface {
		CouponUsages() coupons.CouponUsageRepository
	}); ok {
		return c.CouponUsages()
	}
	panic("uow/commerce: underlying unit of work does not expose CouponUsages")
}

func (v view) Transactions() transactions.Repository {
	if c, ok := v.Accessors.(interface {
		Transactions() transactions.Repository
	}); ok {
		return c.Transactions()
	}
	panic("uow/commerce: underlying unit of work does not expose Transactions")
}

// unitOfWork 组合访问器与 IAM 事务执行器，并覆写回调参数类型。
type unitOfWork struct {
	CommerceAccessors
	runner domainuow.UnitOfWork
}

func (u unitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, CommerceAccessors) error) error {
	return u.runner.WithinTransaction(ctx, func(ctx context.Context, tx domainuow.UnitOfWork) error {
		return fn(ctx, view{tx})
	})
}

// NewUnitOfWork 由 IAM 核心 UoW 构造 Commerce 事务门面。
func NewUnitOfWork(u domainuow.UnitOfWork) CommerceUnitOfWork {
	return unitOfWork{CommerceAccessors: view{u}, runner: u}
}

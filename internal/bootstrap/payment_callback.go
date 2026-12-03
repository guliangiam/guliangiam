package bootstrap

import (
	"context"

	apppayments "github.com/guliangiam/guliangiam/internal/app/payments"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainpayments "github.com/guliangiam/guliangiam/internal/domain/payments"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

// callbackRunner 是 app/payments.CallbackRunner 的组合根实现（BE-C-08）。
// 租户解析用 system RLS 作用域查服务端支付单；收件与状态迁移用受限租户作用域，
// 保证回调 URL/body 里的组织参数永远不参与租户裁决。
type callbackRunner struct {
	uow appuow.UnitOfWork
}

var _ apppayments.CallbackRunner = callbackRunner{}

func (r callbackRunner) WithSystemTx(ctx context.Context, fn func(context.Context, apppayments.CallbackTx) error) error {
	return r.uow.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
		return fn(ctx, callbackTx{tx: tx})
	})
}

func (r callbackRunner) WithTenantTx(ctx context.Context, organizationID string, fn func(context.Context, apppayments.CallbackTx) error) error {
	scoped := tenantctx.WithTenantScope(ctx, organizationID, "", tenantctx.TenantFilterStrict)
	return r.uow.WithinTransaction(scoped, func(ctx context.Context, tx appuow.UnitOfWork) error {
		return fn(ctx, callbackTx{tx: tx})
	})
}

type callbackTx struct {
	tx appuow.UnitOfWork
}

var _ interface {
	apppayments.CallbackTx
	apppayments.CallbackEffects
} = callbackTx{}

func (c callbackTx) Payments() domainpayments.Repository {
	return c.tx.Payments()
}

func (c callbackTx) Receipts() domainpayments.CallbackReceiptsRepo {
	provider, ok := c.tx.(interface {
		CallbackReceipts() domainpayments.CallbackReceiptsRepo
	})
	if !ok {
		return nil
	}
	return provider.CallbackReceipts()
}

func (c callbackTx) Attempts() domainpayments.AttemptsRepo {
	provider, ok := c.tx.(interface {
		Attempts() domainpayments.AttemptsRepo
	})
	if !ok {
		return nil
	}
	return provider.Attempts()
}

func (c callbackTx) Outbox() apppayments.CallbackOutbox { return c.tx.Outbox() }

func (c callbackTx) Records() apppayments.CallbackRecords { return c.tx.Records() }

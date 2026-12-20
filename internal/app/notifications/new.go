package notifications

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// Service 是通知管理面用例。
//
// UOW 是 InfraUoW，但台账访问走窄能力断言（NotificationCoreUoW）：只有本包与
// 投递 worker 需要六个台账仓储，不把全部 fake UoW 拖进改造。
type Service struct {
	Clock clock.Clock
	UUID  platformuuid.Generator
	UOW   appuow.InfraUoW
	// Publisher 是统一发布端口；管理面直发/重放/预览全部委托给它。
	Publisher *Publisher
}

func NewService(clk clock.Clock, uuidGenerator platformuuid.Generator, unitOfWork appuow.InfraUoW) Service {
	return Service{
		Clock: clk,
		UUID:  uuidGenerator,
		UOW:   unitOfWork,
	}
}

// WithPublisher 注入统一发布端口（组合根调用）。
func (s Service) WithPublisher(publisher *Publisher) Service {
	s.Publisher = publisher
	return s
}

// ledger 返回台账窄能力；未实现时返回内部错误而不是静默降级。
func (s Service) ledger() (appuow.NotificationCoreUoW, error) {
	scoped, ok := s.UOW.(appuow.NotificationCoreUoW)
	if !ok {
		return nil, apperrors.NewInternalf("unit of work %T does not expose notification ledger", s.UOW)
	}
	return scoped, nil
}

// deliveries 返回当前（非事务）句柄上的投递仓储。
func (s Service) deliveries() (domain.DeliveryRepository, error) {
	scoped, err := s.ledger()
	if err != nil {
		return nil, err
	}
	return scoped.NotificationDeliveries(), nil
}

// newID 生成主键。
func (s Service) newID(purpose string) (string, error) {
	id, err := s.UUID.NewString()
	if err != nil {
		return "", apperrors.WrapInternalf(err, "generate %s id", purpose)
	}
	return id, nil
}

// withinTx 在事务内执行并返回台账能力。
func (s Service) withinTx(ctx context.Context, fn func(context.Context, appuow.UnitOfWork, appuow.NotificationCoreUoW) error) error {
	return s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		scoped, ok := tx.(appuow.NotificationCoreUoW)
		if !ok {
			return apperrors.NewInternalf("unit of work %T does not expose notification ledger", tx)
		}
		return fn(ctx, tx, scoped)
	})
}

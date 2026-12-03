package payments

import (
	apporders "github.com/guliangiam/guliangiam/internal/app/orders"
	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
)

// OrderPaymentPort 把支付域（结论翻译 + 金额等价）适配成 orders.PaymentPort。
//
// app/orders 只消费翻译结果，不 import domain/payments；组合根在装配时把本
// 实现注入（apporders.SetPaymentPort）。翻译表与金额精度只保留在支付域。
type OrderPaymentPort struct{}

func (OrderPaymentPort) TranslateTradeStatus(providerType, tradeStatus string) apporders.PaymentOutcome {
	switch domain.TranslateTradeStatus(providerType, tradeStatus) {
	case domain.OutcomeSucceeded:
		return apporders.PaymentOutcomeSucceeded
	case domain.OutcomePending:
		return apporders.PaymentOutcomePending
	case domain.OutcomeFailed:
		return apporders.PaymentOutcomeFailed
	case domain.OutcomeCancelled:
		return apporders.PaymentOutcomeCancelled
	case domain.OutcomeRefunded:
		return apporders.PaymentOutcomeRefunded
	default:
		return apporders.PaymentOutcomeUnknown
	}
}

func (OrderPaymentPort) AmountsEqual(a, b float64) bool {
	return domain.AmountsEqual(a, b)
}

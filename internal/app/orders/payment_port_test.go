package orders

import domainpayments "github.com/guliangiam/guliangiam/internal/domain/payments"

// 测试夹具把订单看到的结果对齐真实支付端口（app/payments.OrderPaymentPort）：
// orders 内部测试不能 import 该实现（它会 import orders，构成测试导入环），
// 因此这里直接复用支付域翻译，保证“回调状态字符串”语义与生产一致。
func init() { SetPaymentPort(testPaymentPort{}) }

type testPaymentPort struct{}

func (testPaymentPort) TranslateTradeStatus(providerType, tradeStatus string) PaymentOutcome {
	switch domainpayments.TranslateTradeStatus(providerType, tradeStatus) {
	case domainpayments.OutcomeSucceeded:
		return PaymentOutcomeSucceeded
	case domainpayments.OutcomePending:
		return PaymentOutcomePending
	case domainpayments.OutcomeFailed:
		return PaymentOutcomeFailed
	case domainpayments.OutcomeCancelled:
		return PaymentOutcomeCancelled
	case domainpayments.OutcomeRefunded:
		return PaymentOutcomeRefunded
	default:
		return PaymentOutcomeUnknown
	}
}

func (testPaymentPort) AmountsEqual(a, b float64) bool {
	return domainpayments.AmountsEqual(a, b)
}

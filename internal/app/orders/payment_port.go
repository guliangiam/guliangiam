package orders

import (
	"sync/atomic"
)

// PaymentOutcome 是支付通道结论在本系统内的词汇表。通道返回的状态字符串
// （`TRADE_SUCCESS`、`PAID`…）是第三方事实，只有支付上下文能决定它意味着
// 哪个生命周期状态；orders 通过 PaymentPort 接收已经翻译好的结论，不再
// import domain/payments。
type PaymentOutcome int

const (
	// PaymentOutcomeUnknown 表示通道返回了本系统不认识的结论；调用方必须
	// 保持状态机不动，不能凭未解析的字符串推进订单。
	PaymentOutcomeUnknown PaymentOutcome = iota
	PaymentOutcomePending
	PaymentOutcomeSucceeded
	PaymentOutcomeFailed
	PaymentOutcomeCancelled
	PaymentOutcomeRefunded
)

// PaymentPort 是 orders 对支付上下文的窄依赖，由组合根注入支付侧实现
// （app/payments.OrderPaymentPort）。PaymentOutcome 的翻译与金额等价判断
// 都属于支付域知识，orders 只消费结果。
type PaymentPort interface {
	TranslateTradeStatus(providerType, tradeStatus string) PaymentOutcome
	AmountsEqual(a, b float64) bool
}

type paymentPortHolder struct{ port PaymentPort }

var sharedPaymentPort atomic.Pointer[paymentPortHolder]

// SetPaymentPort wires the payment port at the composition root.
func SetPaymentPort(port PaymentPort) {
	if port == nil {
		sharedPaymentPort.Store(nil)
		return
	}
	sharedPaymentPort.Store(&paymentPortHolder{port: port})
}

// paymentPort 解析本 Service 的支付端口：字段注入优先，其次组合根装配的
// 共享快照；都没有时返回 nil，由调用方 fail-closed。
func (s Service) paymentPort() PaymentPort {
	if s.PaymentPort != nil {
		return s.PaymentPort
	}
	if holder := sharedPaymentPort.Load(); holder != nil {
		return holder.port
	}
	return nil
}

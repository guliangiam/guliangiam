package payments

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPaymentAmountsRejectNonDecimalRepresentations(t *testing.T) {
	for _, price := range []float64{math.NaN(), math.Inf(1), 1.00001, 100000000000} {
		payment := validAmountPayment(price)
		require.Error(t, payment.Validate(), "price %v must be rejected", price)
	}
	for _, amount := range []float64{math.NaN(), math.Inf(1), 0.00001, 100000000000} {
		refund := validAmountRefund(amount)
		require.Error(t, refund.Validate(), "amount %v must be rejected", amount)
	}
}

func TestPaymentAmountArithmeticUsesFourDecimalUnits(t *testing.T) {
	payment := validAmountPayment(0.3)
	payment.RefundedAmount = 0.1
	payment.RefundingAmount = 0.1

	available, err := payment.AvailableForRefund()
	require.NoError(t, err)
	require.Equal(t, 0.1, available)

	refund := validAmountRefund(0.1)
	total, err := refund.CalculateNewRefundedAmount(0.1, 0.1)
	require.NoError(t, err)
	require.Equal(t, 0.3, total)
}

func validAmountPayment(price float64) *Payment {
	return &Payment{ID: "pay-1", OrganizationID: "org-1", State: StateCreated, Price: price}
}

func validAmountRefund(amount float64) *Refund {
	return &Refund{ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "out-1", Amount: amount}
}

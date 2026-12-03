package subscriptions

import (
	"context"
	"time"

	subscriptiondomain "github.com/guliangiam/guliangiam/internal/domain/subscriptions"
	domainuow "github.com/guliangiam/guliangiam/internal/domain/uow"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// EntitlementChecker implements the login path's paid-user entitlement gate.
//
// auth（IAM Core）不能 import domain/subscriptions（Commerce），因此它只声明
// 一个结构化窄接口，由组合根把本实现注入回去（appauth.SetSubscriptionEntitlement）。
// 语义与原实现一致：只有 active / past_due 且时间窗内仍可授权的订阅才放行。
type EntitlementChecker struct{}

// HasEntitledSubscription reports whether userID holds a subscription that can
// still grant entitlement at now.
func (EntitlementChecker) HasEntitledSubscription(
	ctx context.Context, tx domainuow.UnitOfWork, userID string, now time.Time,
) (bool, error) {
	accessors, ok := tx.(interface {
		Subscriptions() subscriptiondomain.Repository
	})
	if !ok {
		return false, apperrors.NewInternal("unit of work does not expose subscriptions")
	}
	// Filter on the two states that can still grant entitlement (§1.3);
	// `expired`/`cancelled` are terminal and can never do so.
	for _, state := range []string{subscriptiondomain.StateActive, subscriptiondomain.StatePastDue} {
		matched, _, err := accessors.Subscriptions().List(ctx, subscriptiondomain.ListQuery{
			User:     userID,
			State:    &state,
			PageSize: 1,
		})
		if err != nil {
			return false, apperrors.WrapInternal(err, "check subscription")
		}
		if len(matched) > 0 && matched[0].IsEntitled(now) {
			return true, nil
		}
	}
	return false, nil
}

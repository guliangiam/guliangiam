package auth

import "github.com/guliangiam/guliangiam/internal/app/subscriptions"

// 组合根在启动时通过 SetSubscriptionEntitlement 注入真实实现；测试包在
// init 中注入同一个实现，使 paid-user 准入用例走真实判定逻辑（含 active /
// past_due 状态过滤与事务句柄复用），而不是触发「checker 未配置」。
func init() {
	SetSubscriptionEntitlement(subscriptions.EntitlementChecker{})
}

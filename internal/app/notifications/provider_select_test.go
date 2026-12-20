package notifications

import (
	"testing"
	"time"

	providersdomain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
)

func testProvider(id, providerType string, config map[string]any) *providersdomain.NotificationProvider {
	return &providersdomain.NotificationProvider{
		ID:             id,
		OrganizationID: "org-1",
		ProviderType:   providerType,
		Config:         config,
		IsEnabled:      true,
	}
}

// TestSelectProviderCandidatesOrdersByPriorityAndSkipsZeroWeight 固定「渠道内
// 多 Provider 不能只取第一个启用项」的排序语义（DES-010 §6.3）。
func TestSelectProviderCandidatesOrdersByPriorityAndSkipsZeroWeight(t *testing.T) {
	items := []*providersdomain.NotificationProvider{
		testProvider("p-default", "email", nil),
		testProvider("p-high", "email", map[string]any{"priority": float64(10), "weight": float64(50)}),
		testProvider("p-zero", "email", map[string]any{"priority": float64(10), "weight": float64(0)}),
		testProvider("p-other-channel", "sms", map[string]any{"priority": float64(1)}),
		testProvider("p-disabled", "email", map[string]any{"priority": float64(1)}),
	}
	items[4].IsEnabled = false

	zero := func(int) int { return 0 }
	got := selectProviderCandidates(items, ChannelEmail, newProviderHealth(0, 0), time.Now().UTC(), zero)

	ids := make([]string, 0, len(got))
	for _, candidate := range got {
		ids = append(ids, candidate.Provider.ID)
	}
	want := []string{"p-high", "p-default"}
	if len(ids) != len(want) {
		t.Fatalf("candidates = %v, want %v", ids, want)
	}
	for index := range want {
		if ids[index] != want[index] {
			t.Fatalf("candidates = %v, want %v", ids, want)
		}
	}
}

// TestSelectProviderCandidatesKeepsAllWhenEveryWeightIsZero 防止「没配权重」
// 退化成无候选。
func TestSelectProviderCandidatesKeepsAllWhenEveryWeightIsZero(t *testing.T) {
	items := []*providersdomain.NotificationProvider{
		testProvider("p-1", "sms", map[string]any{"weight": float64(0)}),
		testProvider("p-2", "sms", map[string]any{"weight": float64(0)}),
	}
	got := selectProviderCandidates(items, ChannelSMS, newProviderHealth(0, 0), time.Now().UTC(), func(int) int { return 0 })
	if len(got) != 2 {
		t.Fatalf("all-zero weights must keep every candidate, got %d", len(got))
	}
}

// TestSelectProviderCandidatesHonoursHealthOverride 覆盖运维在 config 里显式
// 摘除 Provider 的路径。
func TestSelectProviderCandidatesHonoursHealthOverride(t *testing.T) {
	items := []*providersdomain.NotificationProvider{
		testProvider("p-down", "email", map[string]any{"health": "unhealthy"}),
		testProvider("p-ok", "email", nil),
	}
	got := selectProviderCandidates(items, ChannelEmail, newProviderHealth(0, 0), time.Now().UTC(), func(int) int { return 0 })
	if len(got) != 1 || got[0].Provider.ID != "p-ok" {
		t.Fatalf("candidates = %+v", got)
	}
}

// TestWeightedOrderRespectsWeights 让随机源落在权重区间内，验证加权顺序。
func TestWeightedOrderRespectsWeights(t *testing.T) {
	group := []providerCandidate{
		{Provider: testProvider("a", "email", nil), Weight: 10},
		{Provider: testProvider("b", "email", nil), Weight: 90},
	}
	// 目标值 50 落在 b 的区间（a: [0,10), b: [10,100)）。
	got := weightedOrder(group, func(int) int { return 50 })
	if len(got) != 2 || got[0].Provider.ID != "b" || got[1].Provider.ID != "a" {
		t.Fatalf("weighted order = %+v", got)
	}
}

// TestProviderHealthCircuitBreakerOpensAndRecovers 固定熔断阈值与冷却语义。
func TestProviderHealthCircuitBreakerOpensAndRecovers(t *testing.T) {
	health := newProviderHealth(3, time.Minute)
	now := time.Now().UTC()
	for i := 0; i < 3; i++ {
		if !health.allow("p-1", now) {
			t.Fatalf("provider must stay allowed before the threshold (i=%d)", i)
		}
		health.failure("p-1", now)
	}
	if health.allow("p-1", now.Add(30*time.Second)) {
		t.Fatal("circuit must be open during the cooldown")
	}
	// 冷却结束后半开：放行探测。
	if !health.allow("p-1", now.Add(2*time.Minute)) {
		t.Fatal("circuit must half-open after the cooldown")
	}
	health.success("p-1")
	if !health.allow("p-1", now.Add(2*time.Minute)) {
		t.Fatal("success must close the circuit")
	}
}

func TestFailoverEligibleExcludesUnknown(t *testing.T) {
	if failoverEligible(ErrorClassUnknown) {
		t.Fatal("unknown (timeout) must not fail over: the first provider may have delivered")
	}
	for _, class := range []ErrorClass{ErrorClassPermanent, ErrorClassTransient, ErrorClassRateLimited} {
		if !failoverEligible(class) {
			t.Fatalf("class %s must be eligible for failover", class)
		}
	}
}

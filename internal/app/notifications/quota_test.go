package notifications

import (
	"testing"
	"time"
)

// TestQuotaRulesMatchExportedLimits 断言生成物规则表与导出常量一一对应：
// 有人只改了 limits.yaml 的数值常量映射或手改生成物，这里会先红。
func TestQuotaRulesMatchExportedLimits(t *testing.T) {
	expected := map[Channel]map[time.Duration]int64{
		ChannelSMS:   {quotaHour: DefaultSMSHourlyLimit, quotaDay: DefaultSMSDailyLimit},
		ChannelEmail: {quotaHour: DefaultEmailHourlyLimit, quotaDay: DefaultEmailDailyLimit},
	}
	rules := DefaultQuotaRules()
	if len(rules) != 4 {
		t.Fatalf("rules = %d, want 4 (sms/email × hour/day)", len(rules))
	}
	for _, rule := range rules {
		want, ok := expected[rule.Channel][rule.Window]
		if !ok {
			t.Fatalf("unexpected rule %+v", rule)
		}
		if rule.Limit != want {
			t.Fatalf("rule %+v limit=%d want %d", rule, rule.Limit, want)
		}
	}
}

// TestQuotaRulesNeverLimitInApp 断言站内信不产生任何窗口规则：它是通知的最终兜底。
func TestQuotaRulesNeverLimitInApp(t *testing.T) {
	if !quotaChannelUnlimited(ChannelInApp) {
		t.Fatal("inapp must be registered as unlimited in limits.yaml notification_quota")
	}
	for _, rule := range DefaultQuotaRules() {
		if rule.Channel == ChannelInApp {
			t.Fatalf("inapp must not be rate limited, got rule %+v", rule)
		}
	}
}

// TestQuotaRulesAreIsolatedFromCallers 断言 DefaultQuotaRules 返回副本，
// 调用方改写返回值不得污染后续判定。
func TestQuotaRulesAreIsolatedFromCallers(t *testing.T) {
	rules := DefaultQuotaRules()
	rules[0].Limit = 1_000_000
	if DefaultQuotaRules()[0].Limit == 1_000_000 {
		t.Fatal("DefaultQuotaRules must return a copy of the generated registry rules")
	}
}

package notifications

import (
	"context"
	"strings"
	"time"
)

// 频控（DES-010 §8）：按「收件人 × 渠道 × 窗口」做固定窗口计数。
//
// 依赖不可用时的处置方向是刻意的安全取舍：Redis 故障时**必达类别继续投递**
// （安全告警不能因为计数设施故障而静默），非必达类别降级为仅站内信，并记录
// 降级指标供告警。

// quotaBackendKeyPrefix 保证本模块的计数键不与 HTTP 限流键冲突。
const quotaBackendKeyPrefix = "notification_quota"

// QuotaBackend 是频控计数的最小后端端口。生产实现是 Redis 固定窗口
// （Lua 原子 INCR + 首次设置 PEXPIRE），测试可用内存实现。
type QuotaBackend interface {
	// Increment 在 window 窗口内对 key 自增并返回自增后的计数与剩余 TTL。
	Increment(ctx context.Context, key string, window time.Duration) (int64, time.Duration, error)
}

// QuotaRule 是一个渠道在一个窗口内的配额。
type QuotaRule struct {
	Channel Channel
	Window  time.Duration
	Limit   int64
}

// 默认配额由 contracts/registries/limits.yaml 的 notification_quota 分组生成
// （scripts/gen_notification_quota.py → quota_generated.go），常量名与数值保持
// 既有导出契约；单测断言生成物与常量一致，防止注册表与代码漂移。
const (
	quotaHour = time.Hour
	quotaDay  = 24 * time.Hour
)

// DefaultQuotaRules 返回一期生效的配额规则：短信与邮件受限，站内信不限量。
//
// 规则表来自生成物，这里返回副本，避免调用方（含测试）改写全局表后污染其他用例；
// 登记为不限量的渠道（站内信兜底）一律不出规则——兜底渠道被限流等于让用户
// 彻底收不到通知。
func DefaultQuotaRules() []QuotaRule {
	rules := make([]QuotaRule, 0, len(quotaRegistryRules))
	for _, rule := range quotaRegistryRules {
		if quotaChannelUnlimited(rule.Channel) {
			continue
		}
		rules = append(rules, rule)
	}
	return rules
}

func quotaChannelUnlimited(channel Channel) bool {
	for _, item := range quotaUnlimitedChannels {
		if item == channel {
			return true
		}
	}
	return false
}

// QuotaDecision 是一次频控裁决。
type QuotaDecision struct {
	// Allowed 表示本次是否放行。
	Allowed bool
	// RetryAfter 是建议的 retry-after（窗口剩余时间）。
	RetryAfter time.Duration
	// Failed 表示计数后端不可用，调用方据此决定降级方向：
	// 必达类别继续投递，非必达类别降级为仅站内信。
	Failed bool
}

// QuotaLimiter 按 (organization, user, channel, window) 做固定窗口计数。
type QuotaLimiter struct {
	Backend QuotaBackend
	Rules   []QuotaRule
}

// NewQuotaLimiter 构造频控器。backend 为 nil 表示未配置计数设施：
// 此时一切放行（本地开发/单测），并由运维从指标发现未启用。
func NewQuotaLimiter(backend QuotaBackend, rules []QuotaRule) *QuotaLimiter {
	if len(rules) == 0 {
		rules = DefaultQuotaRules()
	}
	return &QuotaLimiter{Backend: backend, Rules: rules}
}

// Check 判定一次投递是否超限。
func (l *QuotaLimiter) Check(ctx context.Context, organizationID, userID string, channel Channel) QuotaDecision {
	if l == nil || l.Backend == nil {
		return QuotaDecision{Allowed: true}
	}
	for _, rule := range l.Rules {
		if rule.Channel != channel || rule.Limit <= 0 {
			continue
		}
		key := strings.Join([]string{
			quotaBackendKeyPrefix,
			organizationID,
			userID,
			string(channel),
			rule.Window.String(),
		}, ":")
		count, ttl, err := l.Backend.Increment(ctx, key, rule.Window)
		if err != nil {
			return QuotaDecision{Allowed: true, Failed: true}
		}
		if count > rule.Limit {
			if ttl <= 0 {
				ttl = rule.Window
			}
			return QuotaDecision{Allowed: false, RetryAfter: ttl}
		}
	}
	return QuotaDecision{Allowed: true}
}

// DedupeWindow 是「同事件 × 收件人」的去重窗口：窗口内重复事件被合并，
// 防止重复业务动作把同一用户淹没（DES-010 §8.1）。
type DedupeWindow struct {
	Backend QuotaBackend
	Window  time.Duration
}

// DefaultDedupeWindow 是默认去重窗口。
const DefaultDedupeWindow = 10 * time.Minute

// Seen 在窗口内登记一次事件并返回它是否已经出现过。后端不可用时返回 false
// （视为未见过），即宁发勿漏——去重是体验优化，不是安全边界。
func (d *DedupeWindow) Seen(ctx context.Context, organizationID, userID, eventKey string) bool {
	if d == nil || d.Backend == nil || d.Window <= 0 {
		return false
	}
	key := strings.Join([]string{
		quotaBackendKeyPrefix, "dedupe", organizationID, userID, eventKey,
	}, ":")
	count, _, err := d.Backend.Increment(ctx, key, d.Window)
	if err != nil {
		return false
	}
	return count > 1
}

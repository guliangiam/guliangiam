package notifications

import (
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	providersdomain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
)

// 渠道内 Provider 选择（DES-010 §6.3 / G-02）。
//
// 旧实现按 `ProviderType == channel` 取列表第一个启用项，多 Provider 时没有
// 优先级、权重与健康切换。这里实现：
//
//	过滤：is_enabled && 未被标记 unhealthy/disabled && 熔断未打开
//	排序：priority 升序；同优先级按 weight 加权随机（weight=0 视为不参与）
//	切换：首选失败时按同一顺序尝试下一个候选
//
// 优先级/权重来自 Provider 的 config（priority/weight，缺省 100），这是既有
// JSON 列里已经承载的运维参数，不新增结构迁移。健康状态是进程内运行时状态
// （连续失败进入 open，冷却后半开），不入库、不走模板/策略配置。

const (
	providerDefaultPriority = 100
	providerDefaultWeight   = 100
	// providerHealthFailureThreshold 是连续失败多少次后熔断。
	providerHealthFailureThreshold = 3
	// providerHealthCooldown 是熔断后的冷却时长。
	providerHealthCooldown = 60 * time.Second
	// providerMaxFailover 是单条投递单轮最多尝试的 Provider 数。
	providerMaxFailover = 3
)

// providerCandidate 是一个可投递候选。
type providerCandidate struct {
	Provider *providersdomain.NotificationProvider
	Priority int
	Weight   int
}

// providerHealth 是进程内熔断器。
type providerHealth struct {
	mu        sync.Mutex
	threshold int
	cooldown  time.Duration
	failures  map[string]int
	openUntil map[string]time.Time
}

func newProviderHealth(threshold int, cooldown time.Duration) *providerHealth {
	if threshold <= 0 {
		threshold = providerHealthFailureThreshold
	}
	if cooldown <= 0 {
		cooldown = providerHealthCooldown
	}
	return &providerHealth{
		threshold: threshold,
		cooldown:  cooldown,
		failures:  map[string]int{},
		openUntil: map[string]time.Time{},
	}
}

// allow 报告该 Provider 当前是否允许尝试；冷却期结束后放行一次探测（半开）。
func (h *providerHealth) allow(id string, now time.Time) bool {
	if h == nil {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	until, open := h.openUntil[id]
	if !open {
		return true
	}
	if now.Before(until) {
		return false
	}
	// 半开：放行探测，但仍保留失败计数，探测失败会立即重新打开。
	return true
}

func (h *providerHealth) success(id string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.failures, id)
	delete(h.openUntil, id)
}

func (h *providerHealth) failure(id string, now time.Time) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.failures[id]++
	if h.failures[id] >= h.threshold {
		h.openUntil[id] = now.Add(h.cooldown)
		// 保留计数：半开探测再失败立即重新打开，而不是重新累计。
	}
}

// providerPriority/Weight 从 config 读取整型参数（JSON 解码后是 float64，
// 也接受字符串与 int）。
func providerPriority(provider *providersdomain.NotificationProvider) int {
	return configInt(provider, "priority", providerDefaultPriority)
}

func providerWeight(provider *providersdomain.NotificationProvider) int {
	return configInt(provider, "weight", providerDefaultWeight)
}

func configInt(provider *providersdomain.NotificationProvider, key string, def int) int {
	if provider == nil {
		return def
	}
	value, ok := provider.Config[key]
	if !ok {
		return def
	}
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case float32:
		return int(typed)
	case int:
		return typed
	case int64:
		return int(typed)
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(typed)); err == nil {
			return parsed
		}
	}
	return def
}

// providerHealthOverride 允许运维在 config 里显式摘除一个 Provider。
func providerHealthOverride(provider *providersdomain.NotificationProvider) string {
	if provider == nil {
		return ""
	}
	if value, ok := provider.Config["health"].(string); ok {
		return strings.ToLower(strings.TrimSpace(value))
	}
	return ""
}

// selectProviderCandidates 过滤并排序候选。rnd 返回 [0,n) 的随机数，测试可注入。
func selectProviderCandidates(
	items []*providersdomain.NotificationProvider,
	channel Channel,
	health *providerHealth,
	now time.Time,
	rnd func(int) int,
) []providerCandidate {
	candidates := make([]providerCandidate, 0, len(items))
	for _, item := range items {
		if item == nil || !item.IsEnabled || item.ProviderType == "" {
			continue
		}
		if Channel(item.ProviderType) != channel {
			continue
		}
		switch providerHealthOverride(item) {
		case "unhealthy", "disabled", "down":
			continue
		}
		if !health.allow(item.ID, now) {
			continue
		}
		candidates = append(candidates, providerCandidate{
			Provider: item,
			Priority: providerPriority(item),
			Weight:   providerWeight(item),
		})
	}
	if len(candidates) == 0 {
		return nil
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].Priority < candidates[j].Priority
	})

	// 同优先级分组内做加权随机（不放回），保证首选在组内按权重分布。
	ordered := make([]providerCandidate, 0, len(candidates))
	for start := 0; start < len(candidates); {
		end := start + 1
		for end < len(candidates) && candidates[end].Priority == candidates[start].Priority {
			end++
		}
		ordered = append(ordered, weightedOrder(candidates[start:end], rnd)...)
		start = end
	}
	return ordered
}

// weightedOrder 对同优先级分组做加权随机排序。
//
// 权重为 0 的项在存在正权重项时不参与（DES-010 §6.3）；整组权重都为 0 时
// 退化为稳定顺序，避免「无权重配置」直接变成无候选。
func weightedOrder(group []providerCandidate, rnd func(int) int) []providerCandidate {
	anyPositive := false
	for _, item := range group {
		if item.Weight > 0 {
			anyPositive = true
			break
		}
	}
	remaining := make([]providerCandidate, 0, len(group))
	for _, item := range group {
		if anyPositive && item.Weight <= 0 {
			// 有正权重项时，权重 0 不参与（DES-010 §6.3）。
			continue
		}
		remaining = append(remaining, item)
	}

	out := make([]providerCandidate, 0, len(remaining))
	for len(remaining) > 0 {
		total := 0
		for _, item := range remaining {
			total += item.Weight
		}
		if total <= 0 {
			// 整组权重都为 0：退化为稳定顺序，避免「无权重配置」变成无候选。
			out = append(out, remaining...)
			break
		}
		target := 0
		if rnd != nil {
			target = rnd(total)
		}
		accumulated := 0
		picked := len(remaining) - 1
		for index, item := range remaining {
			accumulated += item.Weight
			if target < accumulated {
				picked = index
				break
			}
		}
		out = append(out, remaining[picked])
		remaining = append(remaining[:picked], remaining[picked+1:]...)
	}
	return out
}

// failoverEligible 报告某错误分类是否允许切换到下一个 Provider。
//
// unknown（超时/取消）不切换：请求可能已经送达，换通道重发会造成重复触达，
// 这类结果交给 unknown 对账；永久（地址/模板/鉴权）与临时（5xx/限流）都换。
func failoverEligible(class ErrorClass) bool {
	switch class {
	case ErrorClassPermanent, ErrorClassTransient, ErrorClassRateLimited:
		return true
	}
	return false
}

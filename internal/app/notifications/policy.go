package notifications

import (
	"sort"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
)

// 渠道计划合成（DES-017 §4.1）：四层按固定顺序合成，后层只能收窄或重排前层，
// 不能凭空增加渠道。
//
//	L1 平台默认（notification-events.yaml 的有序 default_channels + mandatory + fallback_eligible）
//	L2 租户覆盖（notification_channel_policies + items）
//	L3 用户偏好/退订（notification_event_preferences + notification_preferences + suppressions）
//	L4 运行时（Provider 可用性 + 频控）
//
// 站内信（inapp）永远隐式存在且是最终兜底：任何一层都不能把它剔除。

// SuppressReason 是渠道被剔除/降级的原因标签（低基数，可直接做指标标签）。
type SuppressReason string

const (
	SuppressUserOptOut          SuppressReason = "user_optout"
	SuppressPreferenceDisabled  SuppressReason = "preference_disabled"
	SuppressChannelFeedback     SuppressReason = "channel_feedback"
	SuppressAdminBlock          SuppressReason = "admin_block"
	SuppressProviderUnavailable SuppressReason = "provider_unavailable"
	SuppressRateLimited         SuppressReason = "rate_limited"
	SuppressNotInPlan           SuppressReason = "not_in_platform_plan"
	// SuppressNoRecipient 表示用户没有该渠道的可达地址（不可用，非投递失败）。
	SuppressNoRecipient SuppressReason = "no_recipient"
)

// suppressionChannelFeedbackUnknown 是抑制表命中后的内存标记：具体 reason 由
// 仓储判定，发布路径不需要区分（也不应把收件人写进日志），统一按渠道反馈处理。
const suppressionChannelFeedbackUnknown domain.SuppressionReason = "channel_feedback"

// PlannedChannel 是计划中的一个渠道。
type PlannedChannel struct {
	Channel       Channel
	Position      int
	Priority      int
	Weight        int
	ProviderGroup string
	// Degraded 表示该渠道曾因频控/降级被剔除但计划被收窄到站内信。
	Degraded bool
}

// SuppressedChannel 是被剔除或被降级的渠道及原因。
type SuppressedChannel struct {
	Channel Channel        `json:"channel"`
	Reason  SuppressReason `json:"reason"`
	Detail  string         `json:"detail,omitempty"`
}

// ChannelPlan 是最终渠道计划。
type ChannelPlan struct {
	EventKey         string
	Mandatory        bool
	FallbackEligible bool
	Channels         []PlannedChannel
	Suppressed       []SuppressedChannel
}

// HasChannel reports whether the plan contains one channel.
func (p ChannelPlan) HasChannel(channel Channel) bool {
	for _, planned := range p.Channels {
		if planned.Channel == channel {
			return true
		}
	}
	return false
}

// PolicyInput 是四层合成所需的全部输入。调用方（Publisher）负责把仓储查询结果
// 与运行时健康/频控判定装进来，本函数保持纯函数以便单测穷举。
type PolicyInput struct {
	EventKey string
	// TenantPolicy 是 L2 命中的租户覆盖（Resolve 已按 exact → category.* → "*" 取值）。
	TenantPolicy *domain.ChannelPolicy
	// EventPreferences 是 L3 事件级用户偏好。
	EventPreferences []*domain.EventPreference
	// CategoryPreferences 是 L3 分类级用户偏好（来自 notification_preferences）。
	CategoryPreferences map[Channel]bool
	// Suppressions 是 L3 渠道侧/用户退订抑制结果（按渠道）。
	Suppressions map[Channel]domain.SuppressionReason
	// Unavailable 是 L4 Provider 不可用判定（按渠道，值为原因）。
	Unavailable map[Channel]string
	// RateLimited 是 L4 频控结果（按渠道）。
	RateLimited map[Channel]bool
}

// ComposeChannelPlan 合成本次投递的渠道计划。
func ComposeChannelPlan(input PolicyInput) (ChannelPlan, error) {
	entry, ok := LookupEvent(input.EventKey)
	if !ok {
		return ChannelPlan{}, errUnknownEvent(input.EventKey)
	}

	plan := ChannelPlan{
		EventKey:         input.EventKey,
		Mandatory:        entry.Mandatory,
		FallbackEligible: entry.FallbackEligible,
	}

	// ── L1：平台默认有序计划 ───────────────────────────────────────────────
	platformOrder := make([]Channel, 0, len(entry.DefaultChannels)+1)
	for _, channel := range entry.DefaultChannels {
		if channel != ChannelInApp {
			platformOrder = append(platformOrder, channel)
		}
	}
	platformSet := make(map[Channel]bool, len(platformOrder))
	for _, channel := range platformOrder {
		platformSet[channel] = true
	}

	// ── L2：租户覆盖（只允许收窄/重排，且不能关闭平台必达与强制兜底）─────────
	ordered := platformOrder
	priorities := map[Channel]PlannedChannel{}
	if policy := input.TenantPolicy; policy != nil && policy.Enabled {
		if policy.MandatoryEscalate {
			plan.Mandatory = true
		}
		// 租户只能把 fallback 打开；平台已允许时不得关闭（必达类别不能失去降级）。
		if policy.FallbackEligible != nil && *policy.FallbackEligible && !plan.Mandatory {
			plan.FallbackEligible = true
		}
		tenantItems := append([]domain.ChannelPolicyItem(nil), policy.Items...)
		sort.SliceStable(tenantItems, func(i, j int) bool {
			return tenantItems[i].Position < tenantItems[j].Position
		})
		reordered := make([]Channel, 0, len(tenantItems))
		for _, item := range tenantItems {
			if item.Channel == ChannelInApp {
				continue
			}
			if !platformSet[item.Channel] {
				// 平台计划里没有的渠道不能由租户凭空引入。
				plan.Suppressed = append(plan.Suppressed, SuppressedChannel{
					Channel: item.Channel,
					Reason:  SuppressNotInPlan,
					Detail:  "tenant policy widened the platform plan",
				})
				continue
			}
			reordered = append(reordered, item.Channel)
			priorities[item.Channel] = PlannedChannel{
				Channel:       item.Channel,
				Position:      item.Position,
				Priority:      item.Priority,
				Weight:        item.Weight,
				ProviderGroup: item.ProviderGroup,
			}
		}
		if len(reordered) > 0 {
			// 租户未列出的平台渠道按平台顺序补齐（收窄需要显式删除，这里采用
			// “显式 items 即完整计划”的语义：未列出即视为移除）。
			ordered = reordered
		}
	}

	// ── L3：用户偏好与抑制 ────────────────────────────────────────────────
	eventPrefs := make(map[Channel]bool, len(input.EventPreferences))
	for _, preference := range input.EventPreferences {
		if preference == nil {
			continue
		}
		eventPrefs[preference.Channel] = preference.Enabled
	}

	// ── L4：运行时可用性与频控 ────────────────────────────────────────────
	kept := make([]PlannedChannel, 0, len(ordered)+1)
	for _, channel := range ordered {
		planned := priorities[channel]
		planned.Channel = channel

		if reason, suppressed := input.Suppressions[channel]; suppressed {
			switch reason {
			case domain.SuppressionUserOptOut:
				// 必达类别跳过用户自主退订。
				if !plan.Mandatory {
					plan.Suppressed = append(plan.Suppressed, SuppressedChannel{Channel: channel, Reason: SuppressUserOptOut})
					continue
				}
			case domain.SuppressionAdminBlock:
				plan.Suppressed = append(plan.Suppressed, SuppressedChannel{Channel: channel, Reason: SuppressAdminBlock})
				continue
			default:
				// 渠道侧反馈（bounce/complaint/provider_unsubscribe）永远生效：
				// 继续向已投诉地址发信会持续损害发信域声誉。
				plan.Suppressed = append(plan.Suppressed, SuppressedChannel{Channel: channel, Reason: SuppressChannelFeedback, Detail: string(reason)})
				continue
			}
		}

		if enabled, hasPreference := eventPrefs[channel]; hasPreference && !enabled {
			if !plan.Mandatory {
				plan.Suppressed = append(plan.Suppressed, SuppressedChannel{Channel: channel, Reason: SuppressPreferenceDisabled, Detail: "event"})
				continue
			}
		} else if !hasPreference {
			if enabled, hasCategory := input.CategoryPreferences[channel]; hasCategory && !enabled {
				if !plan.Mandatory {
					plan.Suppressed = append(plan.Suppressed, SuppressedChannel{Channel: channel, Reason: SuppressPreferenceDisabled, Detail: "category"})
					continue
				}
			}
		}

		if detail, unavailable := input.Unavailable[channel]; unavailable {
			reason := SuppressProviderUnavailable
			if detail == "no_recipient" {
				reason = SuppressNoRecipient
			}
			plan.Suppressed = append(plan.Suppressed, SuppressedChannel{Channel: channel, Reason: reason, Detail: detail})
			continue
		}

		if input.RateLimited[channel] {
			if plan.Mandatory {
				// 必达类别不因频控而静默：继续投递并由指标告警。
				planned.Degraded = true
			} else {
				plan.Suppressed = append(plan.Suppressed, SuppressedChannel{Channel: channel, Reason: SuppressRateLimited})
				continue
			}
		}

		kept = append(kept, planned)
	}

	// 站内信始终在计划末尾，且不受偏好/频控/抑制影响（事务内落库即成功）。
	kept = append(kept, PlannedChannel{Channel: ChannelInApp, Position: len(kept)})
	for index := range kept {
		kept[index].Position = index
	}
	plan.Channels = kept
	return plan, nil
}

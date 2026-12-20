package notifications

import (
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
)

func channelSet(plan ChannelPlan) []Channel {
	out := make([]Channel, 0, len(plan.Channels))
	for _, planned := range plan.Channels {
		out = append(out, planned.Channel)
	}
	return out
}

func reasons(plan ChannelPlan) map[SuppressReason]int {
	out := map[SuppressReason]int{}
	for _, suppressed := range plan.Suppressed {
		out[suppressed.Reason]++
	}
	return out
}

func equalChannels(got, want []Channel) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestComposeChannelPlanUsesL1OrderedDefaults(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{EventKey: "auth.password.changed"})
	if err != nil {
		t.Fatal(err)
	}
	if !equalChannels(channelSet(plan), []Channel{ChannelEmail, ChannelSMS, ChannelInApp}) {
		t.Fatalf("channels = %v", channelSet(plan))
	}
	if !plan.Mandatory || !plan.FallbackEligible {
		t.Fatalf("mandatory=%v fallback=%v", plan.Mandatory, plan.FallbackEligible)
	}
}

func TestComposeChannelPlanRejectsUnknownEvent(t *testing.T) {
	if _, err := ComposeChannelPlan(PolicyInput{EventKey: "nope.not.registered"}); err == nil {
		t.Fatal("expected error for unregistered event")
	}
}

func TestComposeChannelPlanTenantReorderAndNarrow(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey: "auth.password.changed",
		TenantPolicy: &domain.ChannelPolicy{
			Enabled: true,
			Items: []domain.ChannelPolicyItem{
				{Channel: ChannelSMS, Position: 0},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// 租户显式 items 即完整计划：只保留 sms，站内信仍在末尾。
	if !equalChannels(channelSet(plan), []Channel{ChannelSMS, ChannelInApp}) {
		t.Fatalf("channels = %v", channelSet(plan))
	}
}

func TestComposeChannelPlanTenantCannotWidenPlatformPlan(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey: "user.registered",
		TenantPolicy: &domain.ChannelPolicy{
			Enabled: true,
			Items: []domain.ChannelPolicyItem{
				{Channel: ChannelSMS, Position: 0},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if equalChannels(channelSet(plan), []Channel{ChannelSMS, ChannelInApp}) {
		t.Fatal("tenant must not introduce a channel absent from the platform plan")
	}
	if reasons(plan)[SuppressNotInPlan] != 1 {
		t.Fatalf("suppressed = %+v", plan.Suppressed)
	}
}

func TestComposeChannelPlanDisabledTenantPolicyFallsBackToDefaults(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey: "user.registered",
		TenantPolicy: &domain.ChannelPolicy{
			Enabled: false,
			Items:   []domain.ChannelPolicyItem{{Channel: ChannelSMS, Position: 0}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !equalChannels(channelSet(plan), []Channel{ChannelEmail, ChannelInApp}) {
		t.Fatalf("channels = %v", channelSet(plan))
	}
}

func TestComposeChannelPlanUserOptOutSkippedForMandatory(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey: "auth.password.changed",
		Suppressions: map[Channel]domain.SuppressionReason{
			ChannelEmail: domain.SuppressionUserOptOut,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !plan.HasChannel(ChannelEmail) {
		t.Fatal("mandatory event must ignore a user opt-out")
	}
}

func TestComposeChannelPlanUserOptOutAppliesToNonMandatory(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey: "tickets.replied",
		Suppressions: map[Channel]domain.SuppressionReason{
			ChannelEmail: domain.SuppressionUserOptOut,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.HasChannel(ChannelEmail) {
		t.Fatal("non-mandatory event must honour user opt-out")
	}
	if reasons(plan)[SuppressUserOptOut] != 1 {
		t.Fatalf("suppressed = %+v", plan.Suppressed)
	}
}

func TestComposeChannelPlanChannelFeedbackAlwaysWins(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey: "auth.password.changed",
		Suppressions: map[Channel]domain.SuppressionReason{
			ChannelEmail: domain.SuppressionComplaint,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.HasChannel(ChannelEmail) {
		t.Fatal("complaint suppression must win even for mandatory events")
	}
	if reasons(plan)[SuppressChannelFeedback] != 1 {
		t.Fatalf("suppressed = %+v", plan.Suppressed)
	}
}

func TestComposeChannelPlanEventPreferenceOverridesCategory(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey: "tickets.replied",
		EventPreferences: []*domain.EventPreference{
			{EventType: "tickets.replied", Channel: ChannelEmail, Enabled: true},
		},
		CategoryPreferences: map[Channel]bool{ChannelEmail: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !plan.HasChannel(ChannelEmail) {
		t.Fatal("event-level preference must override category-level")
	}
}

func TestComposeChannelPlanCategoryPreferenceUsedWhenNoEventOverride(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey:            "tickets.replied",
		CategoryPreferences: map[Channel]bool{ChannelEmail: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.HasChannel(ChannelEmail) {
		t.Fatal("category-level preference must disable the channel")
	}
}

func TestComposeChannelPlanRateLimitDegradesNonMandatoryToInApp(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey:    "tickets.replied",
		RateLimited: map[Channel]bool{ChannelEmail: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !equalChannels(channelSet(plan), []Channel{ChannelInApp}) {
		t.Fatalf("channels = %v", channelSet(plan))
	}
	if reasons(plan)[SuppressRateLimited] != 1 {
		t.Fatalf("suppressed = %+v", plan.Suppressed)
	}
}

func TestComposeChannelPlanRateLimitKeepsMandatory(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey:    "auth.password.changed",
		RateLimited: map[Channel]bool{ChannelSMS: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !plan.HasChannel(ChannelSMS) {
		t.Fatal("mandatory event must continue despite rate limiting")
	}
}

func TestComposeChannelPlanNoRecipientDropsChannel(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey:    "tickets.replied",
		Unavailable: map[Channel]string{ChannelEmail: "no_recipient"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.HasChannel(ChannelEmail) {
		t.Fatal("channel without a recipient must be dropped")
	}
	if reasons(plan)[SuppressNoRecipient] != 1 {
		t.Fatalf("suppressed = %+v", plan.Suppressed)
	}
}

func TestComposeChannelPlanAlwaysEndsWithInApp(t *testing.T) {
	plan, err := ComposeChannelPlan(PolicyInput{
		EventKey: "risk.critical_alert.dispatched",
		Suppressions: map[Channel]domain.SuppressionReason{
			ChannelEmail: domain.SuppressionComplaint,
			ChannelSMS:   domain.SuppressionAdminBlock,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	channels := channelSet(plan)
	if channels[len(channels)-1] != ChannelInApp {
		t.Fatalf("last channel = %v, want inapp", channels)
	}
}

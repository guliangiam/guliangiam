package notifications

import "strings"

// Channel is one logical delivery channel. The closed set matches the CHECK
// constraints on notification_templates / notification_deliveries (V33).
//
// In-app (inapp) is a first-class channel and the final fallback: every plan
// includes it and it never depends on an external provider.
type Channel string

const (
	ChannelInApp          Channel = "inapp"
	ChannelEmail          Channel = "email"
	ChannelSMS            Channel = "sms"
	ChannelWeChatOfficial Channel = "wechat_official"
	ChannelWeComApp       Channel = "wecom_app"
	ChannelDingTalk       Channel = "dingtalk"
	ChannelLark           Channel = "lark"
	ChannelQQ             Channel = "qq"
)

// SupportedChannels is the closed channel set in the order used by the
// registry documentation. It is the single source for validation.
var SupportedChannels = []Channel{
	ChannelInApp,
	ChannelEmail,
	ChannelSMS,
	ChannelWeChatOfficial,
	ChannelWeComApp,
	ChannelDingTalk,
	ChannelLark,
	ChannelQQ,
}

// ExternalChannels lists the channels that require a provider. inapp is
// excluded because it is satisfied by the inbox transaction itself.
func ExternalChannels() []Channel {
	out := make([]Channel, 0, len(SupportedChannels)-1)
	for _, channel := range SupportedChannels {
		if channel != ChannelInApp {
			out = append(out, channel)
		}
	}
	return out
}

// ParseChannel normalizes and validates a channel name.
func ParseChannel(value string) (Channel, bool) {
	normalized := Channel(strings.ToLower(strings.TrimSpace(value)))
	for _, channel := range SupportedChannels {
		if channel == normalized {
			return channel, true
		}
	}
	return "", false
}

// IsExternal reports whether the channel needs an outbound provider.
func (c Channel) IsExternal() bool {
	return c != "" && c != ChannelInApp
}

// String implements fmt.Stringer.
func (c Channel) String() string { return string(c) }

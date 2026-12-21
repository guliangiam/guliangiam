package notifications

import (
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// NTF-05 回归：管理面直发/测试发送由操作者显式提供 subject/content，必须优先于
// 注册表规范模板；否则调用方不带 variables 时，{{title}}/{{content}} 被剥离成
// 空正文，合法请求恒 400。
func TestRenderPrefersExplicitContentForDirectSend(t *testing.T) {
	out, err := Render(RenderInput{
		EventKey:      "notifications.broadcast.sent",
		Channel:       ChannelEmail,
		PreferLegacy:  true,
		LegacyTitle:   "维护通知",
		LegacyContent: "系统将于今晚 22:00 维护。",
	})
	require.NoError(t, err)
	assert.Equal(t, "维护通知", out.Subject)
	assert.Equal(t, "系统将于今晚 22:00 维护。", out.Content)
	assert.Equal(t, domain.RenderSourceLegacy, out.RenderSource)
}

func TestRenderPrefersExplicitContentForSMSWithoutSubject(t *testing.T) {
	out, err := Render(RenderInput{
		EventKey:      "notifications.broadcast.sent",
		Channel:       ChannelSMS,
		PreferLegacy:  true,
		LegacyContent: "系统将于今晚维护。",
	})
	require.NoError(t, err)
	assert.Empty(t, out.Subject, "短信没有标题字段")
	assert.Equal(t, "系统将于今晚维护。", out.Content)
}

func TestRenderWithoutPreferLegacyKeepsRegistryTemplate(t *testing.T) {
	// 事件驱动路径（Publish）仍以注册表模板为准：缺变量的广播正文为空即失败，
	// 不允许把空消息发出去。
	_, err := Render(RenderInput{
		EventKey:      "notifications.broadcast.sent",
		Channel:       ChannelEmail,
		LegacyTitle:   "维护通知",
		LegacyContent: "系统将于今晚维护。",
	})
	require.Error(t, err)
}

func TestRenderPreferLegacyFallsBackToTemplateWithoutContent(t *testing.T) {
	// 显式内容为空时不能强行走 legacy，仍按注册表模板解析变量。
	out, err := Render(RenderInput{
		EventKey:     "notifications.broadcast.sent",
		Channel:      ChannelEmail,
		PreferLegacy: true,
		Variables:    map[string]any{"title": "维护通知", "content": "今晚维护。"},
	})
	require.NoError(t, err)
	assert.Equal(t, "维护通知", out.Subject)
	assert.Equal(t, "今晚维护。", out.Content)
	assert.Equal(t, domain.RenderSourceTemplate, out.RenderSource)
}

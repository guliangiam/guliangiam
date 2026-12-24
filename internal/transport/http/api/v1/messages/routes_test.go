package messages

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRoutes(t *testing.T) {
	routes := Routes()
	assert.NotEmpty(t, routes)
	for _, r := range routes {
		assert.NotEmpty(t, r.Pattern)
		assert.NotEmpty(t, r.Method)
	}
}

// TestFrozenLegacyMessagesSurface 锁定 GAP-N-04 遗留消息三端点：在 JD-14
// 完成 PEP 回退核对与正式弃用裁决前，方法/路径/权限键/OperationID 不得删除
// 或改名，且 Summary 必须保留 frozen-legacy 标注（该标注会进入 OpenAPI）。
func TestFrozenLegacyMessagesSurface(t *testing.T) {
	routes := Routes()
	byOperation := make(map[string]struct {
		method     string
		pattern    string
		permission string
		summary    string
	}, len(routes))
	for _, r := range routes {
		byOperation[r.OperationID] = struct {
			method     string
			pattern    string
			permission string
			summary    string
		}{r.Method, r.Pattern, r.Permission, r.Summary}
	}

	expected := map[string]struct {
		method     string
		pattern    string
		permission string
	}{
		"SendEmail":        {"POST", "/api/v1/messages/email", "messages.email"},
		"SendSms":          {"POST", "/api/v1/messages/sms", "messages.sms"},
		"SendNotification": {"POST", "/api/v1/messages/notification", "messages.notification"},
	}
	assert.Len(t, routes, len(expected), "遗留端点数量变化必须先完成 GAP-N-04/JD-14 裁决")
	for op, want := range expected {
		got, ok := byOperation[op]
		if assert.True(t, ok, "缺少遗留 OperationID %s", op) {
			assert.Equal(t, want.method, got.method, op)
			assert.Equal(t, want.pattern, got.pattern, op)
			assert.Equal(t, want.permission, got.permission, op)
			assert.Contains(t, got.summary, "Frozen legacy", op)
		}
	}
}

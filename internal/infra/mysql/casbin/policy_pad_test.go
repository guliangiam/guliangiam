package casbin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// padPolicyRule 是 MySQL 侧与 PG 同源的 F1 修复点：p 行按模型元数对齐，
// 空 organization 列必须原样保留在 v1 位，只有超出元数的非空尾列才计为截断。
// 这里直接对纯函数断言，避免依赖 sqlmock 行集与真实数据库。
func TestPadPolicyRule_KeepsEmptyOrganizationColumn(t *testing.T) {
	m := newModel(t)

	rule, dropped := padPolicyRule(m, "p", []string{"alice", "", "captcha-providers", "read", "", ""})
	require.Len(t, rule, 4)
	assert.Equal(t, []string{"alice", "", "captcha-providers", "read"}, rule)
	assert.Zero(t, dropped, "空 organization 列属于合法列位，不得计为截断")
}

func TestPadPolicyRule_TrimsMetadataTailAndCountsDropped(t *testing.T) {
	m := newModel(t)

	rule, dropped := padPolicyRule(m, "p",
		[]string{"alice", "built-in", "users", "*", "2030-01-01T00:00:00Z", `{"source":"legacy"}`})
	require.Len(t, rule, 4)
	assert.Equal(t, []string{"alice", "built-in", "users", "*"}, rule)
	assert.Equal(t, 2, dropped)

	// 尾列为空时虽然被截断，但不产生告警计数。
	_, dropped = padPolicyRule(m, "p", []string{"alice", "built-in", "users", "*", "", ""})
	assert.Zero(t, dropped)
}

func TestPadPolicyRule_PadsShortRow(t *testing.T) {
	m := newModel(t)

	rule, dropped := padPolicyRule(m, "p", []string{"alice", "built-in"})
	require.Len(t, rule, 4)
	assert.Equal(t, []string{"alice", "built-in", "", ""}, rule)
	assert.Zero(t, dropped)
}

func TestPadPolicyRule_UnknownPTypeFallsBackToNonEmpty(t *testing.T) {
	m := newModel(t)

	rule, dropped := padPolicyRule(m, "p2", []string{"alice", "", "users", "read", "", ""})
	assert.Equal(t, []string{"alice", "users", "read"}, rule)
	assert.Zero(t, dropped)
}

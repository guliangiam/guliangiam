package casbin

import (
	"context"
	"testing"

	casbinmodel "github.com/casbin/casbin/v3/model"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/guliangiam/guliangiam/internal/platform/casbinmetrics"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/require"
)

// shiftedMetricValue 通过 client_model 读取计数器（与 platform/jwks 的用例一致），
// 避免为读指标引入 prometheus/testutil 的额外模块。
func shiftedMetricValue(t *testing.T) float64 {
	t.Helper()
	metric := &dto.Metric{}
	require.NoError(t, casbinmetrics.PolicyLoadSkippedRowsTotal.
		WithLabelValues("shifted_ptype").Write(metric))
	return metric.GetCounter().GetValue()
}

// F6 写入缺陷把策略类型当成规则首列（v0 ∈ {p,g,p<n>,g<n>}）。这类行永远匹配
// 不到真实请求，只能靠 check-casbin-misaligned-policies 清理；加载期必须先能
// 观测到它们，否则清理没有触发信号。计数不跳过行：v0 恰好叫 p/g2 的合法策略
// 不能被静默丢弃。
func TestLoadPolicy_CountsShiftedPolicyType(t *testing.T) {
	db := &stubPolicyQuerier{rows: shared.NewMockRows([][]any{
		{"p", "p", "alice", "data1", "read", "", nil},
		// 数据库工程师结论：旧版只可能写 p 段，但 pType='g' 会落成 v0='g'。
		{"p", "g", "bob", "data2", "write", "", nil},
		{"g", "g2", "admin", "built-in", "", "", nil},
		{"p", "alice", "", "captcha-providers", "read", "", nil},
		{"p2", "bob", "data2", "write", "", "", nil},
	})}

	m, err := casbinmodel.NewModelFromString(threeArgModel)
	require.NoError(t, err)

	before := shiftedMetricValue(t)
	require.NoError(t, loadPolicy(context.Background(), db, "enforcer-1", m))
	after := shiftedMetricValue(t)

	// v0 = p / g / g2 三行命中；正常行与未知 ptype 行不命中。
	require.Equal(t, before+3, after)
	// 命中只产生指标，不改加载形状：未知 ptype 行仍按 F1 规则跳过。
	require.Len(t, m["p"]["p"].Policy, 3)
	require.Len(t, m["g"]["g"].Policy, 1)
}

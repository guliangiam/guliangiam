package casbinmetrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// /metrics 由 promhttp.Handler() 从默认注册表抓取，而本包的 CounterVec 用 promauto
// 构建。若有人把它改成 NewCounterVec 又忘了 MustRegister，指标会静默消失——
// 加载期跳过行再也没有可观测信号，F6 这类写入缺陷只能靠人工发现。
func TestPolicyLoadSkippedRowsTotalIsExposedOnMetrics(t *testing.T) {
	for _, reason := range []string{"unknown_ptype", "trimmed_tail", "shifted_ptype"} {
		PolicyLoadSkippedRowsTotal.WithLabelValues(reason).Add(0)
	}

	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)

	for _, family := range families {
		if family.GetName() != "guliangiam_casbin_policy_load_skipped_rows_total" {
			continue
		}
		reasons := make(map[string]bool, len(family.GetMetric()))
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "reason" {
					reasons[label.GetValue()] = true
				}
			}
		}
		assert.True(t, reasons["shifted_ptype"], "shifted_ptype 必须出现在 /metrics 的 reason 标签中")
		assert.True(t, reasons["unknown_ptype"])
		assert.True(t, reasons["trimmed_tail"])
		return
	}
	t.Fatal("默认注册表中缺少 guliangiam_casbin_policy_load_skipped_rows_total")
}

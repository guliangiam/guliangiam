// Package casbinmetrics 暴露 Casbin 策略加载的可观测性指标。
//
// 适配器在加载策略时会跳过模型不认识的 ptype、截断超出模型元数的尾列。
// 这两类行在修复前会让整库 LoadPolicy 失败（租户级 503，E2E F1/F6），
// 因此必须可观测：指标用于发现仍然存在的错位/历史行，日志用于定位具体 enforcer。
package casbinmetrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const metricNamespace = "guliangiam"

var (
	// PolicyLoadSkippedRowsTotal 统计加载期被跳过的策略行，reason 取值：
	// unknown_ptype（模型中没有该 ptype）、trimmed_tail（超出模型元数的非空尾列）。
	PolicyLoadSkippedRowsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: metricNamespace,
			Subsystem: "casbin",
			Name:      "policy_load_skipped_rows_total",
			Help:      "Casbin policy rows skipped or trimmed while loading, by reason",
		},
		[]string{"reason"},
	)
)

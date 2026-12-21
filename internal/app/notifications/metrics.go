package notifications

import (
	"strconv"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// 通知维度指标（DES-017 §13.1）。标签一律低基数：渠道/状态/错误分类/原因，
// 禁止出现 organization_id、user_id、收件人与模板正文（高基数 + 敏感泄漏）。
const metricNamespace = "guliangiam"

var (
	// notificationPublishTotal 度量发布结果与幂等命中。
	notificationPublishTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricNamespace,
		Name:      "notification_publish_total",
		Help:      "Notification publish requests by event category and result",
	}, []string{"event_category", "result"})

	// notificationDeliveryTotal 度量各渠道投递结果分布。
	notificationDeliveryTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricNamespace,
		Name:      "notification_delivery_total",
		Help:      "Notification delivery attempts by channel and terminal status",
	}, []string{"channel", "status"})

	// notificationDeliveryLatency 度量入队到首次尝试的时延。
	notificationDeliveryLatency = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: metricNamespace,
		Name:      "notification_delivery_latency_seconds",
		Help:      "Seconds between delivery enqueue and first send attempt",
		Buckets:   []float64{0.5, 1, 5, 15, 30, 60, 300, 900, 3600},
	}, []string{"channel"})

	// notificationQueueDepth 是积压视图（尤其 pending 与 dead）。
	notificationQueueDepth = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: metricNamespace,
		Name:      "notification_queue_depth",
		Help:      "Notification deliveries by status",
	}, []string{"channel", "status"})

	// notificationLeaseReclaimed 反映副本不稳定性：租约被回收说明有进程崩溃或超时。
	notificationLeaseReclaimed = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricNamespace,
		Name:      "notification_lease_reclaimed_total",
		Help:      "Notification delivery leases reclaimed after expiry",
	}, []string{"channel"})

	// notificationDeadLetter 是死信速率。
	notificationDeadLetter = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricNamespace,
		Name:      "notification_dead_letter_total",
		Help:      "Notification deliveries moved to dead letter by channel and error class",
	}, []string{"channel", "error_class"})

	// notificationSuppressed 是频控/抑制/偏好剔除量。
	notificationSuppressed = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricNamespace,
		Name:      "notification_suppressed_total",
		Help:      "Notification channel suppressions by reason",
	}, []string{"reason"})

	// notificationLocaleFallback 度量多语言真实覆盖度。
	notificationLocaleFallback = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricNamespace,
		Name:      "notification_locale_fallback_total",
		Help:      "Notification template locale fallbacks",
	}, []string{"from_locale", "to_locale"})

	// notificationRenderSource 度量 legacy 收敛进度。
	notificationRenderSource = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricNamespace,
		Name:      "notification_render_source_total",
		Help:      "Notification rendered content source (template/legacy)",
	}, []string{"source"})

	// notificationUnknownReconciled 度量 unknown 投递对账的发现量（action 取 stale|error）。
	notificationUnknownReconciled = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricNamespace,
		Name:      "notification_unknown_reconciled_total",
		Help:      "Notification unknown delivery outcomes surfaced by the reconciliation job",
	}, []string{"action"})

	// notificationPublishDegraded 记录频控设施不可用时的降级方向。
	notificationPublishDegraded = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricNamespace,
		Name:      "notification_quota_degraded_total",
		Help:      "Notification quota checks degraded because the counter backend was unavailable",
	}, []string{"mandatory"})
)

func observePublish(category, result string) {
	if category == "" {
		category = "unknown"
	}
	notificationPublishTotal.WithLabelValues(category, result).Inc()
}

func observeDelivery(channel Channel, status DeliveryStatus) {
	notificationDeliveryTotal.WithLabelValues(string(channel), string(status)).Inc()
}

// queueDepthState 是进程内的积压计数：gauge 只能靠「入队 +1 / 终态转移 -1」
// 近似，进程重启后从 0 开始，因此把值夹紧到非负，避免出现负积压。
var (
	queueDepthMu    sync.Mutex
	queueDepthState = map[string]float64{}
)

// observeQueueDepth 按状态转移更新每一渠道/状态的当前积压条数。
// delta 为 +1（入队/进入该状态）或 -1（离开该状态）。
func observeQueueDepth(channel Channel, status DeliveryStatus, delta float64) {
	if channel == "" || status == "" {
		return
	}
	key := string(channel) + "|" + string(status)
	queueDepthMu.Lock()
	defer queueDepthMu.Unlock()
	next := queueDepthState[key] + delta
	if next < 0 {
		next = 0
	}
	queueDepthState[key] = next
	notificationQueueDepth.WithLabelValues(string(channel), string(status)).Set(next)
}

func observeSuppressed(reason SuppressReason) {
	notificationSuppressed.WithLabelValues(string(reason)).Inc()
}

func observeRenderSource(source RenderSource) {
	notificationRenderSource.WithLabelValues(string(source)).Inc()
}

func observeLocaleFallback(from, to string) {
	notificationLocaleFallback.WithLabelValues(from, to).Inc()
}

func observeDeadLetter(channel Channel, class ErrorClass) {
	notificationDeadLetter.WithLabelValues(string(channel), string(class)).Inc()
}

func observeLeaseReclaimed(channel Channel) {
	notificationLeaseReclaimed.WithLabelValues(string(channel)).Inc()
}

func observeQuotaDegraded(mandatory bool) {
	notificationPublishDegraded.WithLabelValues(strconv.FormatBool(mandatory)).Inc()
}

func observeUnknownReconciled(action string) {
	if action == "" {
		action = "unknown"
	}
	notificationUnknownReconciled.WithLabelValues(action).Inc()
}

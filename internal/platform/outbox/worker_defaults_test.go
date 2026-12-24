package outbox

import (
	"testing"
	"time"
)

// TestWorkerDefaultTuningConstants 锁定 GAP-O-02 统一后的 Worker 内置默认调参。
//
// 这些值是“代码内置默认”，与 contracts/registries/outbox.yaml 登记的运维推荐
// profile（poll 500ms / batch 100 / max_attempts 12）不是同一口径：后者的
// OUTBOX_* 环境变量尚未登记进 env.yaml 也无代码消费，对齐需契约变更与运维确认。
// 因此本测试只锁定代码现状，任何默认值调整都应在对应 GAP-O-02 剩余项授权后
// 连同契约/部署一起修改，不得单独漂移。
func TestWorkerDefaultTuningConstants(t *testing.T) {
	cases := []struct {
		name string
		got  time.Duration
		want time.Duration
	}{
		{"poll interval", DefaultPollInterval, 5 * time.Second},
		{"lock ttl", DefaultLockTTL, 30 * time.Second},
		{"backoff base", DefaultBackoffBase, time.Second},
		{"backoff cap", DefaultBackoffCap, 32 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Fatalf("%s = %v, want %v", tc.name, tc.got, tc.want)
			}
		})
	}
	if DefaultBatchSize != 10 {
		t.Fatalf("batch size = %d, want 10", DefaultBatchSize)
	}
}

// TestNewWorkerUsesDefaultTuning 不传任何 Option 时，NewWorker 必须采用共享
// 默认常量；这是两处装配点省略 Option 时的等价基线。
func TestNewWorkerUsesDefaultTuning(t *testing.T) {
	w := NewWorker(nil, nil, "defaults")

	if w.pollInt != DefaultPollInterval {
		t.Fatalf("pollInt = %v, want %v", w.pollInt, DefaultPollInterval)
	}
	if w.lockTTL != DefaultLockTTL {
		t.Fatalf("lockTTL = %v, want %v", w.lockTTL, DefaultLockTTL)
	}
	if w.batchSize != DefaultBatchSize {
		t.Fatalf("batchSize = %d, want %d", w.batchSize, DefaultBatchSize)
	}
	if w.backoffBase != DefaultBackoffBase {
		t.Fatalf("backoffBase = %v, want %v", w.backoffBase, DefaultBackoffBase)
	}
	if w.backoffCap != DefaultBackoffCap {
		t.Fatalf("backoffCap = %v, want %v", w.backoffCap, DefaultBackoffCap)
	}
}

// TestExplicitDefaultOptionsEquivalentToNoOptions 模拟主进程/独立 Worker 两处
// 装配：显式用默认常量传 Option 后，Worker 调参必须与零 Option 构造完全一致，
// 防止装配点再次引入独立硬编码字面量。
func TestExplicitDefaultOptionsEquivalentToNoOptions(t *testing.T) {
	implicit := NewWorker(nil, nil, "implicit")
	explicit := NewWorker(nil, nil, "explicit",
		WithPollInterval(DefaultPollInterval),
		WithLockTTL(DefaultLockTTL),
		WithBatchSize(DefaultBatchSize),
		WithBackoff(DefaultBackoffBase, DefaultBackoffCap),
	)

	if explicit.pollInt != implicit.pollInt {
		t.Fatalf("poll drift: explicit=%v implicit=%v", explicit.pollInt, implicit.pollInt)
	}
	if explicit.lockTTL != implicit.lockTTL {
		t.Fatalf("lockTTL drift: explicit=%v implicit=%v", explicit.lockTTL, implicit.lockTTL)
	}
	if explicit.batchSize != implicit.batchSize {
		t.Fatalf("batchSize drift: explicit=%d implicit=%d", explicit.batchSize, implicit.batchSize)
	}
	if explicit.backoffBase != implicit.backoffBase || explicit.backoffCap != implicit.backoffCap {
		t.Fatalf("backoff drift: explicit=%v→%v implicit=%v→%v",
			explicit.backoffBase, explicit.backoffCap, implicit.backoffBase, implicit.backoffCap)
	}
}

// TestNewWorkerInvalidBatchFallsBackToDefault 保持既有防御：非法 batch 回退到
// 默认常量而非散落字面量。
func TestNewWorkerInvalidBatchFallsBackToDefault(t *testing.T) {
	w := NewWorker(nil, nil, "bad-batch", WithBatchSize(0))
	if w.batchSize != DefaultBatchSize {
		t.Fatalf("batchSize = %d, want fallback %d", w.batchSize, DefaultBatchSize)
	}
}

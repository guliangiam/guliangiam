package notificationledger

import (
	"regexp"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 本文件锁定通知投递台账（DES-017/ADR-041）worker SQL 的状态迁移边集合。
//
// GAP-N-01 指出：状态机事实分散在 domain 常量、worker 分支与 SQL 的
// SET/WHERE 字符串里，contracts/registries/state-machines.yaml 又未聚合该台账，
// 漂移不会被任何门禁发现。这里以表驱动测试把每条 SQL 迁移语句的
// 「源状态守卫 → 目标状态 + fencing 条件」固化；任何人改动 SQL 状态边都必须
// 同时显式更新本表，从而让评审可见，而不是静默改变投递语义。

var (
	// setStatusRe 捕获 `SET status = 'x'` 的目标状态。
	setStatusRe = regexp.MustCompile(`(?i)SET\s+status\s*=\s*'([a-z_]+)'`)
	// statusEqRe 捕获 `status = 'x'` 源/守卫状态。
	statusEqRe = regexp.MustCompile(`(?i)status\s*=\s*'([a-z_]+)'`)
	// statusInRe 捕获 `status IN ('a', 'b')` 守卫集合。
	statusInRe  = regexp.MustCompile(`(?is)status\s+IN\s*\(([^)]*)\)`)
	stringLitRe = regexp.MustCompile(`'([a-z_]+)'`)
)

// deliveryStatusClosedSet 必须与 domain 八态及 V34 的
// ck_notification_deliveries_status CHECK 闭集保持一致。
func deliveryStatusClosedSet() map[string]bool {
	return map[string]bool{
		string(domain.DeliveryPending):    true,
		string(domain.DeliveryProcessing): true,
		string(domain.DeliverySent):       true,
		string(domain.DeliveryRetryWait):  true,
		string(domain.DeliveryUnknown):    true,
		string(domain.DeliveryFailed):     true,
		string(domain.DeliveryDead):       true,
		string(domain.DeliverySuppressed): true,
	}
}

type statusEdgeCase struct {
	name        string
	query       string
	wantTargets []string // SET status 目标（按语句顺序）
	wantSources []string // WHERE 守卫允许的源状态集合
	wantFencing string   // 必须包含的完整守卫片段（空表示不校验）
}

func TestDeliveryStatusTransitionEdgesLocked(t *testing.T) {
	cases := []statusEdgeCase{
		{
			name:        "claim-due: pending/retry_wait -> processing",
			query:       queryClaimDue,
			wantTargets: []string{"processing"},
			wantSources: []string{"pending", "retry_wait"},
		},
		{
			name:        "reclaim-expired: processing -> pending (crash recovery, no attempt cost)",
			query:       queryReclaimExpired,
			wantTargets: []string{"pending"},
			wantSources: []string{"processing"},
		},
		{
			name:        "mark-sent: processing -> sent",
			query:       queryMarkSent,
			wantTargets: []string{"sent"},
			wantSources: []string{"processing"},
			wantFencing: "WHERE id = $1 AND locked_by = $2 AND revision = $3 AND status = 'processing'",
		},
		{
			name:        "mark-retry: processing -> retry_wait",
			query:       queryMarkRetry,
			wantTargets: []string{"retry_wait"},
			wantSources: []string{"processing"},
			wantFencing: "WHERE id = $1 AND locked_by = $2 AND revision = $3 AND status = 'processing'",
		},
		{
			name:        "mark-unknown: processing -> unknown",
			query:       queryMarkUnknown,
			wantTargets: []string{"unknown"},
			wantSources: []string{"processing"},
			wantFencing: "WHERE id = $1 AND locked_by = $2 AND revision = $3 AND status = 'processing'",
		},
		{
			name:        "mark-dead: processing -> dead",
			query:       queryMarkDead,
			wantTargets: []string{"dead"},
			wantSources: []string{"processing"},
			wantFencing: "WHERE id = $1 AND locked_by = $2 AND revision = $3 AND status = 'processing'",
		},
		{
			name:        "mark-suppressed: processing -> suppressed",
			query:       queryMarkSuppressed,
			wantTargets: []string{"suppressed"},
			wantSources: []string{"processing"},
			wantFencing: "WHERE id = $1 AND locked_by = $2 AND revision = $3 AND status = 'processing'",
		},
		{
			name:        "requeue: dead/failed -> pending (manual replay)",
			query:       queryRequeue,
			wantTargets: []string{"pending"},
			wantSources: []string{"dead", "failed"},
		},
	}

	closed := deliveryStatusClosedSet()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			targets := setStatusRe.FindAllStringSubmatch(tc.query, -1)
			gotTargets := make([]string, 0, len(targets))
			for _, m := range targets {
				gotTargets = append(gotTargets, m[1])
			}
			assert.Equal(t, tc.wantTargets, gotTargets, "SET status 目标边被改动，需显式更新状态边表")

			// 收集 WHERE 源状态：status = 'x' 与 status IN (...) 两类守卫。
			sources := map[string]bool{}
			for _, m := range statusEqRe.FindAllStringSubmatch(tc.query, -1) {
				sources[m[1]] = true
			}
			for _, in := range statusInRe.FindAllStringSubmatch(tc.query, -1) {
				for _, lit := range stringLitRe.FindAllStringSubmatch(in[1], -1) {
					sources[lit[1]] = true
				}
			}
			for _, want := range tc.wantSources {
				assert.True(t, sources[want], "缺少源状态守卫 %q（实际守卫集合 %v）", want, sources)
			}

			if tc.wantFencing != "" {
				assert.Contains(t, tc.query, tc.wantFencing,
					"终态确认必须保留 id+owner+revision+processing 四条件 fencing，防止陈旧 worker 覆盖")
			}

			// 该语句出现的全部状态字面量都必须在八态闭集内，拒绝拼写漂移。
			for _, m := range statusEqRe.FindAllStringSubmatch(tc.query, -1) {
				assert.True(t, closed[m[1]], "SQL 出现闭集外状态 %q", m[1])
			}
			for _, in := range statusInRe.FindAllStringSubmatch(tc.query, -1) {
				for _, lit := range stringLitRe.FindAllStringSubmatch(in[1], -1) {
					assert.True(t, closed[lit[1]], "SQL IN 守卫出现闭集外状态 %q", lit[1])
				}
			}
			for _, m := range setStatusRe.FindAllStringSubmatch(tc.query, -1) {
				assert.True(t, closed[m[1]], "SQL SET 出现闭集外状态 %q", m[1])
			}
		})
	}
}

// TestDeliveryStatusClosedSetCoversDomainConstants 防止 domain 新增状态后
// 本测试闭集与领域常量脱节：八态必须与 domain 声明逐一对应。
func TestDeliveryStatusClosedSetCoversDomainConstants(t *testing.T) {
	domainStatuses := []domain.DeliveryStatus{
		domain.DeliveryPending,
		domain.DeliveryProcessing,
		domain.DeliverySent,
		domain.DeliveryRetryWait,
		domain.DeliveryUnknown,
		domain.DeliveryFailed,
		domain.DeliveryDead,
		domain.DeliverySuppressed,
	}
	closed := deliveryStatusClosedSet()
	require.Len(t, closed, len(domainStatuses))
	for _, status := range domainStatuses {
		assert.True(t, closed[string(status)], "domain 状态 %q 未纳入 SQL 边锁定闭集", status)
	}
}

// TestDeliverySQLNeverWritesFailedState 记录 N-01 核查事实：当前 worker SQL
// 从不写入 failed（它只是 requeue 的源状态之一，与 DDL CHECK 兼容的历史/外部
// 状态）。若未来新增 SET status='failed'，说明状态机语义变化，应连同
// state-machines 契约登记一起评审，并更新本断言。
func TestDeliverySQLNeverWritesFailedState(t *testing.T) {
	transitionQueries := []string{
		queryClaimDue, queryReclaimExpired,
		queryMarkSent, queryMarkRetry, queryMarkUnknown, queryMarkDead, queryMarkSuppressed,
		queryRequeue,
	}
	for _, query := range transitionQueries {
		for _, m := range setStatusRe.FindAllStringSubmatch(query, -1) {
			assert.NotEqual(t, "failed", m[1],
				"worker 迁移 SQL 不应写 failed；如确需引入，请先完成状态机契约登记与评审")
		}
	}
}

// TestDeliveryStaleUnknownScanIsReadOnlyEdge 锁定 unknown 租约巡检只选取
// 超时 unknown 行，不隐式改状态（unknown 的后续处置由显式用例决定）。
func TestDeliveryStaleUnknownScanIsReadOnlyEdge(t *testing.T) {
	assert.Contains(t, queryListStaleUnknown, "status = 'unknown'")
	assert.NotContains(t, queryListStaleUnknown, "SET status")
}

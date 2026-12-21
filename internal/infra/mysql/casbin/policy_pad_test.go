package casbin

import (
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/guliangiam/guliangiam/internal/platform/casbinmetrics"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func shiftedMetricValue(t *testing.T) float64 {
	t.Helper()
	metric := &dto.Metric{}
	require.NoError(t, casbinmetrics.PolicyLoadSkippedRowsTotal.
		WithLabelValues("shifted_ptype").Write(metric))
	return metric.GetCounter().GetValue()
}

// F6 写入缺陷把策略类型当成规则首列（v0 ∈ {p,g,p<n>,g<n>}）；MySQL 侧与 PG
// 同源，必须在加载期暴露计数，供 check-casbin-misaligned-policies 清理。
func TestStore_LoadPolicy_CountsShiftedPolicyType(t *testing.T) {
	store, mock, db := newMockStore(t)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT ptype, v0, v1, v2, v3, v4, v5 FROM `casbin_rules`")).
		WithArgs("enf-1").
		WillReturnRows(sqlmock.NewRows([]string{"ptype", "v0", "v1", "v2", "v3", "v4", "v5"}).
			AddRow("p", "p", "alice", "data1", "read", "", "").
			AddRow("p", "g", "bob", "data2", "write", "", "").
			AddRow("g", "g2", "admin", "built-in", "", "", "").
			AddRow("p", "alice", "", "captcha-providers", "read", "", ""))

	m := newModel(t)

	before := shiftedMetricValue(t)
	require.NoError(t, store.LoadPolicy(m))
	after := shiftedMetricValue(t)

	require.Equal(t, before+3, after)
	assert.Len(t, m["p"]["p"].Policy, 3)
	assert.Len(t, m["g"]["g"].Policy, 1)
	assert.NoError(t, mock.ExpectationsWereMet())
}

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

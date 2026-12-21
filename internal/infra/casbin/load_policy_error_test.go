package casbin

import (
	"context"
	"testing"

	casbinmodel "github.com/casbin/casbin/v3/model"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/stretchr/testify/require"
)

// 模型缺少 p 定义时 AddPolicy 会失败；LoadPolicy 必须上抛而不是静默继续，
// 否则授权会以“已加载”姿态运行在残缺模型上。
// 旧模型残留的未知 ptype（例如 g2）不再让整库 LoadPolicy 失败：单行跳过并告警，
// 否则一旦库里出现这类行，任何新加载 enforcer 的租户都会 503。
func TestLoadPolicy_SkipsUnknownGroupingType(t *testing.T) {
	db := &stubPolicyQuerier{rows: shared.NewMockRows([][]any{{
		"g2", "alice", "admin", "", "", "", nil,
	}})}

	m, err := casbinmodel.NewModelFromString(`[request_definition]
r = sub, dom, obj, act
[policy_definition]
p = sub, dom, obj, act
[policy_effect]
e = some(where (p.eft == allow))
[matchers]
m = r.sub == p.sub`)

	require.NoError(t, err)

	require.NoError(t, loadPolicy(context.Background(), db, "enforcer-1", m))
	require.Empty(t, m["p"]["p"].Policy)
}

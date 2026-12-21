package casbin

import (
	"testing"

	"github.com/casbin/casbin/v3/model"
	"github.com/stretchr/testify/require"
)

// loadCountingStore 统计适配器被加载的次数：同一行每加载一次就会执行一次
// loadPolicy，所以计数是「单行指标是否被重复计数」的直接代理。
type loadCountingStore struct {
	*recordingPolicyStore
	loads int
}

func (s *loadCountingStore) Scoped(string) PolicyStore { return s }

func (s *loadCountingStore) LoadPolicy(m model.Model) error {
	s.loads++
	return nil
}

// ReloadPolicy 在冷缓存路径上会先 NewEnforcer（其构造已加载一次策略），随后又
// 显式 LoadPolicy，导致一次 /reload 把每条策略行读两遍，shifted_ptype 这类按行
// 计数的指标因此表现为 +2（数据库工程师的受控口径是 +1）。修复后无论冷/热路径
// 都只加载一次。
func TestReloadPolicyLoadsAdapterOnce(t *testing.T) {
	store := &loadCountingStore{recordingPolicyStore: &recordingPolicyStore{}}
	mgr := NewManager(store)

	require.NoError(t, mgr.ReloadPolicy("enf-1", syncRoleTestModel))
	require.Equal(t, 1, store.loads, "冷缓存 reload 只应加载一次适配器")

	store.loads = 0
	require.NoError(t, mgr.ReloadPolicy("enf-1", syncRoleTestModel))
	require.Equal(t, 1, store.loads, "热缓存 reload 只应重新加载一次")
}

package casbin

import (
	"context"
	"errors"
	"testing"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	domainroles "github.com/guliangiam/guliangiam/internal/domain/roles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// capabilityPolicyStore 在 recordingPolicyStore 之上实现可选能力接口，
// 用于验证 Manager 的能力探测分支（支持 / 不支持）。
type capabilityPolicyStore struct {
	recordingPolicyStore
	inheritanceCalls [][2]string
	legacyRoleIDs    []string
	cleanupEnforcer  string
	cleanupRoleID    string
	cleanupRoleName  string
	replaceErr       error
	cleanupErr       error
	resolveErr       error
	groupingWrites   int
}

func (s *capabilityPolicyStore) Scoped(string) PolicyStore { return s }

func (s *capabilityPolicyStore) ReplaceRoleInheritance(_ context.Context, _ string, edges [][2]string, legacy []string) error {
	s.inheritanceCalls = edges
	s.legacyRoleIDs = legacy
	return s.replaceErr
}

func (s *capabilityPolicyStore) RemoveDeletedRoleGroupings(_ context.Context, enforcerID, roleID, roleName string) error {
	s.cleanupEnforcer = enforcerID
	s.cleanupRoleID = roleID
	s.cleanupRoleName = roleName
	return s.cleanupErr
}

func (s *capabilityPolicyStore) ReplaceUserGroupings(context.Context, string, string, []string) error {
	s.groupingWrites++
	return nil
}

func (s *capabilityPolicyStore) ResolveEnforcerUUID(context.Context, string) (string, error) {
	if s.resolveErr != nil {
		return "", s.resolveErr
	}
	return "enf-1", nil
}

func newOrgTestManager(t *testing.T, store PolicyStore) (*Manager, *casbin.Enforcer) {
	t.Helper()
	m, err := model.NewModelFromString(syncRoleTestModel)
	require.NoError(t, err)
	e, err := casbin.NewEnforcer(m, store)
	require.NoError(t, err)
	mgr := NewManager(store)
	mgr.orgEnforcers["org-1"] = e
	return mgr, e
}

// TestSyncUserRoles：空入参必须 no-op；解析失败要透传；成功写 g 行后失效全部缓存。
func TestSyncUserRoles(t *testing.T) {
	ctx := context.Background()

	t.Run("空入参 no-op", func(t *testing.T) {
		store := &capabilityPolicyStore{}
		mgr, _ := newOrgTestManager(t, store)
		mgr.cache.Set("u", "o", "a", true)
		assert.NoError(t, mgr.SyncUserRoles(ctx, "", "slug", "user", []string{"r"}))
		assert.NoError(t, mgr.SyncUserRoles(ctx, "org-1", " ", "user", []string{"r"}))
		assert.NoError(t, mgr.SyncUserRoles(ctx, "org-1", "slug", "", []string{"r"}))
		assert.Equal(t, 0, store.groupingWrites)
		_, found := mgr.cache.Get("u", "o", "a")
		assert.True(t, found, "no-op 不得清缓存")
	})

	t.Run("解析失败透传", func(t *testing.T) {
		sentinel := errors.New("resolve failed")
		store := &capabilityPolicyStore{resolveErr: sentinel}
		mgr, _ := newOrgTestManager(t, store)
		err := mgr.SyncUserRoles(ctx, "org-1", "slug", "user", []string{"r"})
		require.Error(t, err)
		assert.ErrorIs(t, err, sentinel)
	})

	t.Run("成功写入并失效缓存", func(t *testing.T) {
		store := &capabilityPolicyStore{}
		mgr, _ := newOrgTestManager(t, store)
		mgr.cache.Set("u", "o", "a", true)
		require.NoError(t, mgr.SyncUserRoles(ctx, "org-1", "slug", "user", []string{"r"}))
		assert.Equal(t, 1, store.groupingWrites)
		_, found := mgr.cache.Get("u", "o", "a")
		assert.False(t, found)
		_, ok := mgr.orgEnforcers["org-1"]
		assert.False(t, ok)
	})
}

// TestSyncRoleInheritance：能力探测失败必须返回 Unavailable，而不是静默成功。
func TestSyncRoleInheritance(t *testing.T) {
	ctx := context.Background()

	t.Run("空入参 no-op", func(t *testing.T) {
		store := &capabilityPolicyStore{}
		mgr, _ := newOrgTestManager(t, store)
		assert.NoError(t, mgr.SyncRoleInheritance(ctx, "", "slug", [][2]string{{"a", "b"}}, nil))
		assert.NoError(t, mgr.SyncRoleInheritance(ctx, "org-1", "", [][2]string{{"a", "b"}}, nil))
		assert.Nil(t, store.inheritanceCalls)
	})

	t.Run("store 不支持能力时报错", func(t *testing.T) {
		store := &recordingPolicyStore{}
		mgr, _ := newOrgTestManager(t, store)
		mgr.cache.Set("u", "o", "a", true)
		err := mgr.SyncRoleInheritance(ctx, "org-1", "slug", [][2]string{{"a", "b"}}, nil)
		require.Error(t, err)
		_, found := mgr.cache.Get("u", "o", "a")
		assert.True(t, found, "能力缺失不得清缓存")
	})

	t.Run("成功投影并失效缓存", func(t *testing.T) {
		store := &capabilityPolicyStore{}
		mgr, _ := newOrgTestManager(t, store)
		mgr.cache.Set("u", "o", "a", true)
		edges := [][2]string{{"child", "parent"}}
		require.NoError(t, mgr.SyncRoleInheritance(ctx, "org-1", "slug", edges, []string{"legacy-1"}))
		assert.Equal(t, edges, store.inheritanceCalls)
		assert.Equal(t, []string{"legacy-1"}, store.legacyRoleIDs)
		_, found := mgr.cache.Get("u", "o", "a")
		assert.False(t, found)
	})

	t.Run("store 写入失败透传", func(t *testing.T) {
		sentinel := errors.New("replace failed")
		store := &capabilityPolicyStore{replaceErr: sentinel}
		mgr, _ := newOrgTestManager(t, store)
		err := mgr.SyncRoleInheritance(ctx, "org-1", "slug", [][2]string{{"a", "b"}}, nil)
		assert.ErrorIs(t, err, sentinel)
	})
}

// TestCleanupDeletedRole：includeRoleName=false 时不得把角色名写进清理条件。
func TestCleanupDeletedRole(t *testing.T) {
	ctx := context.Background()

	var nilMgr *Manager
	assert.NoError(t, nilMgr.CleanupDeletedRole(ctx, "org-1", "role-1", "role", true))

	store := &recordingPolicyStore{}
	mgr, _ := newOrgTestManager(t, store)
	assert.Error(t, mgr.CleanupDeletedRole(ctx, "org-1", "role-1", "role", true))

	capStore := &capabilityPolicyStore{}
	mgr, _ = newOrgTestManager(t, capStore)
	mgr.cache.Set("u", "o", "a", true)
	require.NoError(t, mgr.CleanupDeletedRole(ctx, "org-1", "role-1", "role", true))
	assert.Equal(t, "enf-1", capStore.cleanupEnforcer)
	assert.Equal(t, "role-1", capStore.cleanupRoleID)
	assert.Equal(t, "role", capStore.cleanupRoleName)
	_, found := mgr.cache.Get("u", "o", "a")
	assert.False(t, found)

	require.NoError(t, mgr.CleanupDeletedRole(ctx, "org-1", "role-1", "role", false))
	assert.Equal(t, "", capStore.cleanupRoleName)

	sentinel := errors.New("cleanup failed")
	capStore = &capabilityPolicyStore{cleanupErr: sentinel}
	mgr, _ = newOrgTestManager(t, capStore)
	assert.ErrorIs(t, mgr.CleanupDeletedRole(ctx, "org-1", "role-1", "role", true), sentinel)
}

// TestGetOrgSubjectPolicies：沿 g 边做 BFS 展开，逐层去重、跳过畸形短行并限制深度。
func TestGetOrgSubjectPolicies(t *testing.T) {
	store := &recordingPolicyStore{}
	mgr, e := newOrgTestManager(t, store)

	m := e.GetModel()
	addPolicy := func(rule ...string) {
		m["p"]["p"].Policy = append(m["p"]["p"].Policy, rule)
	}
	addGrouping := func(child, parent string) {
		m["g"]["g"].Policy = append(m["g"]["g"].Policy, []string{child, parent})
	}

	addPolicy("user-1", "org-1", "profile", "read")
	addPolicy("role-a", "org-1", "users", "read")
	addPolicy("role-b", "org-1", "users", "write")
	addPolicy("role-a", "org-1", "users", "read") // 重复行必须去重
	addPolicy("stranger", "org-1", "users", "delete")
	addPolicy("short-row") // 畸形短行必须跳过
	addGrouping("user-1", "role-a")
	addGrouping("role-a", "role-b")
	addGrouping("role-b", "user-1")                                     // 环必须安全
	m["g"]["g"].Policy = append(m["g"]["g"].Policy, []string{"orphan"}) // 单列 g 行忽略

	rows, err := mgr.GetOrgSubjectPolicies("org-1", "user-1")
	require.NoError(t, err)

	got := make(map[string]bool, len(rows))
	for _, row := range rows {
		require.Len(t, row, 4, "返回行必须是 4 字段规范形态: %v", row)
		got[row[0]+"|"+row[1]+"|"+row[2]+"|"+row[3]] = true
	}
	assert.Len(t, rows, 3, "重复行必须去重，非法/外部主体必须排除: %v", rows)
	assert.True(t, got["user-1|org-1|profile|read"])
	assert.True(t, got["role-a|org-1|users|read"])
	assert.True(t, got["role-b|org-1|users|write"])
	assert.False(t, got["stranger|org-1|users|delete"])

	// 深度上限 20：链上第 20 层祖先仍可展开，第 21 层及更远必须截断。
	for i := 0; i < 25; i++ {
		addGrouping(chainNode(i), chainNode(i+1))
	}
	addPolicy(chainNode(20), "org-1", "deep", "read")
	addPolicy(chainNode(21), "org-1", "deeper", "read")
	rows, err = mgr.GetOrgSubjectPolicies("org-1", chainNode(0))
	require.NoError(t, err)
	require.Len(t, rows, 1, "深度 20 以内应命中，超出应截断: %v", rows)
	assert.Equal(t, chainNode(20), rows[0][0])

	// 未命中任何主体的策略查询返回空而不是错误。
	rows, err = mgr.GetOrgSubjectPolicies("org-1", "nobody")
	require.NoError(t, err)
	assert.Empty(t, rows)
}

func chainNode(i int) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	if i < len(digits) {
		return "n" + string(digits[i])
	}
	return "n" + string(digits[i/len(digits)]) + string(digits[i%len(digits)])
}

// TestOrgPolicyWrappers：组织级读写封装必须落到 org enforcer 并同步失效判定缓存。
func TestOrgPolicyWrappers(t *testing.T) {
	store := &recordingPolicyStore{}
	mgr, _ := newOrgTestManager(t, store)

	require.NoError(t, mgr.AddOrgPolicy("org-1", []string{"role-a", "org-1", "users", "read"}))
	require.NoError(t, mgr.AddOrgRoleForUser("org-1", "user-1", "role-a"))

	policies, err := mgr.GetOrgEnforcerPolicies("org-1")
	require.NoError(t, err)
	assert.Contains(t, policies, []string{"role-a", "org-1", "users", "read"})

	require.NoError(t, mgr.RemoveOrgFilteredPolicy("org-1", 0, "role-a"))
	require.NoError(t, mgr.RemoveOrgFilteredGroupingPolicy("org-1", 0, "user-1"))

	policies, err = mgr.GetOrgEnforcerPolicies("org-1")
	require.NoError(t, err)
	assert.Empty(t, policies)

	grouping, err := mgr.GetOrgEnforcerPolicies("org-1")
	require.NoError(t, err)
	assert.Empty(t, grouping)
}

// TestRemoveRole：角色删除要同时清掉 child 与 parent 两种方向的 g 行。
func TestRemoveRole(t *testing.T) {
	store := &recordingPolicyStore{}
	mgr, e := newOrgTestManager(t, store)
	_, err := e.AddGroupingPolicy("user-1", "role-1")
	require.NoError(t, err)
	_, err = e.AddGroupingPolicy("role-1", "parent-1")
	require.NoError(t, err)

	var nilMgr *Manager
	assert.NoError(t, nilMgr.RemoveRole(context.Background(), "org-1", "role-1"))

	require.NoError(t, mgr.RemoveRole(context.Background(), "org-1", "role-1"))
	grouping, err := e.GetGroupingPolicy()
	require.NoError(t, err)
	assert.Empty(t, grouping)
}

// TestInvalidateVariants：按 enforcer / 组织 / 全量失效，且不误删其他模型变体。
func TestInvalidateVariants(t *testing.T) {
	store := &recordingPolicyStore{}
	mgr := NewManager(store)
	mgr.enforcers[enforcerCacheKey("enf-1", "model-a")] = &casbin.Enforcer{}
	mgr.enforcers[enforcerCacheKey("enf-1", "model-b")] = &casbin.Enforcer{}
	mgr.enforcers[enforcerCacheKey("enf-2", "model-a")] = &casbin.Enforcer{}
	mgr.orgEnforcers["org-1"] = &casbin.Enforcer{}

	mgr.Invalidate("enf-1")
	assert.Len(t, mgr.enforcers, 1)
	mgr.InvalidateOrg("org-1")
	assert.Empty(t, mgr.orgEnforcers)

	mgr.InvalidateAll()
	assert.Empty(t, mgr.enforcers)
}

// TestResolveEnforcerUUID_Unavailable：未配置 adapter 时解析必须报错而不是返回空 ID。
func TestResolveEnforcerUUID_Unavailable(t *testing.T) {
	var nilMgr *Manager
	_, err := nilMgr.ResolveEnforcerUUID(context.Background(), "org-1")
	assert.Error(t, err)

	mgr := NewManager(nil)
	_, err = mgr.ResolveEnforcerUUID(context.Background(), "org-1")
	assert.Error(t, err)
}

// TestGetOrCreateEnforcer_InvalidModel：模型文本解析失败必须返回错误，不能缓存半成品。
func TestGetOrCreateEnforcer_InvalidModel(t *testing.T) {
	mgr := NewManager(&recordingPolicyStore{})
	_, err := mgr.GetOrCreateEnforcer("enf-1", "not a casbin model")
	assert.Error(t, err)
	assert.Empty(t, mgr.enforcers)
}

// TestPolicyMutationInvalidatesCache：p 规则的增删改与重载都必须清空判定缓存。
func TestPolicyMutationInvalidatesCache(t *testing.T) {
	store := &recordingPolicyStore{}
	mgr := NewManager(store)

	require.NoError(t, mgr.AddPolicy("enf-1", syncRoleTestModel, "p", []string{"role-a", "org-1", "users", "read"}))
	mgr.cache.Set("s", "o", "a", true)
	require.NoError(t, mgr.RemovePolicy("enf-1", syncRoleTestModel, "p", []string{"role-a", "org-1", "users", "read"}))
	_, found := mgr.cache.Get("s", "o", "a")
	assert.False(t, found)

	mgr.cache.Set("s", "o", "a", true)
	require.NoError(t, mgr.ReloadPolicy("enf-1", syncRoleTestModel))
	_, found = mgr.cache.Get("s", "o", "a")
	assert.False(t, found)

	// ptype 以 g 开头时写分组策略，不能落到 p 段（F6 回归）。
	require.NoError(t, mgr.AddPolicy("enf-1", syncRoleTestModel, "g", []string{"user-1", "role-a"}))
	e, err := mgr.GetOrCreateEnforcer("enf-1", syncRoleTestModel)
	require.NoError(t, err)
	grouping, err := e.GetGroupingPolicy()
	require.NoError(t, err)
	assert.Contains(t, grouping, []string{"user-1", "role-a"})
	policies, err := e.GetPolicy()
	require.NoError(t, err)
	for _, p := range policies {
		assert.NotEqual(t, "g", p[0], "g 规则不得写成 p 行")
	}
}

// TestEnforce_ErrorPaths：模型/存储错误必须返回 error 并保持 deny。
func TestEnforce_ErrorPaths(t *testing.T) {
	mgr := NewManager(&recordingPolicyStore{})
	ctx := context.Background()

	allowed, err := mgr.Enforce(ctx, "enf-1", "not a model", "user-1", "obj", "read")
	assert.False(t, allowed)
	assert.Error(t, err)

	results, err := mgr.BatchEnforce(ctx, "enf-1", "not a model", [][]interface{}{{"user-1", "obj", "read"}})
	assert.Nil(t, results)
	assert.Error(t, err)

	// JIT 只在显式 privileged 路径触发；普通 Enforce 不传 lifecycleID。
	allowed, err = mgr.Enforce(ctx, "enf-1", syncRoleTestModel, "user-1", "org-1", "obj", "read")
	assert.NoError(t, err)
	assert.False(t, allowed)

	allowed, err = mgr.EnforcePrivileged(ctx, "enf-1", syncRoleTestModel, "lifecycle-1", "user-1", "org-1", "obj", "read")
	assert.NoError(t, err)
	assert.False(t, allowed, "空策略下 JIT 未命中必须 deny")
}

// TestAddRoleForUser_InvalidatesCache：g 规则写入成功后缓存必须失效。
func TestAddRoleForUser_InvalidatesCache(t *testing.T) {
	mgr := NewManager(&recordingPolicyStore{})
	mgr.cache.Set("u", "o", "a", true)
	require.NoError(t, mgr.AddRoleForUser("enf-1", syncRoleTestModel, "user-1", "role-a"))
	_, found := mgr.cache.Get("u", "o", "a")
	assert.False(t, found)

	// 重复写入不产生新规则，也不得误清缓存（added=false）。
	mgr.cache.Set("u", "o", "a", true)
	require.NoError(t, mgr.AddRoleForUser("enf-1", syncRoleTestModel, "user-1", "role-a"))
	_, found = mgr.cache.Get("u", "o", "a")
	assert.True(t, found)
}

var _ domainroles.PolicyManager = (*Manager)(nil)

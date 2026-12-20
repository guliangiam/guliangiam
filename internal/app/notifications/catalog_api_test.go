package notifications

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 事件目录接口必须与注册表投影一致：有序渠道、必达与模板键都来自
// catalog_generated.go，不存在第二份数据。
func TestListEventCatalogProjectsRegistry(t *testing.T) {
	entries := Service{}.ListEventCatalog()
	require.NotEmpty(t, entries)

	byKey := make(map[string]*EventCatalogEntryDTO, len(entries))
	for _, entry := range entries {
		byKey[entry.EventKey] = entry
		assert.NotEmpty(t, entry.Category, "分类不能为空: %s", entry.EventKey)
		assert.NotEmpty(t, entry.DefaultChannels, "默认渠道不能为空: %s", entry.EventKey)
		assert.Contains(t, entry.DefaultChannels, "inapp",
			"站内信必须出现在渠道计划中: %s", entry.EventKey)
		assert.NotEmpty(t, entry.TemplateKey)
	}

	required, ok := byKey["user.password.reset"]
	require.True(t, ok, "注册表必须包含 user.password.reset")
	assert.True(t, required.Mandatory, "密码重置是必达类别")
	assert.True(t, required.FallbackEligible, "密码重置允许跨渠道降级")
}

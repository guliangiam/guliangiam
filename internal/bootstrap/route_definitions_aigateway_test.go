package bootstrap

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// AI 网关管理面路由声明在 api/v1/aigateway.Routes()，必须并入
// allRouteDefinitions，否则启动期权限契约校验（AC-PERM-003/004）
// 与公开路由白名单校验对该模块整体失明。
func TestAllRouteDefinitionsCoverAIGateway(t *testing.T) {
	var aiRoutes int
	for _, def := range allRouteDefinitions() {
		if strings.HasPrefix(def.Pattern, "/api/v1/ai/") {
			aiRoutes++
		}
	}
	require.NotZero(t, aiRoutes,
		"api/v1/aigateway Routes() must be aggregated into allRouteDefinitions")
}

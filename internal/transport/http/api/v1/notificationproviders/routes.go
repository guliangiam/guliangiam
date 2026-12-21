package notificationproviders

import "github.com/guliangiam/guliangiam/internal/transport/http/route"

// Routes 声明该模块的管理面路由。
// DES-016 权限键收敛：路由声明切至统一键 provider-configs；
// 旧键 notification-providers / captcha-providers / face-id-providers 保留
// 为兼容窗口别名，由 PEP 按 kind_scope 回退（不改路由 OpenAPI 的 deprecated）。
func Routes() []route.Definition {
	return []route.Definition{
		{
			Method:      "GET",
			Pattern:     "/api/v1/notification-providers",
			OperationID: "ListNotificationProviders",
			Summary:     "List notification providers",
			Permission:  "provider-configs:read",
			Surface:     route.SurfaceManagement,
		},
		{
			Method:      "POST",
			Pattern:     "/api/v1/notification-providers",
			OperationID: "CreateNotificationProvider",
			Summary:     "Create notification provider",
			Permission:  "provider-configs:write",
			Surface:     route.SurfaceManagement,

			SuccessStatus: 201,
		},
		{
			Method:      "GET",
			Pattern:     "/api/v1/notification-providers/{id}",
			OperationID: "GetNotificationProvider",
			Summary:     "Get notification provider detail",
			Permission:  "provider-configs:read",
			Surface:     route.SurfaceManagement,
		},
		{
			Method:      "PATCH",
			Pattern:     "/api/v1/notification-providers/{id}",
			OperationID: "PatchNotificationProvider",
			Summary:     "Patch notification provider",
			Permission:  "provider-configs:write",
			Surface:     route.SurfaceManagement,
		},
		{
			Method:      "DELETE",
			Pattern:     "/api/v1/notification-providers/{id}",
			OperationID: "DeleteNotificationProvider",
			Summary:     "Delete notification provider",
			// PEP 按 HTTP 方法派生 delete 动作（APIAuthorizationMiddleware），
			// 与 permissions.yaml 登记的 delete 动作及内置 operator 策略对齐；
			// 仅持 :write 的 editor 角色运行期本就被拒（L6 证据：UI-016）。
			Permission: "provider-configs:delete",
			Surface:    route.SurfaceManagement,
		},
	}
}

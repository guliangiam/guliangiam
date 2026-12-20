package notifications

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
)

// 投递台账列表单独成文件：OpenAPI 生成器按“包含该路由字面量的 Go 文件”
// 汇总查询参数（scripts/gen_openapi.py: query_param_index），把台账专用的
// createdFrom/createdTo 留在 chi.go 会污染同文件内所有通知路由的文档。
func registerLedgerRoutes(router chi.Router, handler Handler) {
	router.Get("/api/v1/notifications", func(w http.ResponseWriter, r *http.Request) {
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request := ListNotificationsRequest{
			Page:           route.QueryInt(r, "page", 1),
			PageSize:       route.QueryInt(r, "pageSize", route.DefaultPageSize),
			OrganizationID: organizationID,
			Status:         r.URL.Query().Get("status"),
			Channel:        r.URL.Query().Get("channel"),
			EventType:      r.URL.Query().Get("eventType"),
			UserID:         r.URL.Query().Get("userId"),
		}
		request.CreatedFrom, err = parseRFC3339Timestamp(route.QueryOptionalString(r, "createdFrom"), "createdFrom")
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request.CreatedTo, err = parseRFC3339Timestamp(route.QueryOptionalString(r, "createdTo"), "createdTo")
		if err != nil {
			route.WriteError(w, r, err)
			return
		}

		response, err := handler.List(r.Context(), request, actorFrom(r))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}

		route.WriteJSON(w, http.StatusOK, response)
	})
}

// parseRFC3339Timestamp 解析时间范围查询参数。nil 表示该侧不限，
// 非空但不是 RFC3339 时返回 400：静默忽略非法时间会让前端以为筛选生效。
func parseRFC3339Timestamp(raw *string, name string) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*raw))
	if err != nil {
		return nil, apperrors.NewInvalidArgumentf("%s must be an RFC3339 timestamp", name)
	}
	return &parsed, nil
}

package privacy

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/guliangiam/guliangiam/internal/transport/http/presenter"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
)

// registerDsarRootRoutes 注册 /api/v1/privacy/dsar 根集合的 GET（分页+筛选）
// 与 POST（创建）。
//
// 这两个端点从 chi.go 拆到独立文件：scripts/gen_openapi.py 的 query 参数索引
// 以“文件包含 pattern 字面量”为归属单位，chi.go 同时承载 consents/overdue 等
// 读取不同 query 集合的端点，留在同一文件会让 DSAR 列表的 OpenAPI 契约混入
// 它并不读取的 purpose/subjectId/limit 等参数。
func registerDsarRootRoutes(router chi.Router, handler Handler) {
	router.Get("/api/v1/privacy/dsar", func(w http.ResponseWriter, r *http.Request) {
		page, pageSize, offset := pageFrom(r)
		query := DsarListQuery{
			// 访问器保持 r.URL.Query().Get 直接链式形式，供 OpenAPI 生成器静态提取。
			State:       r.URL.Query().Get("state"),
			RequestType: r.URL.Query().Get("requestType"),
			SubjectType: r.URL.Query().Get("subjectType"),
			Keyword:     r.URL.Query().Get("keyword"),
			SortField:   r.URL.Query().Get("sortField"),
			SortOrder:   r.URL.Query().Get("sortOrder"),
			Limit:       pageSize,
			Offset:      offset,
		}
		responses, total, err := handler.List(r.Context(), orgFrom(r), query)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		// envelope 回显页码/页大小（page/pageSize），不能把仓储用的
		// (limit, offset) 位置透传给 NewListResponse——其签名是
		// (items, page, pageSize, total)，错位会导致 page.page=limit、
		// page.pageSize=offset。
		route.WriteJSON(w, http.StatusOK, presenter.NewListResponse(responses, page, pageSize, total))
	})

	router.Post("/api/v1/privacy/dsar", func(w http.ResponseWriter, r *http.Request) {
		var request CreateDsarRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		response, err := handler.Create(r.Context(), orgFrom(r), actorFrom(r), request)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusCreated, response)
	})
}

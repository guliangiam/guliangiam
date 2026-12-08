package system

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/guliangiam/guliangiam/internal/app/system"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RegisterManagementChiRoutes registers the console system-information API on
// the protected management face. The five runtime data endpoints require
// system:read; health/live remain process-level liveness probes covered by the
// exact anonymous PEP rules. No scrape token is accepted for these routes.
func RegisterManagementChiRoutes(router chi.Router, pool *pgxpool.Pool) {
	handler := NewHandlerWithPool(pool)

	// legacy liveness（保留给老运维脚本）：无外部依赖，与 /healthz 同级别。
	router.Get("/api/v1/system/health", func(w http.ResponseWriter, r *http.Request) {
		result := handler.GetLive(r.Context())
		status := http.StatusOK
		if result.Status != "ok" {
			status = http.StatusServiceUnavailable
		}
		route.WriteJSON(w, status, result)
	})

	// liveness probe：纯进程级，不增加敏感运行时数据。
	router.Get("/api/v1/system/live", func(w http.ResponseWriter, r *http.Request) {
		result := handler.GetLive(r.Context())
		route.WriteJSON(w, http.StatusOK, result)
	})

	// readiness probe（需要 DB 可达才 ready）。
	router.Get("/api/v1/system/ready", func(w http.ResponseWriter, r *http.Request) {
		result := handler.GetReady(r.Context())
		status := http.StatusOK
		if result.Status != "ok" {
			status = http.StatusServiceUnavailable
		}
		route.WriteJSON(w, status, result)
	})

	router.Get("/api/v1/system/info", func(w http.ResponseWriter, r *http.Request) {
		result := handler.GetInfo(r.Context())
		route.WriteJSON(w, http.StatusOK, result)
	})

	router.Get("/api/v1/system/version", func(w http.ResponseWriter, r *http.Request) {
		result := handler.GetVersion(r.Context())
		route.WriteJSON(w, http.StatusOK, result)
	})

	// JSON metrics endpoint for API consumers.
	router.Get("/api/v1/system/metrics", func(w http.ResponseWriter, r *http.Request) {
		result := handler.GetMetrics(r.Context())
		route.WriteJSON(w, http.StatusOK, result)
	})

	router.Get("/api/v1/system/prometheus-info", func(w http.ResponseWriter, r *http.Request) {
		result := handler.GetPrometheusInfo(r.Context())
		route.WriteJSON(w, http.StatusOK, result)
	})
}

// RegisterOpsChiRoutes registers the remaining legacy system route on the
// metrics-token ops group. /metrics, /readyz and pprof are wired separately by
// bootstrap. The CLI download deliberately stays on the ops face.
func RegisterOpsChiRoutes(router chi.Router) {
	cliHandler := NewCLIHandler(system.NewCLIService())
	router.Get("/api/v1/system/cli/{language}", cliHandler.DownloadCLI)
}

// RegisterChiRoutes keeps the package-level test/embedding helper for callers
// that intentionally mount both groups on one router. Bootstrap must use the
// split functions so the five management endpoints never inherit ops auth.
func RegisterChiRoutes(router chi.Router, pool *pgxpool.Pool) {
	RegisterManagementChiRoutes(router, pool)
	RegisterOpsChiRoutes(router)
}

package notifications

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	appnotifications "github.com/guliangiam/guliangiam/internal/app/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/requestmeta"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/guliangiam/guliangiam/internal/transport/http/presenter"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
)

func RegisterChiRoutes(router chi.Router, handler Handler) {
	registerLedgerRoutes(router, handler)

	router.Get("/api/v1/notifications/legacy", func(w http.ResponseWriter, r *http.Request) {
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
		}

		response, err := handler.ListLegacy(r.Context(), request)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}

		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Get("/api/v1/notification-events", func(w http.ResponseWriter, r *http.Request) {
		if _, err := trustedOrgID(r, r.URL.Query().Get("organizationId")); err != nil {
			route.WriteError(w, r, err)
			return
		}
		response, err := handler.ListEventCatalog(r.Context())
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Get("/api/v1/me/notification-events", func(w http.ResponseWriter, r *http.Request) {
		if _, _, err := sessionScope(r); err != nil {
			route.WriteError(w, r, err)
			return
		}
		response, err := handler.ListEventCatalog(r.Context())
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Post("/api/v1/notifications", func(w http.ResponseWriter, r *http.Request) {
		var request CreateNotificationRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		organizationID, err := trustedOrgID(r, request.OrganizationID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request.OrganizationID = organizationID

		response, err := handler.Create(r.Context(), request, actorFrom(r))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}

		route.WriteJSON(w, http.StatusCreated, response)
	})

	router.Post("/api/v1/notifications/broadcast", func(w http.ResponseWriter, r *http.Request) {
		var request BroadcastNotificationRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		organizationID, err := trustedOrgID(r, request.OrganizationID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request.OrganizationID = organizationID

		response, err := handler.Broadcast(r.Context(), request)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusCreated, response)
	})

	router.Get("/api/v1/notifications/{id}/attempts", func(w http.ResponseWriter, r *http.Request) {
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		response, err := handler.ListAttempts(r.Context(), organizationID, chi.URLParam(r, "id"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Post("/api/v1/notifications/{id}/retry", func(w http.ResponseWriter, r *http.Request) {
		var request RetryDeliveryRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		response, err := handler.RetryDelivery(r.Context(), organizationID, chi.URLParam(r, "id"), request, actorFrom(r))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Post("/api/v1/notifications/test-send", func(w http.ResponseWriter, r *http.Request) {
		var request TestSendRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		organizationID, err := trustedOrgID(r, request.OrganizationID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request.OrganizationID = organizationID
		response, err := handler.TestSend(r.Context(), request, actorFrom(r))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusAccepted, response)
	})

	router.Post("/api/v1/notifications/{id}/mark-read", func(w http.ResponseWriter, r *http.Request) {
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		if err := handler.MarkRead(r.Context(), organizationID, chi.URLParam(r, "id")); err != nil {
			route.WriteError(w, r, err)
			return
		}

		route.WriteJSON(w, http.StatusOK, presenter.NewActionResponse("ok", "operation succeeded"))
	})

	router.Post("/api/v1/notifications/mark-all-read", func(w http.ResponseWriter, r *http.Request) {
		var request MarkAllReadRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		organizationID, err := trustedOrgID(r, request.OrganizationID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}

		if err := handler.MarkAllRead(r.Context(), organizationID); err != nil {
			route.WriteError(w, r, err)
			return
		}

		route.WriteJSON(w, http.StatusOK, presenter.NewActionResponse("ok", "operation succeeded"))
	})

	registerTemplateRoutes(router, handler)
	registerPolicyRoutes(router, handler)
	registerSubscriptionRoutes(router, handler)
}

// parseRFC3339Timestamp 已随台账路由迁移到 ledger.go。

func registerTemplateRoutes(router chi.Router, handler Handler) {
	router.Get("/api/v1/notification-templates", func(w http.ResponseWriter, r *http.Request) {
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		response, err := handler.ListTemplates(r.Context(), ListTemplatesRequest{
			Page:           route.QueryInt(r, "page", 1),
			PageSize:       route.QueryInt(r, "pageSize", route.DefaultPageSize),
			OrganizationID: organizationID,
			EventType:      r.URL.Query().Get("eventType"),
			Channel:        r.URL.Query().Get("channel"),
			Locale:         r.URL.Query().Get("locale"),
			Status:         r.URL.Query().Get("status"),
		})
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Post("/api/v1/notification-templates", func(w http.ResponseWriter, r *http.Request) {
		var request CreateTemplateRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		organizationID, err := trustedOrgID(r, request.OrganizationID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request.OrganizationID = organizationID
		response, err := handler.CreateTemplate(r.Context(), request, actorFrom(r))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusCreated, response)
	})

	router.Get("/api/v1/notification-templates/{id}", func(w http.ResponseWriter, r *http.Request) {
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		response, err := handler.GetTemplate(r.Context(), organizationID, chi.URLParam(r, "id"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Patch("/api/v1/notification-templates/{id}/versions/{versionId}", func(w http.ResponseWriter, r *http.Request) {
		var request UpdateTemplateDraftRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		if err := handler.UpdateTemplateDraft(r.Context(), organizationID, chi.URLParam(r, "id"), chi.URLParam(r, "versionId"), request, actorFrom(r)); err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, presenter.NewActionResponse("ok", "draft updated"))
	})

	for _, action := range []string{"submit", "publish", "retire"} {
		action := action
		router.Post("/api/v1/notification-templates/{id}/versions/{versionId}/"+action, func(w http.ResponseWriter, r *http.Request) {
			var request PublishTemplateRequest
			// retire 允许空 body；提交/发布同样接受空 body（审校人可选）。
			if r.ContentLength > 0 {
				if err := route.DecodeJSON(r, &request); err != nil {
					route.WriteError(w, r, err)
					return
				}
			}
			organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
			if err != nil {
				route.WriteError(w, r, err)
				return
			}
			if err := handler.TransitionTemplate(r.Context(), action, organizationID, chi.URLParam(r, "id"), chi.URLParam(r, "versionId"), request, actorFrom(r)); err != nil {
				route.WriteError(w, r, err)
				return
			}
			route.WriteJSON(w, http.StatusOK, presenter.NewActionResponse("ok", action+" completed"))
		})
	}

	router.Post("/api/v1/notification-templates/preview", func(w http.ResponseWriter, r *http.Request) {
		var request PreviewTemplateRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		organizationID, err := trustedOrgID(r, request.OrganizationID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request.OrganizationID = organizationID
		response, err := handler.PreviewTemplate(r.Context(), request)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})
}

func registerPolicyRoutes(router chi.Router, handler Handler) {
	router.Get("/api/v1/notification-channel-policies", func(w http.ResponseWriter, r *http.Request) {
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		response, err := handler.ListPolicies(r.Context(), organizationID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Put("/api/v1/notification-channel-policies/{eventKey}", func(w http.ResponseWriter, r *http.Request) {
		var request UpsertPolicyRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		response, err := handler.UpsertPolicy(r.Context(), organizationID, chi.URLParam(r, "eventKey"), request, actorFrom(r))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Delete("/api/v1/notification-channel-policies/{eventKey}", func(w http.ResponseWriter, r *http.Request) {
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		if err := handler.DeletePolicy(r.Context(), organizationID, chi.URLParam(r, "eventKey"), actorFrom(r)); err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, presenter.NewActionResponse("ok", "policy removed"))
	})
}

func registerSubscriptionRoutes(router chi.Router, handler Handler) {
	router.Get("/api/v1/me/notification-subscriptions", func(w http.ResponseWriter, r *http.Request) {
		organizationID, userID, err := sessionScope(r)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		response, err := handler.ListSubscriptions(r.Context(), organizationID, userID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Put("/api/v1/me/notification-subscriptions", func(w http.ResponseWriter, r *http.Request) {
		var request UpdateSubscriptionsRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		organizationID, userID, err := sessionScope(r)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		if err := handler.UpdateSubscriptions(r.Context(), organizationID, userID, request, actorFrom(r)); err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, presenter.NewActionResponse("ok", "subscriptions updated"))
	})
}

// sessionScope 只信任会话主体：租户来自 TrustedOrganizationID，用户来自会话。
func sessionScope(r *http.Request) (string, string, error) {
	session, ok := authtransport.SessionContextFromContext(r.Context())
	if !ok || strings.TrimSpace(session.UserID) == "" {
		return "", "", apperrors.NewUnauthorized("authentication required")
	}
	organizationID := authtransport.TrustedOrganizationID(r, r.URL.Query().Get("organizationId"))
	if strings.TrimSpace(organizationID) == "" {
		return "", "", apperrors.NewInvalidArgument("organizationId is required")
	}
	return organizationID, session.UserID, nil
}

// actorFrom 组装审计来源证据（actor/ip/ua/requestID/traceID）。
func actorFrom(r *http.Request) appnotifications.Actor {
	meta := requestmeta.From(r.Context())
	actorID := ""
	if session, ok := authtransport.SessionContextFromContext(r.Context()); ok {
		actorID = strings.TrimSpace(session.UserID)
	}
	return appnotifications.Actor{
		ID:        actorID,
		IP:        meta.IP,
		UserAgent: meta.UserAgent,
		Surface:   string(meta.Surface),
		RequestID: meta.RequestID,
		TraceID:   meta.TraceID,
	}
}

// trustedOrgID resolves the tenant a request may act on. A caller-supplied
// organizationId is honoured only for platform administrators; otherwise the
// authenticated tenant scope wins. An empty result is a client error: on
// dialects without RLS an empty organization_id degrades to "all tenants".
func trustedOrgID(r *http.Request, requested string) (string, error) {
	orgID := authtransport.TrustedOrganizationID(r, requested)
	if orgID == "" {
		return "", apperrors.NewInvalidArgument("organizationId is required")
	}
	return orgID, nil
}

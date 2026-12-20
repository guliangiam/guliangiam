package messages

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	appmessages "github.com/guliangiam/guliangiam/internal/app/messages"
	appnotifications "github.com/guliangiam/guliangiam/internal/app/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/requestmeta"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/guliangiam/guliangiam/internal/transport/http/presenter"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
)

func RegisterChiRoutes(router chi.Router, handler Handler) {
	router.Post("/api/v1/messages/email", func(w http.ResponseWriter, r *http.Request) {
		var request SendEmailRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		orgID, err := trustedOrgID(r, request.OrganizationID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request.OrganizationID = orgID

		if err := handler.SendEmail(r.Context(), request, actorFrom(r)); err != nil {
			route.WriteError(w, r, err)
			return
		}

		route.WriteJSON(w, http.StatusOK, presenter.NewActionResponse("ok", "email sent"))
	})

	router.Post("/api/v1/messages/sms", func(w http.ResponseWriter, r *http.Request) {
		var request SendSmsRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		orgID, err := trustedOrgID(r, request.OrganizationID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request.OrganizationID = orgID

		if err := handler.SendSms(r.Context(), request, actorFrom(r)); err != nil {
			route.WriteError(w, r, err)
			return
		}

		route.WriteJSON(w, http.StatusOK, presenter.NewActionResponse("ok", "sms sent"))
	})

	router.Post("/api/v1/messages/notification", func(w http.ResponseWriter, r *http.Request) {
		var request SendNotificationRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}

		// The body organizationId is a compatibility echo only. The authenticated
		// tenant scope decides where the notification is delivered, so a forged
		// value cannot move the send into another tenant. The single exception is
		// an explicit cross-tenant target from a platform administrator, which
		// TenantFilterMiddleware escalated to super_admin and
		// TrustedOrganizationID honours by design.
		orgID, err := trustedOrgID(r, request.OrganizationID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request.OrganizationID = orgID

		if err := handler.SendNotification(r.Context(), request, actorFrom(r)); err != nil {
			route.WriteError(w, r, err)
			return
		}

		route.WriteJSON(w, http.StatusOK, presenter.NewActionResponse("ok", "notification sent"))
	})
}

// trustedOrgID 强制解析可信租户：请求体里的 organizationId 只是兼容回显。
func trustedOrgID(r *http.Request, requested string) (string, error) {
	orgID := authtransport.TrustedOrganizationID(r, requested)
	if strings.TrimSpace(orgID) == "" {
		return "", apperrors.NewInvalidArgument("organizationId is required")
	}
	return orgID, nil
}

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

// NewHandler creates a new messages handler.
func NewHandler(svc appmessages.Service) Handler {
	return Handler{Service: svc}
}

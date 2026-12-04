package auth

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
)

func registerSsoRoutes(router chi.Router, handler Handler) {
	// SSO Logout (front-channel)
	ssoLogoutHandler := func(w http.ResponseWriter, r *http.Request) {
		sessionID, resolveErr := ResolveCurrentSessionID(r, handler)
		if resolveErr != nil {
			route.WriteError(w, r, resolveErr)
			return
		}

		result, err := handler.SsoLogout(r.Context(), sessionID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}

		ClearSessionCookie(w)
		route.WriteJSON(w, http.StatusOK, result)
	}
	router.Get("/sso-logout", ssoLogoutHandler)
	router.Post("/sso-logout", ssoLogoutHandler)
}

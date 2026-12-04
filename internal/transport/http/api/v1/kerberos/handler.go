package kerberos

import (
	"context"

	appauth "github.com/guliangiam/guliangiam/internal/app/auth"
)

// KerberosLoginCompleter is the transport seam for SPNEGO login. Nil means the
// real AuthService is used; tests inject a fake without a full UoW.
type KerberosLoginCompleter interface {
	KerberosLogin(ctx context.Context, command appauth.KerberosLoginCommand) (*appauth.KerberosLoginResult, error)
}

// Handler handles Kerberos authentication HTTP requests.
type Handler struct {
	AuthService *appauth.Service
	// LoginCompleter overrides AuthService.KerberosLogin when set.
	LoginCompleter KerberosLoginCompleter
}

func (h Handler) completeLogin(ctx context.Context, command appauth.KerberosLoginCommand) (*appauth.KerberosLoginResult, error) {
	if h.LoginCompleter != nil {
		return h.LoginCompleter.KerberosLogin(ctx, command)
	}
	return h.AuthService.KerberosLogin(ctx, command)
}

package admin

import (
	"context"
	"errors"
	"net/http"

	"github.com/a-h/templ"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/oidc"
	"github.com/guttenbergovitz/umlaut/internal/webauth"
)

// SSO is the external sign-in provider (ADR 0047). Without it the SSO routes answer 404 and the sign-in
// page shows no SSO button.
type SSO interface {
	Begin(ctx context.Context) (string, error)
	Complete(ctx context.Context, state, code string) (oidc.Identity, error)
	Policy() identity.SSOPolicy
}

// SSOAccounts links external identities to accounts and opens their sessions.
type SSOAccounts interface {
	SignInSSO(ctx context.Context, p identity.SSOPolicy, issuer, subject, email string, verified bool) (identity.Started, error)
}

// WithSSO turns on /admin/sso/start and /admin/sso/callback and the SSO button on the sign-in page.
func WithSSO(p SSO) Option {
	return func(h *handler) { h.sso = p }
}

// loginPage renders the sign-in page, showing the SSO button only when SSO is configured.
func (h *handler) loginPage(v loginView) templ.Component {
	v.SSO = h.sso != nil
	v.Reset = h.mailer != nil
	return loginPage(v)
}

// ssoStart sends the editor to the provider's sign-in page.
func (h *handler) ssoStart(w http.ResponseWriter, r *http.Request) {
	if h.sso == nil {
		http.NotFound(w, r)
		return
	}
	to, err := h.sso.Begin(r.Context())
	if err != nil {
		render(w, r, http.StatusServiceUnavailable, h.loginPage(loginView{Error: "Single sign-on is unavailable right now. Sign in with your password."}))
		return
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// ssoCallback finishes the provider's sign-in. State, nonce and the ID token are checked by the provider;
// the account rules are in identity.SignInSSO. A refusal is audited without the address or the token.
func (h *handler) ssoCallback(w http.ResponseWriter, r *http.Request) {
	if h.sso == nil {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	if q.Get("error") != "" {
		h.ssoRefused(w, r, "provider-error")
		return
	}
	id, err := h.sso.Complete(r.Context(), q.Get("state"), q.Get("code"))
	if err != nil {
		reason := "invalid-token"
		if errors.Is(err, oidc.ErrInvalidState) {
			reason = "invalid-state"
		}
		h.ssoRefused(w, r, reason)
		return
	}
	started, err := h.accounts.SignInSSO(r.Context(), h.sso.Policy(), id.Issuer, id.Subject, id.Email, id.EmailVerified)
	if errors.Is(err, identity.ErrNotLinked) {
		h.ssoRefused(w, r, "not-linked")
		return
	}
	if err != nil {
		http.Error(w, "could not start a session", http.StatusInternalServerError)
		return
	}
	webauth.SetSessionCookie(w, r, started.Token, h.trusted...)
	http.Redirect(w, r, "/admin/", http.StatusSeeOther)
}

func (h *handler) ssoRefused(w http.ResponseWriter, r *http.Request, reason string) {
	_ = h.accounts.Record(r.Context(), identity.AuditEvent{Actor: "anonymous", Action: "sso.refused", Target: "sso", Detail: reason})
	render(w, r, http.StatusUnauthorized, h.loginPage(loginView{Error: "Single sign-on did not work for this account. Ask an administrator to link it."}))
}

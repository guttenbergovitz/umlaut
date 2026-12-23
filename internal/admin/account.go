package admin

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/webauth"
)

// accountView is the account page: the password form and the caller's own tokens.
type accountView struct {
	CSRF  string
	Alert string
	// SecondFactor is "off", "pending" or "on".
	SecondFactor string
	// Secret is the second factor's key, set only in the response to a set-up request.
	Secret string
	// RecoveryCodes are set only in the response to a confirmation.
	RecoveryCodes []string
	// NewToken is set only in the response to an issue request. It is never stored or shown again.
	NewToken string
	Rows     []tokenRow
}

// accountPage shows the caller's own password form and tokens. Any signed-in user may open it.
func (h *handler) accountPage(w http.ResponseWriter, r *http.Request) {
	h.renderAccount(w, r, http.StatusOK, "")
}

// changePassword sets the caller's own password. It ends every session, the caller's included, so
// the browser is sent to sign in again with the new password.
func (h *handler) changePassword(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	err := h.accounts.ChangeOwnPassword(r.Context(), s.user, r.PostForm.Get("current"), r.PostForm.Get("new"))
	switch {
	case err == nil:
		webauth.ClearSessionCookie(w)
		http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
	case errors.Is(err, identity.ErrInvalidCredentials):
		h.renderAccount(w, r, http.StatusUnprocessableEntity, "Your current password is not correct.")
	case errors.Is(err, identity.ErrWeakPassword):
		h.renderAccount(w, r, http.StatusUnprocessableEntity, "The new password is too short.")
	case errors.Is(err, identity.ErrUnauthenticated), errors.Is(err, identity.ErrForbidden):
		h.fail(w, r, "", errNotAllowed)
	default:
		h.fail(w, r, "", fmt.Errorf("change own password: %w", err))
	}
}

// issueOwnToken issues a token for the caller and shows its value once, in this response only. The
// response is not cacheable, and a later visit to the page shows the token's ID but not its value.
func (h *handler) issueOwnToken(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	plain, err := h.accounts.IssueOwnToken(r.Context(), s.user)
	switch {
	case err == nil:
		w.Header().Set("Cache-Control", "no-store")
		h.renderAccountWith(w, r, http.StatusOK, "", plain)
	case errors.Is(err, identity.ErrUnauthenticated), errors.Is(err, identity.ErrForbidden):
		h.fail(w, r, "", errNotAllowed)
	default:
		h.fail(w, r, "", fmt.Errorf("issue own token: %w", err))
	}
}

// revokeOwnToken ends one of the caller's tokens. Another account's token is not found.
func (h *handler) revokeOwnToken(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	err := h.accounts.RevokeOwnTokenByID(r.Context(), s.user, r.PathValue("id"))
	switch {
	case err == nil:
		http.Redirect(w, r, "/admin/account", http.StatusSeeOther)
	case errors.Is(err, identity.ErrNotFound):
		h.fail(w, r, "", errNoRecord)
	case errors.Is(err, identity.ErrUnauthenticated), errors.Is(err, identity.ErrForbidden):
		h.fail(w, r, "", errNotAllowed)
	default:
		h.fail(w, r, "", fmt.Errorf("revoke own token: %w", err))
	}
}

// renderAccount shows the account page with an optional alert.
func (h *handler) renderAccount(w http.ResponseWriter, r *http.Request, status int, alert string) {
	h.renderAccountView(w, r, status, accountView{Alert: alert})
}

// renderAccountWith shows the account page; a non-empty newToken is shown once.
func (h *handler) renderAccountWith(w http.ResponseWriter, r *http.Request, status int, alert, newToken string) {
	h.renderAccountView(w, r, status, accountView{Alert: alert, NewToken: newToken})
}

// renderAccountView fills the caller's tokens and second factor into v and shows the page.
func (h *handler) renderAccountView(w http.ResponseWriter, r *http.Request, status int, v accountView) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	tokens, err := h.accounts.OwnTokens(ctx, s.user)
	if err != nil {
		h.fail(w, r, "", fmt.Errorf("own tokens: %w", err))
		return
	}
	state, err := h.accounts.OwnSecondFactor(ctx, s.user)
	if err != nil {
		h.fail(w, r, "", fmt.Errorf("own second factor: %w", err))
		return
	}
	v.CSRF = s.csrf
	v.SecondFactor = string(state)
	for _, tk := range tokens {
		v.Rows = append(v.Rows, tokenRow{
			ID:        tk.ID,
			Issued:    tk.CreatedAt.UTC().Format("2006-01-02 15:04 UTC"),
			Revoked:   tk.RevokedAt != nil,
			RevokeURL: "/admin/account/tokens/" + tk.ID + "/revoke",
		})
	}
	h.page(w, r, status, "Account", "account", accountBody(v))
}

// enrolOwnTOTP starts the caller's second factor and shows its key once, in this response only.
func (h *handler) enrolOwnTOTP(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	secret, err := h.accounts.EnrolOwnTOTP(r.Context(), s.user)
	switch {
	case err == nil:
		w.Header().Set("Cache-Control", "no-store")
		h.renderAccountView(w, r, http.StatusOK, accountView{Secret: secret})
	case errors.Is(err, identity.ErrTOTPAlreadyOn):
		h.renderAccount(w, r, http.StatusUnprocessableEntity, "The second factor is already on.")
	case errors.Is(err, identity.ErrNoSecondFactorKey), errors.Is(err, identity.ErrTOTPKeyLength):
		h.renderAccount(w, r, http.StatusUnprocessableEntity, "This server has no UMLAUT_TOTP_KEY, so a second factor cannot be set up.")
	case errors.Is(err, identity.ErrUnauthenticated), errors.Is(err, identity.ErrForbidden):
		h.fail(w, r, "", errNotAllowed)
	default:
		h.fail(w, r, "", fmt.Errorf("enrol own second factor: %w", err))
	}
}

// confirmOwnTOTP confirms the pending second factor with a code and shows the recovery codes once.
func (h *handler) confirmOwnTOTP(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	codes, err := h.accounts.ConfirmOwnTOTP(r.Context(), s.user, r.PostForm.Get("code"))
	switch {
	case err == nil:
		w.Header().Set("Cache-Control", "no-store")
		h.renderAccountView(w, r, http.StatusOK, accountView{RecoveryCodes: codes})
	case errors.Is(err, identity.ErrInvalidCode):
		h.renderAccount(w, r, http.StatusUnprocessableEntity, "That code is not correct. Use the current code from your app.")
	case errors.Is(err, identity.ErrTOTPNotEnrolled):
		h.renderAccount(w, r, http.StatusUnprocessableEntity, "Start the setup first.")
	case errors.Is(err, identity.ErrTOTPAlreadyOn):
		h.renderAccount(w, r, http.StatusUnprocessableEntity, "The second factor is already on.")
	case errors.Is(err, identity.ErrUnauthenticated), errors.Is(err, identity.ErrForbidden):
		h.fail(w, r, "", errNotAllowed)
	default:
		h.fail(w, r, "", fmt.Errorf("confirm own second factor: %w", err))
	}
}

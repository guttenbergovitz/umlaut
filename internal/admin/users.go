package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// usersView is the users page: the accounts, the create form, and the roles to choose from.
type usersView struct {
	Path  string
	CSRF  string
	Alert string
	Login string
	Roles []identity.Role
	Rows  []userRow
	// Account is the one whose page this is; empty on the list.
	Account userRow
}

func (v usersView) roleName(slug string) string {
	for _, role := range v.Roles {
		if role.Slug == slug {
			return role.Name
		}
	}
	return slug
}

// userRow is one account.
type userRow struct {
	ID     string
	Login  string
	Name   string
	Email  string
	Role   string
	Active bool
	Status string
}

// tokensView lists one account's API tokens. The secrets are never shown.
type tokensView struct {
	Heading string
	CSRF    string
	Path    string
	Account string
	Rows    []tokenRow
}

// tokenRow is one token: its ID, when it was issued, and whether it is still live.
type tokenRow struct {
	ID        string
	Issued    string
	Revoked   bool
	RevokeURL string
}

// usersPage lists the accounts. Only users.manage may see them; the identity service checks.
func (h *handler) usersPage(w http.ResponseWriter, r *http.Request) {
	h.renderUsers(w, r, http.StatusOK, "", "")
}

// userPage is one account with everything that can be changed about it.
func (h *handler) userPage(w http.ResponseWriter, r *http.Request) {
	h.renderUsers(w, r, http.StatusOK, "", "")
}

// createUser adds an account from the form. A refusal shows the page again with the reason.
func (h *handler) createUser(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	login := r.PostForm.Get("login")
	_, err := h.accounts.CreateUser(r.Context(), s.user, login, r.PostForm.Get("password"), r.PostForm.Get("role"))
	if err != nil {
		h.usersFailure(w, r, err, login)
		return
	}
	http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
}

// setUserRole changes an account's role.
func (h *handler) setUserRole(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	if err := h.accounts.SetRole(r.Context(), s.user, r.PathValue("id"), r.PostForm.Get("role")); err != nil {
		h.usersFailure(w, r, err, "")
		return
	}
	http.Redirect(w, r, "/admin/users/"+r.PathValue("id")+"/account", http.StatusSeeOther)
}

// setUserStatus enables or disables an account.
func (h *handler) setUserStatus(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	var status identity.Status
	switch r.PostForm.Get("status") {
	case string(identity.StatusActive):
		status = identity.StatusActive
	case string(identity.StatusDisabled):
		status = identity.StatusDisabled
	default:
		h.fail(w, r, "", errMalformed)
		return
	}
	if err := h.accounts.SetStatus(r.Context(), s.user, r.PathValue("id"), status); err != nil {
		h.usersFailure(w, r, err, "")
		return
	}
	http.Redirect(w, r, "/admin/users/"+r.PathValue("id")+"/account", http.StatusSeeOther)
}

// setUserEmail sets the e-mail address used to link an external OIDC identity to this account.
func (h *handler) setUserEmail(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	if err := h.accounts.SetEmail(r.Context(), s.user, r.PathValue("id"), r.PostForm.Get("email")); err != nil {
		h.usersFailure(w, r, err, "")
		return
	}
	http.Redirect(w, r, "/admin/users/"+r.PathValue("id")+"/account", http.StatusSeeOther)
}

// setUserPassword sets a new password for an account. The account's tokens and sessions end.
func (h *handler) setUserPassword(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	if err := h.accounts.SetPassword(r.Context(), s.user, r.PathValue("id"), r.PostForm.Get("password")); err != nil {
		h.usersFailure(w, r, err, "")
		return
	}
	http.Redirect(w, r, "/admin/users/"+r.PathValue("id")+"/account", http.StatusSeeOther)
}

// tokensPage lists one account's tokens.
func (h *handler) tokensPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	id := r.PathValue("id")
	tokens, err := h.accounts.ListTokens(ctx, s.user, id)
	if err != nil {
		h.fail(w, r, "", fmt.Errorf("tokens of %s: %w", id, err))
		return
	}
	login, err := h.loginOf(ctx, s.user, id)
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	v := tokensView{Heading: "Tokens of " + login, CSRF: s.csrf, Path: "/admin/users/" + id + "/tokens", Account: "/admin/users/" + id + "/account"}
	for _, tk := range tokens {
		v.Rows = append(v.Rows, tokenRow{
			ID:        tk.ID,
			Issued:    tk.CreatedAt.UTC().Format("2006-01-02 15:04 UTC"),
			Revoked:   tk.RevokedAt != nil,
			RevokeURL: "/admin/users/" + id + "/tokens/" + tk.ID + "/revoke",
		})
	}
	h.page(w, r, http.StatusOK, "Tokens", "users", tokensBody(v))
}

// revokeToken ends one token of an account. The token must belong to the account in the path, so a
// wrong path cannot revoke another account's token.
func (h *handler) revokeToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	userID, tokenID := r.PathValue("id"), r.PathValue("token")
	tokens, err := h.accounts.ListTokens(ctx, s.user, userID)
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	owned := false
	for _, tk := range tokens {
		owned = owned || tk.ID == tokenID
	}
	if !owned {
		h.fail(w, r, "", errNoRecord)
		return
	}
	if err := h.accounts.RevokeToken(ctx, s.user, tokenID); err != nil {
		h.fail(w, r, "", err)
		return
	}
	http.Redirect(w, r, "/admin/users/"+userID+"/tokens", http.StatusSeeOther)
}

// usersFailure answers a refused change: the reason shows on the page it was made on with the status that
// fits it. Anything unexpected is an internal error.
func (h *handler) usersFailure(w http.ResponseWriter, r *http.Request, err error, login string) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		h.fail(w, r, "", errNotAllowed)
	case errors.Is(err, identity.ErrNotFound):
		h.fail(w, r, "", errNoRecord)
	case errors.Is(err, identity.ErrLoginTaken):
		h.renderUsers(w, r, http.StatusConflict, "That login is already taken.", login)
	case errors.Is(err, identity.ErrWeakPassword):
		h.renderUsers(w, r, http.StatusUnprocessableEntity, "The password is too short.", login)
	case errors.Is(err, identity.ErrInvalidEmail):
		h.renderUsers(w, r, http.StatusUnprocessableEntity, "Enter a valid e-mail address.", login)
	case errors.Is(err, identity.ErrUnknownRole):
		h.renderUsers(w, r, http.StatusUnprocessableEntity, "Choose an existing role.", login)
	case errors.Is(err, identity.ErrLastAdmin):
		h.renderUsers(w, r, http.StatusConflict, "The last active administrator cannot be demoted or disabled.", login)
	case errors.Is(err, identity.ErrAdminFixed):
		h.renderUsers(w, r, http.StatusConflict, "The administrator's access is fixed.", login)
	default:
		h.fail(w, r, "", fmt.Errorf("users: %w", err))
	}
}

// renderUsers shows the users page with an optional alert.
func (h *handler) renderUsers(w http.ResponseWriter, r *http.Request, status int, alert, login string) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	users, err := h.accounts.ListUsers(ctx, s.user)
	if errors.Is(err, identity.ErrForbidden) {
		h.fail(w, r, "", errNotAllowed)
		return
	}
	if err != nil {
		h.fail(w, r, "", fmt.Errorf("list users: %w", err))
		return
	}
	roles, err := h.accounts.ListRoles(ctx, s.user)
	if err != nil {
		h.fail(w, r, "", fmt.Errorf("list roles: %w", err))
		return
	}
	// The built-in roles are not stored; an account may take one of them or a custom one.
	v := usersView{Path: "/admin/users", CSRF: s.csrf, Alert: alert, Login: login, Roles: append(identity.BuiltinRoles(), roles...)}
	for _, u := range users {
		v.Rows = append(v.Rows, userRow{
			ID:     u.ID,
			Login:  u.Login,
			Name:   u.DisplayName,
			Email:  u.Email,
			Role:   u.Role,
			Active: u.Status == identity.StatusActive,
			Status: string(u.Status),
		})
	}
	if id := r.PathValue("id"); id != "" {
		for _, row := range v.Rows {
			if row.ID == id {
				v.Account = row
				h.page(w, r, status, row.Login, "users", userBody(v))
				return
			}
		}
		h.fail(w, r, "", errNoRecord)
		return
	}
	h.page(w, r, status, "Users", "users", usersBody(v))
}

// loginOf returns the login of an account, for headings.
func (h *handler) loginOf(ctx context.Context, actor identity.User, id string) (string, error) {
	users, err := h.accounts.ListUsers(ctx, actor)
	if err != nil {
		return "", err
	}
	for _, u := range users {
		if u.ID == id {
			return u.Login, nil
		}
	}
	return "", errNoRecord
}

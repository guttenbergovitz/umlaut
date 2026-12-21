package httpapi

import (
	"errors"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// userJSON is an account as the API shows it. The password hash is never sent.
type userJSON struct {
	ID     string `json:"id"`
	Login  string `json:"login"`
	Role   string `json:"role"`
	Status string `json:"status"`
}

func toUserJSON(u identity.User) userJSON {
	return userJSON{ID: u.ID, Login: u.Login, Role: u.Role, Status: string(u.Status)}
}

func (h *handler) createUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	var in struct {
		Login    string `json:"login"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := decodeBody(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	u, err := h.ids.CreateUser(r.Context(), actor, in.Login, in.Password, in.Role)
	if errors.Is(err, identity.ErrUnknownRole) {
		writeError(w, http.StatusBadRequest, identity.ErrUnknownRole.Error())
		return
	}
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toUserJSON(u))
}

func (h *handler) listUsers(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	users, err := h.ids.ListUsers(r.Context(), actor)
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	out := make([]userJSON, 0, len(users))
	for _, u := range users {
		out = append(out, toUserJSON(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

// setUserRole changes an account's role. The body is {"role": "..."}.
func (h *handler) setUserRole(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := decodeBody(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	err := h.ids.SetRole(r.Context(), actor, r.PathValue("id"), in.Role)
	if errors.Is(err, identity.ErrUnknownRole) {
		writeError(w, http.StatusBadRequest, identity.ErrUnknownRole.Error())
		return
	}
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setUserStatus enables or disables an account. The body is {"status": "active" | "disabled"}.
func (h *handler) setUserStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := decodeBody(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	status := identity.Status(in.Status)
	if status != identity.StatusActive && status != identity.StatusDisabled {
		writeError(w, http.StatusBadRequest, "status must be active or disabled")
		return
	}
	if err := h.ids.SetStatus(r.Context(), actor, r.PathValue("id"), status); err != nil {
		writeIdentityError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

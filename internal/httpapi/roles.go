package httpapi

import (
	"errors"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// roleJSON is a custom role as the API shows it.
type roleJSON struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// managerActor is the caller who manages users and roles. Without identity configured the
// role routes do not exist; a bad or missing credential is 401.
func (h *handler) managerActor(w http.ResponseWriter, r *http.Request) (identity.User, bool) {
	if h.ids == nil {
		writeError(w, http.StatusNotFound, "not found")
		return identity.User{}, false
	}
	c, ok := h.resolve(r)
	if !ok || (!c.authenticated && !c.static) {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return identity.User{}, false
	}
	if c.static {
		return identity.StaticAdmin(), true
	}
	return c.user, true
}

// writeIdentityError maps an identity service error to a status. The cause of an unknown
// error is not sent to the caller.
func writeIdentityError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, identity.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthorised")
	case errors.Is(err, identity.ErrForbidden), errors.Is(err, identity.ErrAdminFixed), errors.Is(err, identity.ErrBuiltinRole):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, identity.ErrUnknownRole), errors.Is(err, identity.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, identity.ErrRoleExists), errors.Is(err, identity.ErrRoleInUse),
		errors.Is(err, identity.ErrLoginTaken), errors.Is(err, identity.ErrLastAdmin):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, identity.ErrInvalidRole), errors.Is(err, identity.ErrUnknownAction),
		errors.Is(err, identity.ErrUnknownScope), errors.Is(err, identity.ErrUnknownType),
		errors.Is(err, identity.ErrUnknownField), errors.Is(err, identity.ErrUnknownFieldRule),
		errors.Is(err, identity.ErrWeakPassword):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func (h *handler) createRole(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	var in roleJSON
	if err := decodeBody(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	role, err := h.ids.CreateRole(r.Context(), actor, in.Slug, in.Name, in.Description)
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, roleJSON{Slug: role.Slug, Name: role.Name, Description: role.Description})
}

func (h *handler) listRoles(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	roles, err := h.ids.ListRoles(r.Context(), actor)
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	out := make([]roleJSON, 0, len(roles))
	for _, role := range roles {
		out = append(out, roleJSON{Slug: role.Slug, Name: role.Name, Description: role.Description})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h *handler) deleteRole(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	if err := h.ids.DeleteRole(r.Context(), actor, r.PathValue("role")); err != nil {
		writeIdentityError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) roleType(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	grants, rules, err := h.ids.RoleType(r.Context(), actor, r.PathValue("role"), r.PathValue("type"))
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	g := make(map[string]string, len(grants))
	for a, s := range grants {
		g[string(a)] = string(s)
	}
	f := make(map[string]string, len(rules))
	for name, rule := range rules {
		f[name] = string(rule)
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": g, "fields": f})
}

// setGrant sets one action's scope for a role on a type. The body is {"scope": "..."}.
func (h *handler) setGrant(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	var in struct {
		Scope string `json:"scope"`
	}
	if err := decodeBody(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	err := h.ids.SetGrant(r.Context(), actor, r.PathValue("role"), r.PathValue("type"),
		identity.Action(r.PathValue("action")), identity.Scope(in.Scope))
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setFieldRule sets one field's rule for a role on a type. The body is {"rule": "..."}.
func (h *handler) setFieldRule(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	var in struct {
		Rule string `json:"rule"`
	}
	if err := decodeBody(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	err := h.ids.SetFieldRule(r.Context(), actor, r.PathValue("role"), r.PathValue("type"),
		r.PathValue("field"), identity.FieldRule(in.Rule))
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

package admin

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// roleActions are the actions a grant covers, in the order the matrix shows them.
var roleActions = []identity.Action{
	identity.ActionCreate, identity.ActionRead, identity.ActionUpdate, identity.ActionDelete, identity.ActionPublish, identity.ActionApprove,
}

// rolesView is the roles page: the roles, the create form, and the content types to edit grants for.
type rolesView struct {
	Path  string
	CSRF  string
	Alert string
	Roles []roleRow
	Types []grantedType
}

// grantedType is a content type or form a role can be granted something on.
type grantedType struct{ Key, Name string }

// roleRow is one role on the roles page. Built-in roles cannot be deleted.
type roleRow struct {
	Slug        string
	Name        string
	Description string
	BuiltIn     bool
}

// roleTypeView is the matrix of one role on one content type: a scope per action and a rule per
// field. It shows what the service enforces.
type roleTypeView struct {
	Path    string
	CSRF    string
	Heading string
	Role    string
	Type    string
	Actions []roleActionRow
	Fields  []roleFieldRow
}

type roleActionRow struct {
	Name  string
	Value identity.Scope
}

type roleFieldRow struct {
	Name  string
	Value identity.FieldRule
}

// rolesPage lists the roles and the content types whose grants can be edited.
func (h *handler) rolesPage(w http.ResponseWriter, r *http.Request) {
	h.renderRoles(w, r, http.StatusOK, "")
}

// createRole adds a custom role.
func (h *handler) createRole(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	_, err := h.accounts.CreateRole(r.Context(), s.user, r.PostForm.Get("slug"), r.PostForm.Get("name"), r.PostForm.Get("description"))
	switch {
	case err == nil:
		http.Redirect(w, r, "/admin/roles", http.StatusSeeOther)
	case errors.Is(err, identity.ErrInvalidRole):
		h.renderRoles(w, r, http.StatusUnprocessableEntity, "Role names use lower-case letters, digits and dashes.")
	case errors.Is(err, identity.ErrRoleExists):
		h.renderRoles(w, r, http.StatusConflict, "A role with that slug already exists.")
	default:
		h.roleFailure(w, r, "", err)
	}
}

// deleteRole removes a custom role. Built-in roles and roles that still have users are kept.
func (h *handler) deleteRole(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	err := h.accounts.DeleteRole(r.Context(), s.user, r.PathValue("slug"))
	switch {
	case err == nil:
		http.Redirect(w, r, "/admin/roles", http.StatusSeeOther)
	case errors.Is(err, identity.ErrBuiltinRole):
		h.renderRoles(w, r, http.StatusConflict, "Built-in roles cannot be deleted.")
	case errors.Is(err, identity.ErrRoleInUse):
		h.renderRoles(w, r, http.StatusConflict, "The role still has users. Move them to another role first.")
	default:
		h.roleFailure(w, r, "", err)
	}
}

// roleTypePage shows the matrix of one role on one content type.
func (h *handler) roleTypePage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	slug, typ := r.PathValue("slug"), r.PathValue("type")
	coll, actions, err := h.grantable(typ)
	if err != nil {
		h.fail(w, r, typ, errUnknownType)
		return
	}
	grants, rules, err := h.accounts.RoleType(ctx, s.user, slug, typ)
	if err != nil {
		h.roleFailure(w, r, typ, err)
		return
	}
	v := roleTypeView{
		Path: "/admin/roles/" + slug + "/types/" + typ, CSRF: s.csrf,
		Heading: "Permissions of " + slug + " on " + h.typeName(typ), Role: slug, Type: typ,
	}
	for _, act := range actions {
		scope := grants[act]
		switch {
		case scope != "":
		case slug != "admin" && slices.Contains(h.formKeys(), typ):
			// The defaults do not reach submissions, so showing them would grant them on save.
			scope = identity.ScopeNone
		default:
			scope = identity.DefaultScope(slug, act)
		}
		v.Actions = append(v.Actions, roleActionRow{Name: string(act), Value: scope})
	}
	for _, name := range slices.Sorted(maps.Keys(coll.Fields)) {
		rule := rules[name]
		if rule == "" {
			rule = identity.FieldEditable
		}
		v.Fields = append(v.Fields, roleFieldRow{Name: name, Value: rule})
	}
	h.page(w, r, http.StatusOK, "Permissions", "roles", roleTypeBody(v))
}

// saveRoleType applies the submitted matrix. Only the rows that were submitted change, so a partial
// form cannot reset other grants.
func (h *handler) saveRoleType(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	slug, typ := r.PathValue("slug"), r.PathValue("type")
	_, actions, err := h.grantable(typ)
	if err != nil {
		h.fail(w, r, typ, errUnknownType)
		return
	}
	for _, act := range actions {
		raw := r.PostForm.Get("action_" + string(act))
		if raw == "" {
			continue
		}
		if err := h.accounts.SetGrant(ctx, s.user, slug, typ, act, identity.Scope(raw)); err != nil {
			h.roleFailure(w, r, typ, err)
			return
		}
	}
	var names []string
	for key := range r.PostForm {
		if name, ok := strings.CutPrefix(key, "field_"); ok && name != "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		if err := h.accounts.SetFieldRule(ctx, s.user, slug, typ, name, identity.FieldRule(r.PostForm.Get("field_"+name))); err != nil {
			h.roleFailure(w, r, typ, err)
			return
		}
	}
	http.Redirect(w, r, "/admin/roles/"+slug+"/types/"+typ, http.StatusSeeOther)
}

// roleFailure answers a refused role change with the reason, or with the status that fits.
func (h *handler) roleFailure(w http.ResponseWriter, r *http.Request, typ string, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		h.fail(w, r, typ, errNotAllowed)
	case errors.Is(err, identity.ErrUnknownRole), errors.Is(err, identity.ErrNotFound):
		h.fail(w, r, typ, errNoRecord)
	case errors.Is(err, identity.ErrAdminFixed):
		h.renderRoles(w, r, http.StatusConflict, "The administrator's access is fixed.")
	case errors.Is(err, identity.ErrUnknownScope), errors.Is(err, identity.ErrUnknownAction), errors.Is(err, identity.ErrUnknownFieldRule):
		h.renderRoles(w, r, http.StatusUnprocessableEntity, "Choose a valid option for each permission.")
	default:
		h.fail(w, r, typ, fmt.Errorf("roles: %w", err))
	}
}

// renderRoles shows the roles page with an optional alert.
func (h *handler) renderRoles(w http.ResponseWriter, r *http.Request, status int, alert string) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	roles, err := h.accounts.ListRoles(ctx, s.user)
	if errors.Is(err, identity.ErrForbidden) {
		h.fail(w, r, "", errNotAllowed)
		return
	}
	if err != nil {
		h.fail(w, r, "", fmt.Errorf("list roles: %w", err))
		return
	}
	v := rolesView{Path: "/admin/roles", CSRF: s.csrf, Alert: alert}
	for _, key := range append(h.data.TypeNames(), h.formKeys()...) {
		v.Types = append(v.Types, grantedType{Key: key, Name: h.typeName(key)})
	}
	for _, b := range identity.BuiltinRoles() {
		v.Roles = append(v.Roles, roleRow{Slug: b.Slug, Name: b.Name, Description: b.Description, BuiltIn: true})
	}
	for _, role := range roles {
		v.Roles = append(v.Roles, roleRow{Slug: role.Slug, Name: role.Name, Description: role.Description})
	}
	h.page(w, r, status, "Roles", "roles", rolesBody(v))
}

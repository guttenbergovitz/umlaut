package admin

import (
	"errors"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/ui"
)

// auditLimit is how many recent events the page reads before filtering.
const auditLimit = 200

// auditView is the audit page: a filter by action and the matching events, newest first.
type auditView struct {
	Path   string
	Action string
	Rows   []auditRow
}

// auditRow is one event as the page shows it.
type auditRow struct {
	When   string
	Actor  string
	Action string
	Target string
	Detail string
}

// auditPage lists recent audit events. Only users.manage may read them; the identity service
// checks that, and a refusal here is a 403.
func (h *handler) auditPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	events, err := h.accounts.Audit(ctx, s.user, auditLimit)
	if errors.Is(err, identity.ErrForbidden) {
		h.fail(w, r, "", errNotAllowed)
		return
	}
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	action := r.URL.Query().Get("action")
	v := auditView{Path: "/admin/audit", Action: action}
	for _, ev := range events {
		if action != "" && ev.Action != action {
			continue
		}
		v.Rows = append(v.Rows, auditRow{
			When:   ev.At.UTC().Format("2006-01-02 15:04:05 UTC"),
			Actor:  ev.Actor,
			Action: ev.Action,
			Target: ev.Target,
			Detail: ev.Detail,
		})
	}
	h.page(w, r, http.StatusOK, "Audit log", "audit", auditBody(v))
}

// adminNav is the administration group of the sidebar. It is shown only to users who may manage
// accounts, which is also what reads the audit log.
func adminNav(u identity.User, active string) ui.NavGroup {
	var items []ui.NavLink
	if identity.Can(u, identity.PermUsersManage) {
		items = append(items,
			ui.NavLink{Label: "Users", Href: "/admin/users", Icon: "user", Active: active == "users"},
			ui.NavLink{Label: "Roles", Href: "/admin/roles", Icon: "key", Active: active == "roles"},
			ui.NavLink{Label: "Audit log", Href: "/admin/audit", Icon: "eye", Active: active == "audit"},
			ui.NavLink{Label: "Webhooks", Href: "/admin/webhooks", Icon: "layers", Active: active == "webhooks"},
			ui.NavLink{Label: "Schema", Href: "/admin/schema", Icon: "code", Active: active == "schema"},
		)
	}
	return ui.NavGroup{Heading: "Administration", Icon: "key", Active: active == "audit" || active == "webhooks" || active == "users" || active == "roles" || active == "schema", Items: items}
}

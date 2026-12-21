package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/a-h/templ"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/ui"
)

// scalarTypes are the field types a list can sort or filter on. Relations, groups and blocks
// have no single value to order by.
var scalarTypes = map[schema.FieldType]bool{
	schema.Text: true, schema.Number: true, schema.Boolean: true,
	schema.Select: true, schema.Date: true, schema.Datetime: true, schema.Slug: true,
}

// recordRow is one line of the records table: what a viewer may see of a record.
type recordRow struct {
	ID        string
	Label     string
	Href      string
	Published bool
}

// filterField is one filter input of the records page.
type filterField struct {
	Name  string
	Value string
}

// recordsView is what the records page shows.
type recordsView struct {
	Type     string
	Path     string
	Sort     string
	Desc     bool
	Sortable []string
	// CanCreate shows the new-record button; the viewer's create scope decides it.
	CanCreate bool
	Filters   []filterField
	Rows      []recordRow
	Next      string
}

// records lists the records of one content type, with filters, sort and paging. The viewer's
// scope decides which records are listed, and field rules decide which fields may be sorted or
// filtered on and which are shown.
func (h *handler) records(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	typ := r.PathValue("type")
	coll, err := h.data.Type(typ)
	if errors.Is(err, content.ErrUnknownType) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "could not load the type", http.StatusInternalServerError)
		return
	}
	scope, err := h.accounts.Scope(ctx, s.user, typ, identity.ActionRead)
	if err != nil {
		http.Error(w, "could not check permissions", http.StatusInternalServerError)
		return
	}
	if scope == identity.ScopeNone {
		h.page(w, r, http.StatusForbidden, typ, typ, ui.Alert(ui.AlertProps{Message: "Your role may not read this type."}))
		return
	}
	rules, err := h.accounts.FieldRules(ctx, s.user, typ)
	if err != nil {
		http.Error(w, "could not check permissions", http.StatusInternalServerError)
		return
	}
	q := listQuery(r, coll, scope, s.user.ID)
	if problems := hiddenProblems(q, rules); len(problems) > 0 {
		h.page(w, r, http.StatusBadRequest, typ, typ, ui.ValidationAlert(problems))
		return
	}
	page, err := h.data.ListPage(ctx, typ, false, q)
	var qerr *content.QueryError
	if errors.As(err, &qerr) {
		h.page(w, r, http.StatusBadRequest, typ, typ, ui.ValidationAlert(queryMessages(qerr)))
		return
	}
	if err != nil {
		http.Error(w, "could not list records", http.StatusInternalServerError)
		return
	}
	createScope, err := h.accounts.Scope(ctx, s.user, typ, identity.ActionCreate)
	if err != nil {
		http.Error(w, "could not check permissions", http.StatusInternalServerError)
		return
	}
	v := recordsView{
		Type:      typ,
		CanCreate: createScope != identity.ScopeNone,
		Path:      r.URL.Path,
		Sort:      q.Sort,
		Desc:      q.Desc,
		Sortable:  visibleScalars(coll, rules),
		Filters:   filterFields(r, coll, rules),
	}
	for _, rec := range page.Items {
		v.Rows = append(v.Rows, recordRow{ID: rec.ID, Label: label(coll, rec, rules), Href: "/admin/" + typ + "/" + rec.ID, Published: rec.Published})
	}
	if page.NextCursor != "" {
		next := r.URL.Query()
		next.Set("cursor", page.NextCursor)
		v.Next = r.URL.Path + "?" + next.Encode()
	}
	h.page(w, r, http.StatusOK, typ, typ, recordsBody(v)) //nolint:contextcheck // templ components take the request context at Render
}

// listQuery reads the list parameters from the URL. A bad limit is passed on as -1 so the
// content service refuses it with its own message. Own scope keeps the viewer's records only.
func listQuery(r *http.Request, coll schema.Collection, scope identity.Scope, userID string) content.ListQuery {
	vals := r.URL.Query()
	q := content.ListQuery{
		Filter: map[string]string{},
		Sort:   vals.Get("sort"),
		Desc:   vals.Get("dir") == "desc",
		Cursor: vals.Get("cursor"),
	}
	if raw := vals.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			n = -1
		}
		q.Limit = n
	}
	for name := range coll.Fields {
		if vals.Has("f." + name) {
			q.Filter[name] = vals.Get("f." + name)
		}
	}
	if scope == identity.ScopeOwn {
		q.OwnedBy = userID
	}
	return q
}

// hiddenProblems refuses a sort or filter on a field the viewer may not see, as the API does.
func hiddenProblems(q content.ListQuery, rules map[string]identity.FieldRule) []string {
	var out []string
	if rules[q.Sort] == identity.FieldHidden {
		out = append(out, "sort: is not visible to your role")
	}
	for name := range q.Filter {
		if rules[name] == identity.FieldHidden {
			out = append(out, "filter "+name+": is not visible to your role")
		}
	}
	slices.Sort(out)
	return out
}

func queryMessages(qerr *content.QueryError) []string {
	out := make([]string, 0, len(qerr.Errors))
	for _, fe := range qerr.Errors {
		out = append(out, fe.Error())
	}
	return out
}

// visibleScalars lists the fields the viewer may sort or filter on, in name order.
func visibleScalars(coll schema.Collection, rules map[string]identity.FieldRule) []string {
	var out []string
	for name, f := range coll.Fields {
		if scalarTypes[f.Type] && rules[name] != identity.FieldHidden {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// filterFields returns one input per visible scalar field, with the value the URL carries.
func filterFields(r *http.Request, coll schema.Collection, rules map[string]identity.FieldRule) []filterField {
	var out []filterField
	for _, name := range visibleScalars(coll, rules) {
		out = append(out, filterField{Name: name, Value: r.URL.Query().Get("f." + name)})
	}
	return out
}

// label names a record as the viewer may see it: hidden fields are removed before the label is
// built, so a hidden title cannot leak through it.
func label(coll schema.Collection, rec content.Record, rules map[string]identity.FieldRule) string {
	visible := rec
	visible.Data = make(map[string]any, len(rec.Data))
	for k, v := range rec.Data {
		if rules[k] != identity.FieldHidden {
			visible.Data[k] = v
		}
	}
	return content.RecordLabel(coll, visible)
}

// page renders a signed-in page in the shell, with the menu of the types the viewer may read.
func (h *handler) page(w http.ResponseWriter, r *http.Request, status int, title, active string, body templ.Component) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	nav, err := h.nav(ctx, s.user, active)
	if err != nil {
		http.Error(w, "could not load the menu", http.StatusInternalServerError)
		return
	}
	render(w, r, status, ui.Shell(ui.ShellProps{
		Title:   title,
		Nav:     nav,
		Account: ui.NavLink{Label: "My account", Href: "/admin/account", Icon: "user"},
		CSRF:    s.csrf,
		Body:    body,
	})) //nolint:contextcheck // templ components take the request context at Render
}

// nav builds the Content menu: every type the user may read, in name order.
func (h *handler) nav(ctx context.Context, u identity.User, active string) ([]ui.NavGroup, error) {
	var items []ui.NavLink
	for _, name := range h.data.TypeNames() {
		scope, err := h.accounts.Scope(ctx, u, name, identity.ActionRead)
		if err != nil {
			return nil, fmt.Errorf("scope of %s: %w", name, err)
		}
		if scope == identity.ScopeNone {
			continue
		}
		items = append(items, ui.NavLink{Label: name, Href: "/admin/" + url.PathEscape(name), Icon: "file", Active: name == active})
	}
	return []ui.NavGroup{{Heading: "Content", Icon: "file", Active: active != "", Items: items}}, nil
}

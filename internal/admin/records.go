package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/a-h/templ"

	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/ui"
)

// scalarTypes are the field types a list can sort or filter on. Relations, groups and blocks
// have no single value to order by.
// recordRow is one line of the records table: what a viewer may see of a record.
type recordRow struct {
	ID        string
	Label     string
	Href      string
	Published bool
	// Changed marks a published record with edits the public does not see; PublishedOn is when it
	// last went public.
	Changed     bool
	PublishedOn *time.Time
}

// filterField is one filter input of the records page.
type filterField struct {
	Name  string
	Value string
}

// filtered says whether the list is narrowed, so an empty one can offer the way back.
func (v recordsView) filtered() bool {
	return v.Pattern != schema.ImplicitPattern || slices.ContainsFunc(v.Filters, func(f filterField) bool { return f.Value != "" })
}

// newLabel names the create button; a media record is made by uploading its file.
func (v recordsView) newLabel() string {
	if v.Type == schema.MediaType {
		return "Upload file"
	}
	return "New record"
}

// recordsView is what the records page shows.
type recordsView struct {
	// Title is what people read; Type is the key the addresses use.
	Title string
	Type  string
	Path  string
	// Pattern is the access pattern the list reads through (ADR 0052); Patterns offers each one.
	Pattern  string
	Patterns []string
	// CanCreate shows the new-record button; the viewer's create scope decides it.
	CanCreate bool
	// CSRF protects the bulk form. CanPublish and CanDelete choose the bulk actions offered.
	CSRF       string
	CanPublish bool
	CanDelete  bool
	Filters    []filterField
	Rows       []recordRow
	// Grid shows the media library as cards (ADR 0029); Cards holds them. Media lists default to it.
	Grid  bool
	Cards []mediaCard
	Next  string
}

// records lists the records of one content type, with filters, sort and paging. The viewer's
// scope decides which records are listed, and field rules decide which fields may be sorted or
// filtered on and which are shown.
func (h *handler) records(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	typ := r.PathValue("type")
	t, err := h.loadTarget(ctx, s, typ, identity.ActionRead)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if t.coll.Singleton {
		h.toSingleton(w, r, typ)
		return
	}
	createScope, err := h.accounts.Scope(ctx, s.user, typ, identity.ActionCreate)
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("create scope of %s: %w", typ, err))
		return
	}
	q := listQuery(r, t.coll, t.scope, s.user.ID)
	if problems := hiddenProblems(q, t.coll, t.rules); len(problems) > 0 {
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
		h.fail(w, r, typ, fmt.Errorf("list %s: %w", typ, err))
		return
	}
	v := recordsView{
		Type:      typ,
		Title:     h.typeName(typ),
		CanCreate: createScope != identity.ScopeNone,
		Path:      r.URL.Path,
		Pattern:   q.Pattern,
		Patterns:  patternNames(t.coll),
		Filters:   filterFields(r, t.coll, q.Pattern),
		CSRF:      s.csrf,
	}
	if v.CanPublish, err = h.typeAllowed(ctx, s, typ, identity.ActionPublish); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if v.CanDelete, err = h.typeAllowed(ctx, s, typ, identity.ActionDelete); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	owner := ""
	if t.scope == identity.ScopeOwn {
		owner = s.user.ID
	}
	var hidden []string
	for name, rule := range t.rules {
		if rule == identity.FieldHidden {
			hidden = append(hidden, name)
		}
	}
	for _, rec := range page.Items {
		v.Rows = append(v.Rows, recordRow{ID: rec.ID, Label: h.data.TermLabel(ctx, typ, rec, false, owner, hidden), Href: "/admin/" + typ + "/" + rec.ID, Published: rec.Published,
			Changed: rec.Published && unpublishedChanges(rec), PublishedOn: rec.LastPublishedAt})
	}
	if typ == schema.MediaType {
		v.Grid = r.URL.Query().Get("view") != "table"
		if v.Grid {
			if v.Cards, err = h.mediaCards(ctx, page.Items, t.coll, t.rules); err != nil {
				h.fail(w, r, typ, err)
				return
			}
		}
	}
	if page.NextCursor != "" {
		next := r.URL.Query()
		next.Set("cursor", page.NextCursor)
		v.Next = r.URL.Path + "?" + next.Encode()
	}
	h.page(w, r, http.StatusOK, typ, typ, recordsBody(v))
}

// listQuery reads the list parameters from the URL: the access pattern, the values of its filter
// fields and the page size. A bad limit is passed on as -1 so the content service refuses it with its
// own message. Own scope keeps the viewer's records only. A list has no free sort or search (ADR 0052).
func listQuery(r *http.Request, coll schema.Collection, scope identity.Scope, userID string) content.ListQuery {
	vals := r.URL.Query()
	pattern := vals.Get("pattern")
	if pattern == "" {
		pattern = schema.ImplicitPattern
	}
	q := content.ListQuery{Pattern: pattern, Equal: map[string]string{}, Cursor: vals.Get("cursor")}
	if raw := vals.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			n = -1
		}
		q.Limit = n
	}
	// A blank filter field is "no filter": the filter form posts every field of the pattern.
	if pat, ok := coll.Pattern(pattern); ok {
		for _, name := range pat.Equal {
			if v := vals.Get("f." + name); v != "" {
				q.Equal[name] = v
			}
		}
	}
	if scope == identity.ScopeOwn {
		q.OwnedBy = userID
	}
	return q
}

// hiddenProblems refuses a filter or an order that uses a field the viewer may not see, as the API does.
func hiddenProblems(q content.ListQuery, coll schema.Collection, rules map[string]identity.FieldRule) []string {
	var out []string
	pat, ok := coll.Pattern(q.Pattern)
	if ok && pat.Sort != "" && rules[pat.Sort] == identity.FieldHidden {
		out = append(out, "pattern: orders by a field that is not visible to your role")
	}
	for name := range q.Equal {
		if rules[name] == identity.FieldHidden {
			out = append(out, name+": is not visible to your role")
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
// patternNames lists the access patterns of a type, the implicit one first (ADR 0052).
func patternNames(coll schema.Collection) []string {
	out := []string{schema.ImplicitPattern}
	for _, p := range coll.AccessPatterns {
		out = append(out, p.Name)
	}
	return out
}

// filterFields returns one input per visible scalar field, with the value the URL carries.
// filterFields returns one input per equality field of the chosen pattern, with the value the URL carries.
func filterFields(r *http.Request, coll schema.Collection, pattern string) []filterField {
	pat, ok := coll.Pattern(pattern)
	if !ok {
		return nil
	}
	var out []filterField
	for _, name := range pat.Equal {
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
	}))
}

// nav builds the Content menu: every type the user may read, in name order.
func (h *handler) nav(ctx context.Context, u identity.User, active string) ([]ui.NavGroup, error) {
	var collections, singletons []ui.NavLink
	for _, name := range h.data.TypeNames() {
		scope, err := h.accounts.Scope(ctx, u, name, identity.ActionRead)
		if err != nil {
			return nil, fmt.Errorf("scope of %s: %w", name, err)
		}
		if scope == identity.ScopeNone {
			continue
		}
		coll, err := h.data.Type(name)
		if err != nil {
			return nil, fmt.Errorf("load type %s: %w", name, err)
		}
		link := ui.NavLink{Label: schema.DisplayName(coll.Name, name), Href: "/admin/" + url.PathEscape(name), Icon: typeIcon(name, coll), Active: name == active}
		if coll.Singleton {
			singletons = append(singletons, link)
		} else {
			collections = append(collections, link)
		}
	}
	groups := []ui.NavGroup{
		{Heading: "Workspace", Icon: "layout", Active: active == "home", Items: []ui.NavLink{
			{Label: "Overview", Href: "/admin/", Icon: "layout", Active: active == "home"},
		}},
		{Heading: "Collections", Icon: "layers", Active: active != "", Items: collections},
	}
	if len(singletons) > 0 {
		groups = append(groups, ui.NavGroup{Heading: "Singletons", Icon: "sliders", Active: active != "", Items: singletons})
	}
	inboxes, err := h.formLinks(ctx, u, active)
	if err != nil {
		return nil, err
	}
	if len(inboxes) > 0 {
		groups = append(groups, ui.NavGroup{Heading: "Forms", Icon: "inbox", Active: true, Items: inboxes})
	}
	if admin := adminNav(u, active); len(admin.Items) > 0 {
		groups = append(groups, admin)
	}
	return groups, nil
}

// mediaCard is one card of the media library grid.
type mediaCard struct {
	Href      string
	Thumb     string
	Title     string
	Meta      string
	Published bool
}

// mediaCards builds the library's cards. A thumbnail comes from the media service; a file that is
// not an image has none, and its card says so.
func (h *handler) mediaCards(ctx context.Context, items []content.Record, coll schema.Collection, rules map[string]identity.FieldRule) ([]mediaCard, error) {
	cards := make([]mediaCard, 0, len(items))
	for _, rec := range items {
		thumb, err := h.media.ThumbnailPath(ctx, rec.ID)
		if err != nil {
			return nil, fmt.Errorf("thumbnail of %s: %w", rec.ID, err)
		}
		cards = append(cards, mediaCard{
			Href:      "/admin/" + schema.MediaType + "/" + rec.ID,
			Thumb:     thumb,
			Title:     label(coll, rec, rules),
			Meta:      mediaMeta(rec.Data),
			Published: rec.Published,
		})
	}
	return cards, nil
}

// mediaMeta is a card's second line: the short type and the size, as the reference shows them.
func mediaMeta(data map[string]any) string {
	mime, _ := data["mime"].(string)
	short := mime
	if i := strings.IndexByte(mime, '/'); i >= 0 {
		short = strings.ToUpper(mime[i+1:])
	}
	if b, ok := data["bytes"].(float64); ok {
		return fmt.Sprintf("%s · %s", short, humanBytes(int64(b)))
	}
	return short
}

// humanBytes renders a size in the units editors read: bytes, KB, MB.
func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// typeIcon is the type's own icon when the panel has it, otherwise one for its kind.
func typeIcon(name string, coll schema.Collection) string {
	switch {
	case slices.Contains(ui.IconNames(), coll.Icon):
		return coll.Icon
	case name == schema.MediaType:
		return "image"
	case coll.Taxonomy:
		return "tag"
	case coll.Singleton:
		return "sliders"
	}
	return "file"
}

// typeName is what people read for a content type.
func (h *handler) typeName(typ string) string {
	coll, err := h.data.Type(typ)
	if err != nil {
		return schema.DisplayName("", typ)
	}
	return schema.DisplayName(coll.Name, typ)
}

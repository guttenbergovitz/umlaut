package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// paletteLimit caps the records the command palette returns, across all types.
const paletteLimit = 12

// paletteItem is one row of a command palette group.
type paletteItem struct {
	Title string `json:"title"`
	Href  string `json:"href"`
	Meta  string `json:"meta"`
}

// paletteGroup is one labelled group of rows. The palette shows the groups in order.
type paletteGroup struct {
	Label string        `json:"label"`
	Items []paletteItem `json:"items"`
}

// paletteSearch answers the command palette. It returns three groups, Records, Content types and
// Workspace, filtered by q. Each group only offers what the viewer may reach, using the same rules
// as the dashboard and the lists.
func (h *handler) paletteSearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))

	records, err := h.paletteRecords(ctx, s, q)
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	types, err := h.paletteTypes(ctx, s, q)
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	groups := []paletteGroup{
		{Label: "Records", Items: records},
		{Label: "Content types", Items: types},
		{Label: "Workspace", Items: paletteWorkspace(s.user, q)},
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string][]paletteGroup{"groups": groups})
}

// paletteRecords finds the record whose ID is q, across the types the viewer reads. Text search over
// records is not offered (ADR 0052): the palette jumps to a record by its ID.
func (h *handler) paletteRecords(ctx context.Context, s session, q string) ([]paletteItem, error) {
	items := []paletteItem{}
	if q == "" {
		return items, nil
	}
	for _, typ := range slices.Sorted(slices.Values(h.data.TypeNames())) {
		t, err := h.loadTarget(ctx, s, typ, identity.ActionRead)
		if errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType) {
			continue
		}
		if err != nil {
			return nil, err
		}
		opts, err := h.data.Options(ctx, typ, content.OptionQuery{
			Pattern: schema.ImplicitPattern,
			ID:      q,
			OwnedBy: ownedBy(t),
			Hidden:  hiddenFields(t.rules),
		})
		if err != nil {
			return nil, fmt.Errorf("palette %s: %w", typ, err)
		}
		for _, o := range opts {
			items = append(items, paletteItem{
				Title: o.Label,
				Href:  "/admin/" + typ + "/" + o.ID,
				Meta:  t.coll.Name,
			})
		}
		if len(items) >= paletteLimit {
			break
		}
	}
	return items, nil
}

// paletteTypes offers each type the viewer reads, and a New entry where they may create.
func (h *handler) paletteTypes(ctx context.Context, s session, q string) ([]paletteItem, error) {
	items := []paletteItem{}
	for _, typ := range slices.Sorted(slices.Values(h.data.TypeNames())) {
		t, err := h.loadTarget(ctx, s, typ, identity.ActionRead)
		if errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType) {
			continue
		}
		if err != nil {
			return nil, err
		}
		name := t.coll.Name
		if name == "" {
			name = typ
		}
		if matchesPalette(q, name, typ, "Collection") {
			items = append(items, paletteItem{Title: name, Href: "/admin/" + typ, Meta: "Collection"})
		}
		canCreate, err := h.canCreate(ctx, t)
		if err != nil {
			return nil, err
		}
		if canCreate && !t.coll.Singleton && matchesPalette(q, "new "+name, "create", "Create") {
			items = append(items, paletteItem{Title: "New " + singular(name), Href: "/admin/" + typ + "/new", Meta: "Create"})
		}
	}
	return items, nil
}

// paletteWorkspace offers the pages every signed-in user may reach. Administration pages are
// offered only to users who manage users.
func paletteWorkspace(u identity.User, q string) []paletteItem {
	all := []paletteItem{
		{Title: "Overview", Href: "/admin/", Meta: "Dashboard"},
		{Title: "My account", Href: "/admin/account", Meta: "Profile & tokens"},
	}
	if identity.Can(u, identity.PermUsersManage) {
		all = append(all,
			paletteItem{Title: "Users", Href: "/admin/users", Meta: "Administration"},
			paletteItem{Title: "Roles", Href: "/admin/roles", Meta: "Administration"},
			paletteItem{Title: "Audit log", Href: "/admin/audit", Meta: "Administration"},
			paletteItem{Title: "Schema", Href: "/admin/schema", Meta: "Administration"},
		)
	}
	items := []paletteItem{}
	for _, it := range all {
		if matchesPalette(q, it.Title, it.Meta) {
			items = append(items, it)
		}
	}
	return items
}

// matchesPalette reports whether q is empty or appears in one of the texts, ignoring case.
func matchesPalette(q string, texts ...string) bool {
	if q == "" {
		return true
	}
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

// singular is the English singular of a collection name, for "New …" entries. Names that do not
// end in s are kept as they are.
func singular(name string) string {
	if strings.HasSuffix(name, "ies") {
		return strings.TrimSuffix(name, "ies") + "y"
	}
	return strings.TrimSuffix(name, "s")
}

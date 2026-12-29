package admin

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// The menu editor (ADR 0077) shows the tree as an indented list. The form posts each item with its
// level, and the item buttons post the whole form, as those of sections do.

// menuItem is one row of the list. Its place in the tree is its order and level, 0 at the top.
type menuItem struct {
	Level  int
	Labels map[string]string // by language; "" when the project has none
	// Link says what the item leads to: nothing, linkURL, or linkType and a type name.
	Link   string
	Record string
	URL    string
}

const (
	linkURL  = "url"
	linkType = "type:"
)

// menuLanguages are the languages of a menu's labels, the default first.
func menuLanguages(f schema.Field) []string {
	out := []string{f.Locales.Default}
	for _, locale := range f.Locales.Supported {
		if locale != f.Locales.Default {
			out = append(out, locale)
		}
	}
	return out
}

func menuLabelName(prefix, locale string) string {
	if locale == "" {
		return prefix + ".label"
	}
	return prefix + ".label." + locale
}

// parseMenu reads the items of a menu field from a form.
func parseMenu(form url.Values, name string, f schema.Field) []menuItem {
	var out []menuItem
	for n := range maxEntries {
		prefix := name + "." + strconv.Itoa(n)
		if !form.Has(prefix + ".level") {
			continue
		}
		level, _ := strconv.Atoi(form.Get(prefix + ".level"))
		item := menuItem{Level: max(level, 0), Labels: map[string]string{}, Link: form.Get(prefix + ".link")}
		for _, locale := range menuLanguages(f) {
			item.Labels[locale] = strings.TrimSpace(form.Get(menuLabelName(prefix, locale)))
		}
		if typ, ok := strings.CutPrefix(item.Link, linkType); ok {
			item.Record = form.Get(prefix + ".record." + typ)
		} else if item.Link == linkURL {
			item.URL = strings.TrimSpace(form.Get(prefix + ".url"))
		}
		out = append(out, item)
	}
	return out
}

// menuTree turns the list into the stored tree. What is missing is kept as empty, so that a refused
// form shows it again and the schema can say what is wrong.
func menuTree(f schema.Field, items []menuItem) []any {
	out := []any{}
	for i := 0; i < len(items); {
		end := menuEnd(items, i)
		item := map[string]any{}
		if label := menuLabel(f, items[i].Labels); label != nil {
			item["label"] = label
		}
		if typ, ok := strings.CutPrefix(items[i].Link, linkType); ok {
			item["record"] = map[string]any{"type": typ, "id": items[i].Record}
		} else if items[i].Link == linkURL {
			item["url"] = items[i].URL
		}
		if below := menuTree(f, items[i+1:end]); len(below) > 0 {
			item["children"] = below
		}
		out = append(out, item)
		i = end
	}
	return out
}

// menuLabel is the stored form of a label: a plain text while only the default language has one.
func menuLabel(f schema.Field, labels map[string]string) any {
	texts := map[string]any{}
	for locale, text := range labels {
		if text != "" {
			texts[locale] = text
		}
	}
	text, hasDefault := texts[f.Locales.Default]
	switch {
	case len(texts) == 0:
		return nil
	case len(texts) == 1 && hasDefault:
		return text
	}
	return texts
}

// menuItems turns a stored tree into the list.
func menuItems(f schema.Field, v any) []menuItem {
	var out []menuItem
	var walk func(v any, level int)
	walk = func(v any, level int) {
		items, _ := v.([]any)
		for _, raw := range items {
			stored, _ := raw.(map[string]any)
			item := menuItem{Level: level, Labels: map[string]string{}}
			switch label := stored["label"].(type) {
			case string:
				item.Labels[f.Locales.Default] = label
			case map[string]any:
				for locale, text := range label {
					item.Labels[locale], _ = text.(string)
				}
			}
			if record, ok := stored["record"].(map[string]any); ok {
				typ, _ := record["type"].(string)
				item.Link = linkType + typ
				item.Record, _ = record["id"].(string)
			} else if address, ok := stored["url"].(string); ok {
				item.Link, item.URL = linkURL, address
			}
			out = append(out, item)
			walk(stored["children"], level+1)
		}
	}
	walk(v, 0)
	return out
}

// menuEnd is the index after an item and everything below it.
func menuEnd(items []menuItem, i int) int {
	end := i + 1
	for end < len(items) && items[end].Level > items[i].Level {
		end++
	}
	return end
}

// menuParent is the index of the item above items[i] in the tree, or -1.
func menuParent(items []menuItem, i int) int {
	p := i - 1
	for p >= 0 && items[p].Level >= items[i].Level {
		p--
	}
	return p
}

// applyMenuOperation changes the list for one button and returns the item to show next, or -1. An
// item moves together with everything below it.
func applyMenuOperation(f schema.Field, items []menuItem, kind string, i int) ([]menuItem, int, error) {
	items = slices.Clone(items)
	full := len(items) >= schema.MaxMenuItems
	if kind == "add" {
		if full {
			return items, -1, errAtMaximum
		}
		return append(items, menuItem{}), len(items), nil
	}
	if i < 0 || i >= len(items) {
		return items, -1, errMalformed
	}
	end := menuEnd(items, i)
	branch := slices.Clone(items[i:end])
	// The item before this one on the same level, if there is one.
	previous := i - 1
	for previous >= 0 && items[previous].Level > items[i].Level {
		previous--
	}
	if previous >= 0 && items[previous].Level < items[i].Level {
		previous = -1
	}
	move := func(to, levels int) ([]menuItem, int, error) {
		for n := range branch {
			branch[n].Level += levels
		}
		return slices.Insert(slices.Delete(items, i, end), to, branch...), to, nil
	}
	switch kind {
	case "after":
		if full {
			return items, -1, errAtMaximum
		}
		return slices.Insert(items, end, menuItem{Level: items[i].Level}), end, nil
	case "remove":
		return slices.Delete(items, i, end), -1, nil
	case "up":
		if previous >= 0 {
			return move(previous, 0)
		}
	case "down":
		if end < len(items) && items[end].Level == items[i].Level {
			return move(i+menuEnd(items, end)-end, 0)
		}
	case "in":
		deepest := slices.MaxFunc(branch, func(a, b menuItem) int { return a.Level - b.Level }).Level
		if previous >= 0 && deepest+1 < f.Depth() {
			return move(i, 1)
		}
	case "out":
		if p := menuParent(items, i); p >= 0 {
			return move(menuEnd(items, p)-len(branch), items[p].Level-items[i].Level)
		}
	}
	return items, -1, errMalformed
}

// menuView is one menu field of the record form.
type menuView struct {
	Name     string
	Caption  string
	Help     string
	ReadOnly bool
	CanAdd   bool
	Rows     []menuRow
	Errors   []string
}

// menuRow is one item as the form shows it.
type menuRow struct {
	Prefix string
	Level  int
	// Title is the item's number, label and what it leads to.
	Title string
	// Note warns that visitors do not get the link.
	Note        string
	Open, Focus bool
	Labels      []menuText
	Link        string
	Links       []menuLink
	URL         string
	Buttons     []menuButton
	Remove      string
	Insert      string
	Below       int
}

// menuText is the label input of one language.
type menuText struct{ Name, Caption, Value string }

// menuLink is one kind of link an item may have. Picker is set for a type of record.
type menuLink struct {
	Value, Caption string
	Picker         *relationView
}

// menuButton moves an item.
type menuButton struct {
	Op, Sign, Title string
	Disabled, Focus bool
}

var menuMoves = []struct{ op, sign, title string }{
	{"up", "↑", "Move up"},
	{"down", "↓", "Move down"},
	{"out", "←", "Move out one level"},
	{"in", "→", "Move under the item above"},
}

// menuTarget is what the form says about a linked record.
type menuTarget struct{ label, note string }

// menuTargetOf names a linked record and says whether visitors can reach it. One the viewer may not
// read shows its ID, so nothing tells whether it exists.
func (h *handler) menuTargetOf(ctx context.Context, s session, typ, id string) (menuTarget, error) {
	t, err := h.loadTarget(ctx, s, typ, identity.ActionRead)
	if errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType) {
		return menuTarget{label: id}, nil
	}
	if err != nil {
		return menuTarget{}, err
	}
	rec, err := h.recordOf(ctx, t, id)
	if errors.Is(err, errNoRecord) {
		return menuTarget{label: id}, nil
	}
	if err != nil {
		return menuTarget{}, err
	}
	out := menuTarget{label: label(t.coll, rec, t.rules)}
	if !rec.Published {
		out.note = "Not public"
	}
	return out, nil
}

// menuViews builds the menu fields of a form, from the posted tree or, for a field the form does not
// post, the stored one.
// ponytail: reads each linked record once per page, at most 200; read them in one batch if that is slow.
func (h *handler) menuViews(ctx context.Context, s session, t target, posted, stored map[string]any, verr *content.ValidationError) ([]menuView, error) {
	var out []menuView
	for _, name := range t.coll.FieldNames() {
		f := t.coll.Fields[name]
		if f.Type != schema.Menu || f.Hidden || t.rules[name] == identity.FieldHidden {
			continue
		}
		mv := menuView{Name: name, Caption: required(f.DisplayLabel(name), f), Help: f.Help, ReadOnly: t.rules[name] == identity.FieldReadOnly}
		if verr != nil {
			for _, fe := range verr.Errors {
				if fe.Field == name {
					mv.Errors = append(mv.Errors, fe.Message)
				}
			}
		}
		data := posted
		if mv.ReadOnly {
			data = stored
		}
		items := menuItems(f, data[name])
		mv.CanAdd = len(items) < schema.MaxMenuItems
		pickers := map[string]relationView{}
		for _, typ := range f.To {
			rv, err := h.picker(ctx, s, name, h.typeName(typ), schema.Field{Type: schema.Relation, To: schema.Names{typ}}, false, nil)
			if err != nil {
				return nil, err
			}
			pickers[typ] = rv
		}
		targets := map[string]menuTarget{}
		var counters []int
		for i, item := range items {
			typ, isRecord := strings.CutPrefix(item.Link, linkType)
			key := typ + "/" + item.Record
			if _, known := targets[key]; !known && isRecord && item.Record != "" {
				found, err := h.menuTargetOf(ctx, s, typ, item.Record)
				if err != nil {
					return nil, err
				}
				targets[key] = found
			}
			// The number of the item: 2.1 is the first one below the second.
			if item.Level >= len(counters) {
				counters = append(counters, 0)
			}
			level := min(item.Level, len(counters)-1)
			counters = counters[:level+1]
			counters[level]++
			number := make([]string, len(counters))
			for n, c := range counters {
				number[n] = strconv.Itoa(c)
			}
			place := strings.Join(number, ".")
			row := h.menuRowOf(f, name, items, i, pickers, targets[key])
			row.Title = place + " " + row.Title
			row.Open = slices.ContainsFunc(mv.Errors, func(msg string) bool { return strings.HasPrefix(msg, "item "+place+" ") })
			mv.Rows = append(mv.Rows, row)
		}
		out = append(out, mv)
	}
	return out, nil
}

// menuRowOf builds the inputs and buttons of one item.
func (h *handler) menuRowOf(f schema.Field, name string, items []menuItem, i int, pickers map[string]relationView, linked menuTarget) menuRow {
	item, idx := items[i], ":"+name+":"+strconv.Itoa(i)
	row := menuRow{
		Prefix: name + "." + strconv.Itoa(i), Level: item.Level, Link: item.Link, URL: item.URL, Note: linked.note,
		Remove: "remove" + idx, Insert: "after" + idx, Below: menuEnd(items, i) - i - 1,
	}
	for _, locale := range menuLanguages(f) {
		caption := "Label"
		if locale != "" {
			caption += " (" + locale + ")"
		}
		row.Labels = append(row.Labels, menuText{Name: menuLabelName(row.Prefix, locale), Caption: caption, Value: item.Labels[locale]})
	}
	row.Links = []menuLink{{Caption: "Nothing (a heading)"}, {Value: linkURL, Caption: "An address"}}
	for _, typ := range f.To {
		rv, link := pickers[typ], linkType+typ
		// A type the viewer may not read is offered only where it is already used.
		if rv.ReadOnly && item.Link != link {
			continue
		}
		rv.Name = row.Prefix + ".record." + typ
		if item.Link == link && item.Record != "" {
			rv.Picks = []pick{{ID: item.Record, Label: linked.label, Selected: true}}
		}
		row.Links = append(row.Links, menuLink{Value: link, Caption: h.typeName(typ), Picker: &rv})
	}
	row.Title = item.Labels[f.Locales.Default]
	to := item.URL
	if item.Record != "" {
		to = linked.label
	}
	switch {
	case row.Title == "" && to == "":
		row.Title = "New item"
	case row.Title == "":
		row.Title = to
	case to != "" && to != row.Title:
		row.Title += " → " + to
	}
	for _, m := range menuMoves {
		_, _, err := applyMenuOperation(f, items, m.op, i)
		row.Buttons = append(row.Buttons, menuButton{Op: m.op + idx, Sign: m.sign, Title: m.title, Disabled: err != nil})
	}
	return row
}

// menuRemoveLabel says how many items go with the one removed.
func menuRemoveLabel(below int) string {
	if below == 0 {
		return "Remove"
	}
	return "Remove with " + strconv.Itoa(below) + " below"
}

// showMenuItem moves the keyboard to the item a button acted on. A new item opens. A moved one keeps
// the button in reach, so that pressing it again moves the item on.
func (v *editorView) showMenuItem(field, kind string, idx int) {
	for m := range v.Menus {
		if v.Menus[m].Name != field || idx < 0 || idx >= len(v.Menus[m].Rows) {
			continue
		}
		row := &v.Menus[m].Rows[idx]
		used := slices.IndexFunc(menuMoves, func(move struct{ op, sign, title string }) bool { return move.op == kind })
		if used >= 0 && !row.Buttons[used].Disabled {
			row.Buttons[used].Focus = true
			continue
		}
		row.Open, row.Focus = used < 0, true
	}
}

// shownMenu writes a menu as indented lines for the comparison of versions.
func (h *handler) shownMenu(ctx context.Context, s session, f schema.Field, v any) string {
	var out strings.Builder
	for _, item := range menuItems(f, v) {
		var parts []string
		for _, locale := range menuLanguages(f) {
			if text := item.Labels[locale]; text != "" {
				parts = append(parts, text)
			}
		}
		line := strings.Join(parts, " / ")
		if typ, ok := strings.CutPrefix(item.Link, linkType); ok {
			line += " → " + h.referenceName(ctx, s, typ, item.Record)
		} else if item.Link == linkURL {
			line += " → " + item.URL
		}
		out.WriteString(strings.Repeat("— ", item.Level) + strings.TrimSpace(line) + "\n")
	}
	return out.String()
}

package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// structuredView is one group or blocks field of the record form.
type structuredView struct {
	Name       string
	Caption    string
	Kind       schema.FieldType
	Repeatable bool
	CanAdd     bool
	MaxItems   int
	ReadOnly   bool
	Blocks     []blockChoice
	Entries    []entryView
	Errors     []string
}

// blockChoice is one block type an entry may take.
type blockChoice struct{ Name, Caption string }

// entryView is one entry on the form. Its sub-fields are named <field>.<index>.<sub>.
type entryView struct {
	Index int
	Type  string
	// Title names the section while it is closed: its place, type and first words.
	Title string
	// Open shows its fields; Focus moves the keyboard to it after an operation.
	Open  bool
	Focus bool
	First bool
	Last  bool
	// Prefix names the entry's inputs: <field>.<index>. The operation values post to the operation route.
	Prefix string
	Up     string
	Down   string
	Remove string
	Copy   string
	Fields []editorField
}

// reference is the definition of a shown sub-field that names records, or nil for any other.
func reference(f schema.Field) *schema.Field {
	if f.Hidden || f.Type != schema.Relation && !f.IsMediaRef() {
		return nil
	}
	return &f
}

// storedEntries reads the entries of every group and blocks field of a record that the viewer may
// see, so the form can show them.
func storedEntries(coll schema.Collection, rules map[string]identity.FieldRule, data map[string]any) map[string][]entry {
	out := map[string][]entry{}
	for name, f := range coll.Fields {
		if !structuredKinds[f.Type] || rules[name] == identity.FieldHidden {
			continue
		}
		out[name] = entriesFrom(f, data[name])
	}
	return out
}

// formEntries reads the entries a form posted. A read-only field is not posted, so it keeps its
// stored entries; without a stored record it has none.
func formEntries(form url.Values, coll schema.Collection, rules map[string]identity.FieldRule, rec *content.Record) map[string][]entry {
	out := map[string][]entry{}
	for name, f := range structuredNames(coll, rules) {
		if rules[name] == identity.FieldReadOnly {
			if rec != nil {
				out[name] = entriesFrom(f, rec.Data[name])
			}
			continue
		}
		out[name] = parseEntries(form, name, f)
	}
	return out
}

// setStructured builds the group and blocks fields of the form from their entries. A validation
// error on one of those fields is shown on it. opPath is where the entry buttons post.
func (v *editorView) setStructured(coll schema.Collection, rules map[string]identity.FieldRule, entries map[string][]entry, verr *content.ValidationError, opPath string) {
	v.OpPath = opPath
	// Errors of one field of one entry go to that input; the others to the whole field.
	errs, placed := map[string][]string{}, map[string][]string{}
	if verr != nil {
		for _, fe := range verr.Errors {
			n := fe.Entry - 1
			if n >= 0 && n < len(entries[fe.Field]) {
				if sf, known := subFields(coll.Fields[fe.Field], entries[fe.Field][n].Type)[fe.Sub]; known && !sf.Hidden {
					at := fe.Field + "." + strconv.Itoa(n) + "." + fe.Sub
					placed[at] = append(placed[at], strings.TrimPrefix(strings.TrimPrefix(fe.Message, fmt.Sprintf("item %d ", fe.Entry)), "field "+fe.Sub+" "))
					continue
				}
			}
			errs[fe.Field] = append(errs[fe.Field], fe.Message)
		}
	}
	// The first refused section takes the keyboard.
	focused := false
	structured := structuredNames(coll, rules)
	for _, name := range coll.FieldNames() {
		if _, ok := structured[name]; !ok {
			continue
		}
		f := coll.Fields[name]
		sv := structuredView{
			Name: name, Caption: required(f.DisplayLabel(name), f), Kind: f.Type, Repeatable: f.Repeatable, MaxItems: f.MaxItems,
			ReadOnly: rules[name] == identity.FieldReadOnly, Errors: errs[name],
		}
		if f.Type == schema.Blocks {
			for _, b := range f.BlockNames() {
				sv.Blocks = append(sv.Blocks, blockChoice{Name: b, Caption: f.Blocks[b].DisplayLabel(b)})
			}
		}
		list := entries[name]
		sv.CanAdd = f.Repeatable && !sv.ReadOnly && (f.MaxItems == 0 || len(list) < f.MaxItems)
		if !f.Repeatable && len(list) == 0 {
			list = []entry{{Values: map[string]string{}}}
		}
		for i, e := range list {
			idx := strconv.Itoa(i)
			ev := entryView{
				Index: i, Type: e.Type, First: i == 0, Last: i == len(list)-1,
				// A long page starts closed. One section, or a refused field, starts open.
				Open:   len(list) == 1 || len(errs[name]) > 0,
				Prefix: name + "." + idx,
				Up:     "up:" + name + ":" + idx,
				Down:   "down:" + name + ":" + idx,
				Remove: "remove:" + name + ":" + idx,
				Copy:   "copy:" + name + ":" + idx,
			}
			holder := f
			if f.Type == schema.Blocks {
				holder = f.Blocks[e.Type]
			}
			for _, sub := range holder.FieldNames() {
				sf := holder.Fields[sub]
				ev.Fields = append(ev.Fields, editorField{
					Name:      name + "." + strconv.Itoa(i) + "." + sub,
					Caption:   required(sf.DisplayLabel(sub), sf),
					Errors:    placed[name+"."+idx+"."+sub],
					Help:      sf.Help,
					Kind:      sf.Type,
					Table:     sf,
					InputType: inputType(sf.Type),
					Value:     e.Values[sub],
					Checked:   e.Values[sub] == "on",
					Options:   sf.Options,
					Multiple:  sf.Multiple,
					ReadOnly:  sv.ReadOnly,
					Ref:       reference(sf),
					Hidden:    sf.Hidden,
				})
			}
			// A group that holds one object is not a numbered section.
			if f.Repeatable {
				ev.Title = entryTitle(f, e, i)
			}
			wrong := 0
			for _, field := range ev.Fields {
				wrong += len(field.Errors)
			}
			if wrong > 0 {
				if f.Repeatable {
					ev.Title += fmt.Sprintf(" (%d %s)", wrong, plural(wrong, "error", "errors"))
				}
				ev.Open, ev.Focus, focused = true, !focused, true
			}
			sv.Entries = append(sv.Entries, ev)
		}
		v.Structured = append(v.Structured, sv)
	}
}

// errorLink points from the top of the form to a refused field.
type errorLink struct{ Href, Text string }

// errorLinks lists every error shown on a field, in the order of the form.
func (v editorView) errorLinks() []errorLink {
	var out []errorLink
	add := func(name, caption string, messages []string) {
		for _, msg := range messages {
			out = append(out, errorLink{"#field-" + name, caption + ": " + msg})
		}
	}
	for _, name := range slices.Concat(v.Main, v.Side, v.Search) {
		for _, f := range v.Fields {
			if f.Name == name {
				add(name, f.Caption, f.Errors)
			}
		}
		for _, r := range v.Relations {
			if r.Name == name {
				add(name, r.Caption, r.Errors)
			}
		}
		for _, m := range v.Menus {
			if m.Name == name {
				add(name, m.Caption, m.Errors)
			}
		}
		for _, sv := range v.Structured {
			if sv.Name != name {
				continue
			}
			add(name, sv.Caption, sv.Errors)
			for _, e := range sv.Entries {
				section, _, _ := strings.Cut(e.Title, ":")
				section, _, _ = strings.Cut(section, " (")
				where := sv.Caption + ", "
				if section != "" {
					where += section + ", "
				}
				for _, f := range e.Fields {
					add(f.Name, where+f.Caption, f.Errors)
				}
			}
		}
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// entryTitle names a section by its place, its block type and the first words written in it.
func entryTitle(f schema.Field, e entry, i int) string {
	holder, kind := f, "Item"
	if f.Type == schema.Blocks {
		holder = f.Blocks[e.Type]
		kind = holder.DisplayLabel(e.Type)
	}
	title := strconv.Itoa(i+1) + ". " + kind
	for _, sub := range holder.FieldNames() {
		if holder.Fields[sub].Hidden {
			continue
		}
		switch holder.Fields[sub].Type {
		case schema.Text, schema.Textarea, schema.Select, schema.Email, schema.URL:
		default:
			continue
		}
		shown := e.Values[sub]
		if holder.Fields[sub].Type == schema.Select {
			shown = holder.Fields[sub].Options.Label(shown)
		}
		if words := []rune(strings.TrimSpace(shown)); len(words) > 0 {
			if len(words) > 60 {
				words = append(words[:60], '…')
			}
			return title + ": " + string(words)
		}
	}
	return title
}

// openEntry shows the section an operation acted on and moves the keyboard to it.
func (v *editorView) openEntry(field string, idx int) {
	for i := range v.Structured {
		if v.Structured[i].Name != field || idx < 0 || idx >= len(v.Structured[i].Entries) {
			continue
		}
		e := &v.Structured[i].Entries[idx]
		e.Open, e.Focus = true, true
	}
}

// decorate adds what a saved record's page shows besides its fields: the status, the publish,
// discard, delete and duplicate controls. A record the viewer may not change is shown read-only.
func (h *handler) decorate(ctx context.Context, t target, typ, id string, rec content.Record, v *editorView) error {
	if typ == schema.MediaType {
		// Every editor of a saved media record shows its preview, including the one after a refused save (ADR 0029).
		p := previewOf(rec)
		v.Media = &p
	}
	canEdit, err := h.canAct(ctx, t, rec, identity.ActionUpdate)
	if err != nil {
		return err
	}
	canPublish, err := h.canAct(ctx, t, rec, identity.ActionPublish)
	if err != nil {
		return err
	}
	canDelete, err := h.canAct(ctx, t, rec, identity.ActionDelete)
	if err != nil {
		return err
	}
	canDuplicate, err := h.canCreate(ctx, t)
	if err != nil {
		return err
	}
	if t.coll.Singleton {
		// A singleton has exactly one record: it cannot be removed or copied.
		canDelete, canDuplicate = false, false
	}
	v.setStatus("/admin/"+typ+"/"+id, rec.Published, canPublish)
	v.setActions(typ, id, canEdit && rec.Published && unpublishedChanges(rec), canDelete, canDuplicate)
	if t.coll.Singleton {
		v.DeleteAction, v.DeleteLabel = "/admin/"+typ+"/"+id+"/delete", "Delete"
	}
	if t.coll.Singleton {
		v.DeleteAction, v.DeleteLabel = "/admin/"+typ+"/"+id+"/delete", "Delete"
	}
	v.PreviewHref = h.previewHref(t.coll, typ, id, rec)
	if h.data.NeedsApproval(typ) {
		canApprove, aerr := h.canAct(ctx, t, rec, identity.ActionApprove)
		if aerr != nil {
			return aerr
		}
		v.Review = reviewOf(rec, "/admin/"+typ+"/"+id+"/review", canEdit, canApprove)
	}
	if canEdit && len(translated(t.coll).Fields) > 0 {
		for _, locale := range h.data.TranslationLocales(typ) {
			v.Translations = append(v.Translations, translationLink{locale, "/admin/records/" + id + "/translations/" + locale})
		}
	}
	if canPublish {
		if v.DraftMedia, err = h.draftMedia(ctx, t.s, t.coll, rec); err != nil {
			return err
		}
	}
	// A published record with a draft file needs publishing too, though its own data is unchanged.
	if canPublish && rec.Published && (unpublishedChanges(rec) || len(v.DraftMedia) > 0) {
		v.Republish = "/admin/" + typ + "/" + id + "/publish"
	}
	if !canEdit {
		v.Saveable = false
		v.OpPath = ""
		for i := range v.Fields {
			v.Fields[i].ReadOnly = true
		}
		for i := range v.Structured {
			v.Structured[i].ReadOnly = true
			v.Structured[i].CanAdd = false
		}
		for i := range v.Menus {
			v.Menus[i].ReadOnly = true
		}
	}
	return nil
}

// editorOperation applies one operation to the form and shows the form again, unsaved. Entry
// operations add, copy, remove or move an entry of a group or blocks field. A saved record and a new one both use it.
// A refused operation keeps the form as posted and says why.
func (h *handler) editorOperation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	typ, id := r.PathValue("type"), r.PathValue("id")
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	kind, field, idx, ok := parseOperation(r.PostForm.Get("op"))
	if !ok {
		h.fail(w, r, typ, errMalformed)
		return
	}
	act := identity.ActionCreate
	if id != "" {
		act = identity.ActionUpdate
	}
	t, err := h.loadTarget(ctx, s, typ, act)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	var rec *content.Record
	var stored content.Record
	if id != "" {
		stored, err = h.recordOf(ctx, t, id)
		if err != nil {
			h.fail(w, r, typ, err)
			return
		}
		rec = &stored
	}
	posted, raw := formValues(r.PostForm, t.coll, t.rules)
	entries := formEntries(r.PostForm, t.coll, t.rules, rec)
	var refusal string
	// The section to show open afterwards.
	at, atIdx := "", -1
	var relErr *content.ValidationError
	switch kind {
	case "create":
		rel, ok := relationFields(t.coll, t.rules)[field]
		if !ok {
			h.fail(w, r, typ, errMalformed)
			return
		}
		relErr, err = h.createRelated(ctx, s, r.PostForm, field, rel, posted)
		if err != nil {
			h.fail(w, r, typ, err)
			return
		}
	case "refresh":
	default:
		if f, ok := editableFields(t.coll, t.rules)[field]; ok && f.Type == schema.Menu {
			next, shown, opErr := applyMenuOperation(f, menuItems(f, posted[field]), kind, idx)
			if errors.Is(opErr, errAtMaximum) {
				refusal = fmt.Sprintf("%s already has the maximum of %d items.", field, schema.MaxMenuItems)
			} else if opErr != nil {
				h.fail(w, r, typ, opErr)
				return
			}
			posted[field] = menuTree(f, next)
			at, atIdx = field, shown
			break
		}
		f, ok := structuredNames(t.coll, t.rules)[field]
		if !ok {
			h.fail(w, r, typ, errMalformed)
			return
		}
		var next []entry
		next, err = applyOperation(f, entries[field], kind, idx)
		switch {
		case errors.Is(err, errAtMaximum):
			refusal = fmt.Sprintf("%s already has the maximum of %d entries.", field, f.MaxItems)
		case errors.Is(err, errOnlyOne):
			refusal = fmt.Sprintf("%s holds one entry.", field)
		case err != nil:
			h.fail(w, r, typ, err)
			return
		}
		if err == nil {
			at = field
			switch op, _, _ := strings.Cut(kind, "."); op {
			case "add":
				atIdx = len(next) - 1
			case "copy", "down":
				atIdx = idx + 1
			case "up":
				atIdx = idx - 1
			}
		}
		entries[field] = next
	}

	heading, path, opPath := "New: "+h.typeName(typ), "/admin/"+typ+"/new", "/admin/"+typ+"/new/edit"
	var storedData map[string]any
	if rec != nil {
		heading, path, opPath = label(t.coll, stored, t.rules), "/admin/"+typ+"/"+id, "/admin/"+typ+"/"+id+"/edit"
		storedData = stored.Data
	}
	v := newEditorView(t.coll, t.rules, heading, path, s.csrf, raw, nil)
	v.setStructured(t.coll, t.rules, entries, nil, opPath)
	v.openEntry(at, atIdx)
	// The tab worked on stays in front.
	v.ActiveField = field
	// What an operation shows is not stored yet.
	v.Unsaved = true
	rels, err := h.formRelations(ctx, s, t, &v, posted, storedData, relErr)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	v.Relations = rels
	v.showMenuItem(at, kind, atIdx)
	if rec != nil {
		// Redrawing the form does not make it newer.
		v.Revision = r.PostForm.Get("revision")
		if err := h.decorate(ctx, t, typ, id, stored, &v); err != nil {
			h.fail(w, r, typ, err)
			return
		}
	}
	status := http.StatusOK
	if relErr != nil {
		status = http.StatusUnprocessableEntity
	}
	if refusal != "" {
		v.Problems = append(v.Problems, refusal)
		status = http.StatusUnprocessableEntity
	}
	h.page(w, r, status, typ, typ, editorBody(v))
}

// parseOperation reads "kind:field" or "kind:field:index".
func parseOperation(op string) (kind, field string, idx int, ok bool) {
	parts := strings.Split(op, ":")
	switch len(parts) {
	case 1:
		// refresh is the form's default button: pressing Enter in a field shows the form again
		// unsaved, and never saves or removes anything.
		if parts[0] == "refresh" {
			return "refresh", "", -1, true
		}
	case 2:
		return parts[0], parts[1], -1, parts[1] != ""
	case 3:
		n, err := strconv.Atoi(parts[2])
		if err != nil {
			return "", "", 0, false
		}
		return parts[0], parts[1], n, parts[1] != ""
	}
	return "", "", 0, false
}

// createRelated creates a record of the relation's target type from the inputs named
// <field>__new.<sub>, then selects it in posted. A refused record comes back as the save error
// for the field, and the selection is left as it was.
func (h *handler) createRelated(ctx context.Context, s session, form url.Values, field string, rel schema.Field, posted map[string]any) (*content.ValidationError, error) {
	tgt, err := h.loadTarget(ctx, s, rel.Target(), identity.ActionCreate)
	if err != nil {
		return nil, err
	}
	sub := url.Values{}
	prefix := field + "__new."
	for k, vs := range form {
		if rest, ok := strings.CutPrefix(k, prefix); ok {
			sub[rest] = vs
		}
	}
	data, _ := formValues(sub, tgt.coll, tgt.rules)
	// The inline form offers a few fields only; the others take their defaults.
	tgt.coll.ApplyDefaults(data)
	created, err := h.data.CreateOwned(ctx, rel.Target(), data, s.user.ID)
	var verr *content.ValidationError
	if errors.As(err, &verr) {
		out := &content.ValidationError{}
		for _, fe := range verr.Errors {
			out.Errors = append(out.Errors, schema.FieldError{Field: field, Message: "new " + rel.Target() + " " + fe.Field + " " + fe.Message})
		}
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", rel.Target(), err)
	}
	if rel.Multiple {
		posted[field] = distinctIDs(append(selectedIDs(posted[field]), created.ID))
	} else {
		posted[field] = created.ID
	}
	return nil, nil
}

// unpublishedChanges says whether the draft of a published record differs from what is public.
func unpublishedChanges(rec content.Record) bool {
	sameTranslations := len(rec.Translations) == 0 && len(rec.LiveTranslations) == 0 ||
		reflect.DeepEqual(rec.Translations, rec.LiveTranslations)
	return !sameTranslations || !reflect.DeepEqual(rec.Data, rec.Live)
}

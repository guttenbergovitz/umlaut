package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/embed"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/ui"
)

// editorKinds are the scalar field types this editor renders. Relation, group and blocks fields
// have their own editors and are handled beside these.
var editorKinds = map[schema.FieldType]bool{
	schema.Text: true, schema.Textarea: true, schema.RichText: true, schema.Table: true, schema.Slug: true, schema.Number: true,
	schema.Date: true, schema.Datetime: true, schema.Select: true, schema.Boolean: true,
	schema.Integer: true, schema.Email: true, schema.URL: true, schema.Video: true,
}

// datetimeLocal is the layout of an HTML datetime-local input. Values are taken as UTC.
const datetimeLocal = "2006-01-02T15:04"

// editorField is one input of the record form.
type editorField struct {
	Name      string
	Caption   string
	Kind      schema.FieldType
	InputType string
	Value     string
	Help      string
	Checked   bool
	Options   schema.Choices
	Multiple  bool
	ReadOnly  bool
	Errors    []string
	// Ref is set for a sub-field that names records; Relation is its picker.
	Ref      *schema.Field
	Relation *relationView
	// Hidden is a sub-field the model keeps off the form: only its value travels, as hidden input.
	Hidden bool
	// Table holds the options of a table field.
	Table schema.Field
}

// translationLink leads to the translation form of one locale.
type translationLink struct{ Locale, Href string }

// chosen says whether an option of a multiple select is ticked.
func (f editorField) chosen(option string) bool {
	return slices.Contains(strings.Split(f.Value, "\n"), option)
}

// toolbar keeps a table field to what its cells may hold; rich text has every button.
func toolbar(f editorField) []struct{ Action, Label, Title string } {
	if f.Kind != schema.Table {
		return richButtons
	}
	allowed := []string{"bold", "italic", "table"}
	if slices.Contains(f.Table.Cells, "link") {
		allowed = append(allowed, "link")
	}
	return slices.DeleteFunc(slices.Clone(richButtons), func(b struct{ Action, Label, Title string }) bool {
		return !slices.Contains(allowed, b.Action)
	})
}

// tableBar drops the header switches for a table field, whose header placement the model fixes.
func tableBar(f editorField) []struct{ Action, Label string } {
	if f.Kind != schema.Table {
		return tableButtons
	}
	return slices.DeleteFunc(slices.Clone(tableButtons), func(b struct{ Action, Label string }) bool {
		return b.Action == "headerRow" || b.Action == "headerColumn"
	})
}

// richButtons are the controls of the rich text toolbar; Action is what richtext.js handles.
var richButtons = []struct{ Action, Label, Title string }{
	{"bold", "B", "Bold"},
	{"italic", "I", "Italic"},
	{"h2", "H2", "Heading 2"},
	{"h3", "H3", "Heading 3"},
	{"h4", "H4", "Heading 4"},
	{"bulletList", "List", "Bulleted list"},
	{"orderedList", "1. List", "Numbered list"},
	{"blockquote", "Quote", "Quote"},
	{"link", "Link", "Link"},
	{"image", "Image", "Image"},
	{"table", "Table", "Table"},
	{"video", "Video", "YouTube or Vimeo video"},
	{"map", "Map", "Google Maps or OpenStreetMap"},
	{"moveUp", "↑", "Move block up"},
	{"moveDown", "↓", "Move block down"},
}

// tableButtons act on the table the cursor is in; the editor shows them only there.
var tableButtons = []struct{ Action, Label string }{
	{"rowAdd", "Add row"},
	{"columnAdd", "Add column"},
	{"rowDelete", "Delete row"},
	{"columnDelete", "Delete column"},
	{"headerRow", "Header row"},
	{"headerColumn", "Header column"},
	{"tableDelete", "Delete table"},
}

// editorView is the record form.
type editorView struct {
	Heading string
	Path    string
	CSRF    string
	Fields  []editorField
	// Main, Side and Search name the fields of the form's three places, in the order shown.
	Main, Side, Search []string
	// TabOf names the tab of each main field that has one, Needed the required ones, and ActiveField
	// the field last worked on.
	TabOf       map[string]string
	Needed      map[string]bool
	ActiveField string
	// SectionOf names the section of each main field that has one.
	SectionOf map[string]string
	// Revision is the draft revision the form shows; a save from an older one is refused.
	Revision string
	// Structured holds the group and blocks fields; OpPath is where their entry buttons post.
	Structured []structuredView
	// Relations holds the relation pickers of the form.
	Relations []relationView
	// Menus holds the menu fields (ADR 0077).
	Menus []menuView
	// Drawer marks a form shown in the related-record drawer (ADR 0025).
	Drawer bool
	OpPath string
	// Media is the preview of a saved media record; nil for other types (ADR 0029).
	Media *mediaPreviewView
	// SEO is a search-engine snippet preview shown when a collection declares seo: true.
	SEO      *seoPreviewView
	Problems []string
	// Notice tells the viewer why the last action did less than asked.
	Notice string
	// ShowStatus and the fields after it are set for a saved record: its status and the control that
	// changes it, when the viewer may publish.
	ShowStatus    bool
	Published     bool
	CanPublish    bool
	PublishAction string
	PublishLabel  string
	// Review is set for a type that asks for approval.
	Review        *reviewView
	CanDiscard    bool
	DiscardAction string
	CanDelete     bool
	DeleteAction  string
	DeleteLabel   string
	CanDuplicate  bool
	DuplicateHref string
	RevisionsHref string
	UsageHref     string
	ScheduleHref  string
	// APIHref is where the public API serves this record.
	APIHref string
	// Translations links to the translation forms of the record. Republish is set when a published
	// record has saved changes the public does not see yet.
	Translations []translationLink
	Republish    string
	// DraftMedia are the unpublished files the record shows, offered for publishing with it.
	DraftMedia []pick
	// PreviewHref links a draft to its signed preview; empty when previews are off or the record is live.
	PreviewHref string
	// Saveable is false when the viewer may read a record but not change it; the fields are then
	// read-only and the save button is left out.
	Saveable bool
	// Unsaved marks a form that differs from the stored record, so Save stays available.
	Unsaved bool
}

// newRecordForm shows an empty form for a new record of a type.
//
// With ?from=<id> the form starts as a copy of that record, the way a duplicate does. Slug fields
// are left empty, so the copy gets its own slug.
func (h *handler) newRecordForm(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ := r.PathValue("type")
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionCreate)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if t.coll.Singleton {
		// Only an existing record is somewhere else to go; toSingleton leads back here without one.
		if _, err := h.data.Singleton(r.Context(), typ); !errors.Is(err, content.ErrNotFound) {
			h.toSingleton(w, r, typ)
			return
		}
	}
	var raw map[string]string
	var entries map[string][]entry
	var verr *content.ValidationError
	var sourceData map[string]any
	if from := r.URL.Query().Get("from"); from != "" {
		source, err := h.loadTarget(r.Context(), s, typ, identity.ActionRead)
		if err != nil {
			h.fail(w, r, typ, err)
			return
		}
		rec, err := h.recordOf(r.Context(), source, from)
		if err != nil {
			h.fail(w, r, typ, err)
			return
		}
		rec.Data = copiedData(t.coll, rec.Data)
		raw = duplicateValues(t.coll, rec)
		entries = storedEntries(t.coll, t.rules, rec.Data)
		sourceData = rec.Data
	} else {
		raw = defaultValues(t.coll)
	}
	v := newEditorView(t.coll, t.rules, "New: "+h.typeName(typ), "/admin/"+typ+"/new", s.csrf, raw, verr)
	v.setStructured(t.coll, t.rules, entries, verr, "/admin/"+typ+"/new/edit")
	rels, relErr := h.formRelations(r.Context(), s, t, &v, sourceData, nil, verr)
	if relErr != nil {
		h.fail(w, r, typ, relErr)
		return
	}
	v.Relations = rels
	h.page(w, r, http.StatusOK, typ, typ, editorBody(v))
}

// copiedData is a record's data for a copy. A read_only field takes its default, as in any new record:
// its value was not written here and belongs to the source.
func copiedData(coll schema.Collection, data map[string]any) map[string]any {
	out, defaults := maps.Clone(data), map[string]any{}
	coll.ApplyDefaults(defaults)
	for name, f := range coll.Fields {
		if !f.ReadOnly {
			continue
		}
		delete(out, name)
		if v, ok := defaults[name]; ok {
			out[name] = v
		}
	}
	return out
}

// duplicateValues is the text of a record's fields for a copy: every field but slugs, which must
// be unique.
func duplicateValues(coll schema.Collection, rec content.Record) map[string]string {
	out := recordValues(coll, rec)
	for name, f := range coll.Fields {
		if f.Type == schema.Slug {
			delete(out, name)
		}
	}
	return out
}

// createRecord saves a new record owned by the viewer, or shows the form again with the errors.
func (h *handler) createRecord(w http.ResponseWriter, r *http.Request) {
	h.saveNew(w, r, false)
}

// saveNew creates a record from the full form or from the related-record drawer (ADR 0025). The
// drawer answers with the record's id, label and status, or with the form and its errors.
func (h *handler) saveNew(w http.ResponseWriter, r *http.Request, fragment bool) {
	s := sessionFrom(r.Context())
	typ := r.PathValue("type")
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionCreate)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	data, raw := formValues(r.PostForm, t.coll, t.rules)
	h.describeVideos(r.Context(), t.coll.Fields, data, nil)
	// A field the form does not offer takes its default; one the editor cleared stays clear.
	offered, defaults := editableFields(t.coll, t.rules), map[string]any{}
	t.coll.ApplyDefaults(defaults)
	for name, v := range defaults {
		if _, ok := offered[name]; !ok {
			data[name] = v
		}
	}
	var rec content.Record
	problems, err := h.chooseRelations(r.Context(), s, t.coll, t.rules, data, nil)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if len(problems) > 0 {
		err = &content.ValidationError{Errors: problems}
	} else {
		rec, err = h.data.CreateOwned(r.Context(), typ, data, s.user.ID)
	}
	var verr *content.ValidationError
	if errors.As(err, &verr) {
		newPath := "/admin/" + typ + "/new"
		if fragment {
			newPath = "/admin/" + typ + "/drawer/new"
		}
		v := newEditorView(t.coll, t.rules, "New: "+h.typeName(typ), newPath, s.csrf, raw, verr)
		v.setStructured(t.coll, t.rules, formEntries(r.PostForm, t.coll, t.rules, nil), verr, "/admin/"+typ+"/new/edit")
		rels, relErr := h.formRelations(r.Context(), s, t, &v, data, nil, verr)
		if relErr != nil {
			h.fail(w, r, typ, relErr)
			return
		}
		v.Relations = rels
		if fragment {
			v.Drawer = true
			render(w, r, http.StatusUnprocessableEntity, editorBody(v))
			return
		}
		h.page(w, r, http.StatusUnprocessableEntity, typ, typ, editorBody(v))
		return
	}
	if fragment && err == nil {
		writeSummary(w, rec, t)
		return
	}
	if errors.Is(err, content.ErrSingletonExists) {
		h.page(w, r, http.StatusConflict, typ, typ, ui.Alert(ui.AlertProps{Message: "This type already has its one record. Edit it instead."}))
		return
	}
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("create %s: %w", typ, err))
		return
	}
	http.Redirect(w, r, "/admin/"+typ+"/"+rec.ID, http.StatusSeeOther)
}

// recordForm shows a record for editing. A record the viewer may read but not change is shown with
// read-only fields and no save button.
func (h *handler) recordForm(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ, id := r.PathValue("type"), r.PathValue("id")
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionRead)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	rec, err := h.recordOf(r.Context(), t, id)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if rec.DeletedAt != nil {
		http.Redirect(w, r, "/admin/"+typ+"/trash", http.StatusSeeOther)
		return
	}
	v := newEditorView(t.coll, t.rules, label(t.coll, rec, t.rules), "/admin/"+typ+"/"+id, s.csrf, recordValues(t.coll, rec), nil)
	v.setStructured(t.coll, t.rules, storedEntries(t.coll, t.rules, rec.Data), nil, "/admin/"+typ+"/"+id+"/edit")
	rels, relErr := h.formRelations(r.Context(), s, t, &v, rec.Data, rec.Data, nil)
	if relErr != nil {
		h.fail(w, r, typ, relErr)
		return
	}
	v.Relations = rels
	v.Notice = heldNotices[r.URL.Query().Get("held")]
	v.Revision = h.draftRevision(r.Context(), typ, id)
	if err := h.decorate(r.Context(), t, typ, id, rec, &v); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	h.page(w, r, http.StatusOK, typ, typ, editorBody(v))
}

// updateRecord saves the editable fields of a record. Hidden and read-only fields keep their stored
// values, so a form cannot change what the viewer may not see or edit.
func (h *handler) updateRecord(w http.ResponseWriter, r *http.Request) {
	h.saveRecord(w, r, r.PathValue("type"), r.PathValue("id"), false)
}

// saveRecord saves the editable fields of a record, either from the full editor (a redirect back to
// the record) or from the drawer (a summary, or the form fragment again).
func (h *handler) saveRecord(w http.ResponseWriter, r *http.Request, typ, id string, fragment bool) {
	s := sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionUpdate)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	rec, err := h.recordOf(r.Context(), t, id)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	submitted, raw := formValues(r.PostForm, t.coll, t.rules)
	merged := maps.Clone(rec.Data)
	if merged == nil {
		merged = map[string]any{}
	}
	for name := range editableFields(t.coll, t.rules) {
		if v, ok := submitted[name]; ok {
			merged[name] = v
		} else {
			delete(merged, name)
		}
	}
	problems, err := h.chooseRelations(r.Context(), s, t.coll, t.rules, submitted, rec.Data)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	var saved content.Record
	if len(problems) > 0 {
		err = &content.ValidationError{Errors: problems}
	} else {
		h.describeVideos(r.Context(), t.coll.Fields, merged, rec.Data)
		saved, err = h.data.Update(expectFormRevision(r.Context(), r.PostForm), typ, id, merged)
	}
	var verr *content.ValidationError
	// A stale save shows the form again, as a refused one does, with what was typed.
	revision, status := r.PostForm.Get("revision"), http.StatusUnprocessableEntity
	notice := ""
	if stale(err) {
		revision, status, notice = h.draftRevision(r.Context(), typ, id), http.StatusConflict, staleMessage
		verr = &content.ValidationError{}
	}
	if verr != nil || errors.As(err, &verr) {
		formPath := "/admin/" + typ + "/" + id
		if fragment {
			formPath = drawerPath(id)
		}
		v := newEditorView(t.coll, t.rules, label(t.coll, rec, t.rules), formPath, s.csrf, raw, verr)
		v.setStructured(t.coll, t.rules, formEntries(r.PostForm, t.coll, t.rules, &rec), verr, "/admin/"+typ+"/"+id+"/edit")
		rels, relErr := h.formRelations(r.Context(), s, t, &v, submitted, rec.Data, verr)
		if relErr != nil {
			h.fail(w, r, typ, relErr)
			return
		}
		v.Relations = rels
		v.Revision = revision
		v.Notice = notice
		if fragment {
			v.Drawer = true
			render(w, r, status, editorBody(v))
			return
		}
		h.page(w, r, status, typ, typ, editorBody(v))
		return
	}
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("update %s/%s: %w", typ, id, err))
		return
	}
	if fragment {
		writeSummary(w, saved, t)
		return
	}
	if !fragment && r.PostForm.Get("then") == "publish" {
		h.publishSaved(w, r, s, typ, id)
		return
	}
	http.Redirect(w, r, "/admin/"+typ+"/"+id, http.StatusSeeOther)
}

// defaultValues is what a new form shows before the editor touches it.
func defaultValues(coll schema.Collection) map[string]string {
	data := map[string]any{}
	coll.ApplyDefaults(data)
	return recordValues(coll, content.Record{Data: data})
}

// editableFields names the fields of a type the viewer may write.
func editableFields(coll schema.Collection, rules map[string]identity.FieldRule) map[string]schema.Field {
	out := map[string]schema.Field{}
	for name, f := range coll.Fields {
		editable := editorKinds[f.Type] || structuredKinds[f.Type] || f.Type == schema.Menu || f.Type == schema.Relation || f.IsMediaRef()
		if editable && !f.Hidden && rules[name] != identity.FieldReadOnly && rules[name] != identity.FieldHidden {
			out[name] = f
		}
	}
	return out
}

// formValues turns a form into record data for the editable fields, and keeps the raw text for
// showing the form again. Omitted text fields are left out of the data, which clears them.
func formValues(form url.Values, coll schema.Collection, rules map[string]identity.FieldRule) (map[string]any, map[string]string) {
	data := map[string]any{}
	raw := map[string]string{}
	for name, f := range editableFields(coll, rules) {
		if f.Type == schema.Relation || f.IsMediaRef() {
			// A multiple relation always posts a list, so an empty list clears it.
			if f.Multiple {
				data[name] = distinctIDs(form[name])
			} else if id := form.Get(name); id != "" {
				data[name] = id
			}
			continue
		}
		if f.Type == schema.Menu {
			if items := parseMenu(form, name, f); len(items) > 0 {
				data[name] = menuTree(f, items)
			}
			continue
		}
		if structuredKinds[f.Type] {
			if v := entriesData(f, parseEntries(form, name, f)); v != nil {
				data[name] = v
			}
			continue
		}
		if f.Type == schema.Boolean {
			if form.Has(name + "_present") {
				data[name] = form.Has(name)
			}
			if form.Has(name) {
				raw[name] = "on"
			}
			continue
		}
		if f.Type == schema.Select && f.Multiple {
			// Always a list, so unticking every box clears the field.
			chosen := []any{}
			for _, v := range form[name] {
				chosen = append(chosen, v)
			}
			data[name] = chosen
			raw[name] = strings.Join(form[name], "\n")
			continue
		}
		s := form.Get(name)
		raw[name] = s
		if s == "" {
			continue
		}
		data[name] = typedValue(f.Type, s)
	}
	return data, raw
}

// typedValue converts form text to the value the schema expects. A value that does not parse is
// kept as text, so the schema reports it as an error on the field.
func typedValue(kind schema.FieldType, s string) any {
	switch kind {
	case schema.Number, schema.Integer:
		if n, err := strconv.ParseFloat(s, 64); err == nil {
			return n
		}
	case schema.Datetime:
		if t, err := time.ParseInLocation(datetimeLocal, s, time.UTC); err == nil {
			return t.Format(time.RFC3339)
		}
	case schema.Video:
		if v, ok := embed.Parse(s); ok && !v.IsMap() {
			value := map[string]any{"provider": v.Provider, "id": v.ID}
			if v.Hash != "" {
				value["hash"] = v.Hash
			}
			return value
		}
	case schema.RichText, schema.Table:
		var doc map[string]any
		if err := json.Unmarshal([]byte(s), &doc); err == nil {
			return doc
		}
	}
	return s
}

// recordValues shows stored values as form text, for the editable fields.
func recordValues(coll schema.Collection, rec content.Record) map[string]string {
	out := map[string]string{}
	for name, f := range coll.Fields {
		if structuredKinds[f.Type] || f.Type == schema.Menu {
			continue
		}
		v, ok := rec.Data[name]
		if !ok {
			continue
		}
		if raw := rawValue(f.Type, v); raw != "" {
			out[name] = raw
		}
	}
	return out
}

// seoPreviewView holds the values displayed in the search-engine snippet preview card.
type seoPreviewView struct {
	Title       string
	URL         string
	Description string
	NoIndex     bool
}

func buildSEOPreview(coll schema.Collection, raw map[string]string) *seoPreviewView {
	if !coll.SEO {
		return nil
	}
	title := raw["seo_title"]
	if title == "" {
		title = raw["title"]
	}
	urlText := raw["seo_canonical"]
	if urlText == "" {
		if slug := raw["slug"]; slug != "" {
			urlText = "/" + slug
		} else {
			urlText = "/"
		}
	}
	return &seoPreviewView{
		Title:       title,
		URL:         urlText,
		Description: raw["seo_description"],
		NoIndex:     raw["seo_noindex"] == "on",
	}
}

// searchFields are the fields of the SEO preset, grouped apart from the content.
var searchFields = []string{"seo_title", "seo_description", "seo_canonical", "seo_noindex"}

// arrange decides where each field shows. A name with nothing to show renders nothing.
func (v *editorView) arrange(coll schema.Collection) {
	for _, name := range coll.FieldNames() {
		switch {
		case coll.SEO && slices.Contains(searchFields, name):
		case coll.Fields[name].Placement == "sidebar":
			v.Side = append(v.Side, name)
		default:
			v.Main = append(v.Main, name)
			if section := coll.Fields[name].Section; section != "" {
				if v.SectionOf == nil {
					v.SectionOf = map[string]string{}
				}
				v.SectionOf[name] = section
			}
			if tab := coll.Fields[name].Tab; tab != "" {
				if v.TabOf == nil {
					v.TabOf, v.Needed = map[string]string{}, map[string]bool{}
				}
				v.TabOf[name] = tab
			}
		}
	}
	if coll.SEO {
		v.Search = searchFields
	}
	if v.TabOf != nil {
		for _, name := range v.Main {
			v.Needed[name] = coll.Fields[name].Required
		}
	}
}

// editorSegment is a run of neighbouring fields of one section, or a single field outside any.
type editorSegment struct {
	Section string
	Names   []string
}

// segments splits the names into the sections shown as boxes.
func (v editorView) segments(names []string) []editorSegment {
	var out []editorSegment
	for _, name := range names {
		section := v.SectionOf[name]
		if last := len(out) - 1; section != "" && last >= 0 && out[last].Section == section {
			out[last].Names = append(out[last].Names, name)
			continue
		}
		out = append(out, editorSegment{Section: section, Names: []string{name}})
	}
	return out
}

// searchOpen opens the search section when one of its fields was refused.
func (v editorView) searchOpen() bool {
	return slices.ContainsFunc(v.Fields, func(f editorField) bool {
		return len(f.Errors) > 0 && slices.Contains(v.Search, f.Name)
	})
}

// publishState is what the publishing script reads; a clean published record has nothing to save
// or publish until a field changes.
func (v editorView) publishState() string {
	switch {
	case v.Republish != "":
		return "changed"
	case v.Published:
		return "published"
	}
	return "draft"
}

// publishButton labels the card's main action, or is empty when there is nothing to publish. A
// published record offers it too: the script shows it once a field changes.
func (v editorView) publishButton() string {
	// With approval, only the approved draft can be published, as saved.
	if v.Review != nil && (v.Review.State != content.ReviewApproved || v.Published && v.Republish == "") {
		return ""
	}
	switch {
	case v.Republish != "", v.CanPublish && v.Published && v.Saveable && !v.Drawer:
		return "Publish changes"
	case v.CanPublish && !v.Published:
		return v.PublishLabel
	}
	return ""
}

// publishForm names the form the button posts when the record form is not saved with it.
func (v editorView) publishForm() string {
	if v.Republish != "" {
		return "republish-form"
	}
	return "publish-form"
}

// formID names a form of the publish card; the drawer's must not collide with the page's.
func (v editorView) formID(name string) string {
	if v.Drawer {
		return "drawer-" + name
	}
	return name
}

// required marks the caption of a field a record cannot be saved without. A box is never required:
// unticked is a value.
func required(caption string, f schema.Field) string {
	if f.Required && f.Type != schema.Boolean && !strings.HasSuffix(caption, " (required)") {
		return caption + " (required)"
	}
	return caption
}

// newEditorView builds the form. raw holds the text to show per field; errs carries a validation
// error, whose messages go on their fields or, when a field is unknown, above the form.
func newEditorView(coll schema.Collection, rules map[string]identity.FieldRule, heading, path, csrf string, raw map[string]string, verr *content.ValidationError) editorView {
	byField := map[string][]string{}
	var problems []string
	if verr != nil {
		for _, fe := range verr.Errors {
			if _, ok := coll.Fields[fe.Field]; ok {
				byField[fe.Field] = append(byField[fe.Field], fe.Message)
			} else {
				problems = append(problems, fe.Field+": "+fe.Message)
			}
		}
	}
	v := editorView{Heading: heading, Path: path, CSRF: csrf, Problems: problems, Saveable: true, Unsaved: verr != nil, SEO: buildSEOPreview(coll, raw)}
	v.arrange(coll)
	for _, name := range coll.FieldNames() {
		f := coll.Fields[name]
		if !editorKinds[f.Type] || f.Hidden || rules[name] == identity.FieldHidden {
			continue
		}
		v.Fields = append(v.Fields, editorField{
			Name:      name,
			Caption:   required(f.DisplayLabel(name), f),
			Kind:      f.Type,
			InputType: inputType(f.Type),
			Value:     raw[name],
			Help:      f.Help,
			Checked:   raw[name] == "on",
			Options:   f.Options,
			Multiple:  f.Multiple,
			ReadOnly:  rules[name] == identity.FieldReadOnly,
			Errors:    byField[name],
			Table:     f,
		})
	}
	return v
}

func inputType(kind schema.FieldType) string {
	switch kind {
	case schema.Integer:
		return "number"
	case schema.Email:
		return "email"
	case schema.URL, schema.Video:
		return "url"
	case schema.Date:
		return "date"
	case schema.Datetime:
		return "datetime-local"
	default:
		return "text"
	}
}

// setStatus fills in the status and publish control of a saved record. The control posts to the
// publish route when the record is a draft and to the unpublish route when it is live.
func (v *editorView) setStatus(recordPath string, published, canPublish bool) {
	v.ShowStatus = true
	v.Published = published
	v.CanPublish = canPublish
	v.PublishAction, v.PublishLabel = recordPath+"/publish", "Publish"
	if published {
		v.PublishAction, v.PublishLabel = recordPath+"/unpublish", "Unpublish"
	}
}

// setActions fills in the record's other controls: discard changes (needs update), delete, and
// duplicate (needs create).
func (v *editorView) setActions(typ, id string, canDiscard, canDelete, canDuplicate bool) {
	recordPath := "/admin/" + typ + "/" + id
	v.CanDiscard = canDiscard
	v.DiscardAction = recordPath + "/discard"
	v.CanDelete = canDelete
	v.DeleteAction, v.DeleteLabel = recordPath+"/trash", "Move to trash"
	v.CanDuplicate = canDuplicate
	v.DuplicateHref = "/admin/" + typ + "/new?from=" + url.QueryEscape(id)
	v.RevisionsHref = recordPath + "/revisions"
	v.UsageHref = "/admin/records/" + id + "/usage"
	v.ScheduleHref = "/admin/records/" + id + "/schedule"
	v.APIHref = "/api/v1/" + typ + "/" + id
}

// canCreate says whether the viewer may create records of the target type.
func (h *handler) canCreate(ctx context.Context, t target) (bool, error) {
	scope, err := h.accounts.Scope(ctx, t.s.user, t.typ, identity.ActionCreate)
	if err != nil {
		return false, fmt.Errorf("create scope of %s: %w", t.typ, err)
	}
	return scope != identity.ScopeNone, nil
}

// toSingleton sends a request for a singleton type to its one record, or to the create form when
// the record does not exist yet.
func (h *handler) toSingleton(w http.ResponseWriter, r *http.Request, typ string) {
	rec, err := h.data.Singleton(r.Context(), typ)
	switch {
	case errors.Is(err, content.ErrNotFound):
		http.Redirect(w, r, "/admin/"+typ+"/new", http.StatusSeeOther)
	case err != nil:
		h.fail(w, r, typ, fmt.Errorf("singleton %s: %w", typ, err))
	default:
		http.Redirect(w, r, "/admin/"+typ+"/"+rec.ID, http.StatusSeeOther)
	}
}

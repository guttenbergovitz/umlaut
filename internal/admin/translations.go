package admin

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/richtext"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// translatableKinds are the field types the translation form edits. Slugs, choices, structured
// fields and references keep their stored translation untouched.
var translatableKinds = map[schema.FieldType]bool{
	schema.Text: true, schema.Textarea: true, schema.RichText: true, schema.Table: true,
	schema.Number: true, schema.Date: true, schema.Datetime: true,
	schema.Integer: true, schema.Email: true, schema.URL: true,
}

// translationView is the form for one locale of a record.
type translationView struct {
	Locale     string
	RecordHref string
	Form       editorView
	// SiteHref opens the draft in the site in this locale; empty without a site address.
	SiteHref string
	// Originals holds the default-locale text of each field, and OriginalHTML that of rich text.
	Originals    map[string]string
	OriginalHTML map[string]string
}

// translated is the part of a collection the translation form edits.
func translated(coll schema.Collection) schema.Collection {
	fields := map[string]schema.Field{}
	for name, f := range coll.Fields {
		if f.Localized && !f.Hidden && translatableKinds[f.Type] {
			// An empty translation falls back to the default text, so nothing is required here.
			f.Required = false
			fields[name] = f
		}
	}
	coll.Fields, coll.SEO = fields, false
	return coll
}

// translationTarget loads the record for editing one of its translations.
func (h *handler) translationTarget(w http.ResponseWriter, r *http.Request, typ, id string) (target, content.Record, bool) {
	s := sessionFrom(r.Context())
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionUpdate)
	if err != nil {
		h.fail(w, r, typ, err)
		return target{}, content.Record{}, false
	}
	if h.data.Translatable(typ, r.PathValue("locale")) != nil {
		http.NotFound(w, r)
		return target{}, content.Record{}, false
	}
	rec, err := h.recordOf(r.Context(), t, id)
	if err != nil {
		h.fail(w, r, typ, err)
		return target{}, content.Record{}, false
	}
	return t, rec, true
}

func (h *handler) showTranslation(w http.ResponseWriter, r *http.Request, t target, rec content.Record, status int, raw map[string]string, verr *content.ValidationError) {
	coll, locale := translated(t.coll), r.PathValue("locale")
	if raw == nil {
		raw = recordValues(coll, content.Record{Data: rec.Translations[locale]})
	}
	recordHref := "/admin/" + t.typ + "/" + rec.ID
	v := translationView{
		Locale:     locale,
		RecordHref: recordHref,
		Form: newEditorView(coll, t.rules, label(t.coll, rec, t.rules)+" ("+locale+")",
			"/admin/records/"+rec.ID+"/translations/"+locale, t.s.csrf, raw, verr),
		Originals:    recordValues(coll, rec),
		OriginalHTML: map[string]string{},
	}
	if len(h.previewSecret) > 0 && h.siteTemplate(t.coll) != "" {
		v.SiteHref = "/admin/records/" + rec.ID + "/site-preview?locale=" + url.QueryEscape(locale)
	}
	for name, f := range coll.Fields {
		if !f.IsDocument() || rec.Data[name] == nil {
			continue
		}
		delete(v.Originals, name)
		// A document the renderer refuses is left out rather than shown unescaped.
		if html, err := richtext.RenderHTML(rec.Data[name]); err == nil && t.rules[name] != identity.FieldHidden {
			v.OriginalHTML[name] = html
		}
	}
	// A refused form keeps the revision it was opened at; a stale one takes the current revision, so
	// saving again replaces on purpose.
	v.Form.Revision = r.PostForm.Get("revision")
	if v.Form.Revision == "" || status == http.StatusConflict {
		v.Form.Revision = h.draftRevision(r.Context(), t.typ, rec.ID)
	}
	if status == http.StatusConflict {
		v.Form.Notice = staleMessage
	}
	h.page(w, r, status, t.typ, t.typ, translationBody(v))
}

func (h *handler) translationForm(w http.ResponseWriter, r *http.Request, typ, id string) {
	if t, rec, ok := h.translationTarget(w, r, typ, id); ok {
		h.showTranslation(w, r, t, rec, http.StatusOK, nil, nil)
	}
}

func (h *handler) saveTranslation(w http.ResponseWriter, r *http.Request, typ, id string) {
	s := sessionFrom(r.Context())
	locale := r.PathValue("locale")
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	t, rec, ok := h.translationTarget(w, r, typ, id)
	if !ok {
		return
	}
	coll := translated(t.coll)
	submitted, raw := formValues(r.PostForm, coll, t.rules)
	overlay := maps.Clone(rec.Translations[locale])
	if overlay == nil {
		overlay = map[string]any{}
	}
	for name := range editableFields(coll, t.rules) {
		delete(overlay, name)
		// An empty input means no translation, so the field falls back.
		if v, sent := submitted[name]; sent && !emptyDocument(v) {
			overlay[name] = v
		}
	}
	_, err := h.data.SetTranslation(expectFormRevision(r.Context(), r.PostForm), typ, id, locale, overlay)
	if stale(err) {
		h.showTranslation(w, r, t, rec, http.StatusConflict, raw, nil)
		return
	}
	var verr *content.ValidationError
	if errors.As(err, &verr) {
		h.showTranslation(w, r, t, rec, http.StatusUnprocessableEntity, raw, verr)
		return
	}
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("translate %s/%s: %w", typ, id, err))
		return
	}
	http.Redirect(w, r, "/admin/records/"+id+"/translations/"+locale, http.StatusSeeOther)
}

// emptyDocument says whether v is a rich text document the editor left empty: one bare paragraph.
func emptyDocument(v any) bool {
	doc, _ := v.(map[string]any)
	blocks, _ := doc["content"].([]any)
	if doc["type"] != "doc" || len(blocks) != 1 {
		return false
	}
	only, _ := blocks[0].(map[string]any)
	return only["type"] == "paragraph" && only["content"] == nil
}

package admin

import (
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/ui"
)

// editorKinds are the field types this editor renders. Textarea, relation, group and blocks
// fields are kept as they are when a record is saved; their editors come later.
var editorKinds = map[schema.FieldType]bool{
	schema.Text: true, schema.Slug: true, schema.Number: true, schema.Date: true,
	schema.Datetime: true, schema.Select: true, schema.Boolean: true,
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
	Checked   bool
	Options   []string
	ReadOnly  bool
	Errors    []string
}

// editorView is the record form.
type editorView struct {
	Heading  string
	Path     string
	CSRF     string
	Fields   []editorField
	Problems []string
	// Saveable is false when the viewer may read a record but not change it; the fields are then
	// read-only and the save button is left out.
	Saveable bool
}

// newRecordForm shows an empty form for a new record of a type.
func (h *handler) newRecordForm(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ := r.PathValue("type")
	coll, rules, ok := h.editorTarget(w, r, typ, identity.ActionCreate)
	if !ok {
		return
	}
	v := newEditorView(coll, rules, "New "+typ, "/admin/"+typ+"/new", s.csrf, nil, nil)
	h.page(w, r, http.StatusOK, typ, typ, editorBody(v)) //nolint:contextcheck // templ components take the request context at Render
}

// createRecord saves a new record owned by the viewer, or shows the form again with the errors.
func (h *handler) createRecord(w http.ResponseWriter, r *http.Request) {
	s, typ, coll, rules, ok := h.writeTarget(w, r, identity.ActionCreate)
	if !ok {
		return
	}
	data, raw := formValues(r.PostForm, coll, rules)
	rec, err := h.data.CreateOwned(r.Context(), typ, data, s.user.ID)
	var verr *content.ValidationError
	if errors.As(err, &verr) {
		v := newEditorView(coll, rules, "New "+typ, "/admin/"+typ+"/new", s.csrf, raw, verr)
		h.page(w, r, http.StatusUnprocessableEntity, typ, typ, editorBody(v)) //nolint:contextcheck // templ components take the request context at Render
		return
	}
	if err != nil {
		http.Error(w, "could not save the record", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/"+typ+"/"+rec.ID, http.StatusSeeOther)
}

// recordForm shows a record for editing.
func (h *handler) recordForm(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ, id := r.PathValue("type"), r.PathValue("id")
	coll, rules, ok := h.editorTarget(w, r, typ, identity.ActionRead)
	if !ok {
		return
	}
	rec, ok := h.ownedRecord(w, r, typ, id, identity.ActionRead)
	if !ok {
		return
	}
	canEdit, ok := h.canUpdate(w, r, typ, rec)
	if !ok {
		return
	}
	v := newEditorView(coll, rules, label(coll, rec, rules), "/admin/"+typ+"/"+id, s.csrf, recordValues(coll, rec), nil)
	if !canEdit {
		v.Saveable = false
		for i := range v.Fields {
			v.Fields[i].ReadOnly = true
		}
	}
	h.page(w, r, http.StatusOK, typ, typ, editorBody(v)) //nolint:contextcheck // templ components take the request context at Render
}

// updateRecord saves the editable fields of a record. Hidden and read-only fields keep their stored
// values, so a form cannot change what the viewer may not see or edit.
func (h *handler) updateRecord(w http.ResponseWriter, r *http.Request) {
	s, typ, coll, rules, ok := h.writeTarget(w, r, identity.ActionUpdate)
	if !ok {
		return
	}
	id := r.PathValue("id")
	rec, ok := h.ownedRecord(w, r, typ, id, identity.ActionUpdate)
	if !ok {
		return
	}
	submitted, raw := formValues(r.PostForm, coll, rules)
	merged := maps.Clone(rec.Data)
	if merged == nil {
		merged = map[string]any{}
	}
	for name := range editableFields(coll, rules) {
		if v, ok := submitted[name]; ok {
			merged[name] = v
		} else {
			delete(merged, name)
		}
	}
	_, err := h.data.Update(r.Context(), typ, id, merged)
	var verr *content.ValidationError
	if errors.As(err, &verr) {
		v := newEditorView(coll, rules, label(coll, rec, rules), "/admin/"+typ+"/"+id, s.csrf, raw, verr)
		h.page(w, r, http.StatusUnprocessableEntity, typ, typ, editorBody(v)) //nolint:contextcheck // templ components take the request context at Render
		return
	}
	if err != nil {
		http.Error(w, "could not save the record", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/"+typ+"/"+id, http.StatusSeeOther)
}

// editorTarget checks that the type exists and that the viewer's scope allows the action.
func (h *handler) editorTarget(w http.ResponseWriter, r *http.Request, typ string, act identity.Action) (schema.Collection, map[string]identity.FieldRule, bool) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	coll, err := h.data.Type(typ)
	if errors.Is(err, content.ErrUnknownType) {
		http.NotFound(w, r)
		return schema.Collection{}, nil, false
	}
	if err != nil {
		http.Error(w, "could not load the type", http.StatusInternalServerError)
		return schema.Collection{}, nil, false
	}
	scope, err := h.accounts.Scope(ctx, s.user, typ, act)
	if err != nil {
		http.Error(w, "could not check permissions", http.StatusInternalServerError)
		return schema.Collection{}, nil, false
	}
	if scope == identity.ScopeNone {
		h.page(w, r, http.StatusForbidden, typ, typ, ui.Alert(ui.AlertProps{Message: "Your role may not do this with this type."}))
		return schema.Collection{}, nil, false
	}
	rules, err := h.accounts.FieldRules(ctx, s.user, typ)
	if err != nil {
		http.Error(w, "could not check permissions", http.StatusInternalServerError)
		return schema.Collection{}, nil, false
	}
	return coll, rules, true
}

// writeTarget parses a form post, checks the CSRF token and the viewer's right to act on the type.
func (h *handler) writeTarget(w http.ResponseWriter, r *http.Request, act identity.Action) (session, string, schema.Collection, map[string]identity.FieldRule, bool) {
	s := sessionFrom(r.Context())
	if err := r.ParseForm(); err != nil {
		http.Error(w, "malformed form", http.StatusBadRequest)
		return s, "", schema.Collection{}, nil, false
	}
	if err := h.accounts.VerifyCSRF(r.Context(), s.token, r.PostForm.Get("csrf_token")); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return s, "", schema.Collection{}, nil, false
	}
	typ := r.PathValue("type")
	coll, rules, ok := h.editorTarget(w, r, typ, act)
	return s, typ, coll, rules, ok
}

// ownedRecord loads a record the viewer may act on. An own scope hides other people's records as
// not found, so their existence is not revealed.
func (h *handler) ownedRecord(w http.ResponseWriter, r *http.Request, typ, id string, act identity.Action) (content.Record, bool) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	rec, err := h.data.Get(ctx, typ, id, false)
	if errors.Is(err, content.ErrNotFound) {
		http.NotFound(w, r)
		return content.Record{}, false
	}
	if err != nil {
		http.Error(w, "could not load the record", http.StatusInternalServerError)
		return content.Record{}, false
	}
	scope, err := h.accounts.Scope(ctx, s.user, typ, act)
	if err != nil {
		http.Error(w, "could not check permissions", http.StatusInternalServerError)
		return content.Record{}, false
	}
	if scope == identity.ScopeOwn && rec.CreatedBy != s.user.ID {
		http.NotFound(w, r)
		return content.Record{}, false
	}
	return rec, true
}

// canUpdate says whether the viewer may change this record. Own scope needs the viewer to be the
// creator.
func (h *handler) canUpdate(w http.ResponseWriter, r *http.Request, typ string, rec content.Record) (bool, bool) {
	s := sessionFrom(r.Context())
	scope, err := h.accounts.Scope(r.Context(), s.user, typ, identity.ActionUpdate)
	if err != nil {
		http.Error(w, "could not check permissions", http.StatusInternalServerError)
		return false, false
	}
	return scope == identity.ScopeAll || (scope == identity.ScopeOwn && rec.CreatedBy == s.user.ID), true
}

// editableFields names the fields of a type the viewer may write.
func editableFields(coll schema.Collection, rules map[string]identity.FieldRule) map[string]schema.Field {
	out := map[string]schema.Field{}
	for name, f := range coll.Fields {
		if editorKinds[f.Type] && rules[name] != identity.FieldReadOnly && rules[name] != identity.FieldHidden {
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
		if f.Type == schema.Boolean {
			if form.Has(name + "_present") {
				data[name] = form.Has(name)
			}
			if form.Has(name) {
				raw[name] = "on"
			}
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
	case schema.Number:
		if n, err := strconv.ParseFloat(s, 64); err == nil {
			return n
		}
	case schema.Datetime:
		if t, err := time.ParseInLocation(datetimeLocal, s, time.UTC); err == nil {
			return t.Format(time.RFC3339)
		}
	}
	return s
}

// recordValues shows stored values as form text, for the editable fields.
func recordValues(coll schema.Collection, rec content.Record) map[string]string {
	out := map[string]string{}
	for name, f := range coll.Fields {
		v, ok := rec.Data[name]
		if !ok {
			continue
		}
		switch f.Type {
		case schema.Boolean:
			if b, _ := v.(bool); b {
				out[name] = "on"
			}
		case schema.Number:
			if n, ok := v.(float64); ok {
				out[name] = strconv.FormatFloat(n, 'f', -1, 64)
			}
		case schema.Datetime:
			if s, ok := v.(string); ok {
				if t, err := time.Parse(time.RFC3339, s); err == nil {
					out[name] = t.UTC().Format(datetimeLocal)
				}
			}
		default:
			if s, ok := v.(string); ok {
				out[name] = s
			}
		}
	}
	return out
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
	v := editorView{Heading: heading, Path: path, CSRF: csrf, Problems: problems, Saveable: true}
	names := slices.Sorted(maps.Keys(coll.Fields))
	for _, name := range names {
		f := coll.Fields[name]
		if !editorKinds[f.Type] || rules[name] == identity.FieldHidden {
			continue
		}
		v.Fields = append(v.Fields, editorField{
			Name:      name,
			Caption:   name,
			Kind:      f.Type,
			InputType: inputType(f.Type),
			Value:     raw[name],
			Checked:   raw[name] == "on",
			Options:   f.Options,
			ReadOnly:  rules[name] == identity.FieldReadOnly,
			Errors:    byField[name],
		})
	}
	return v
}

func inputType(kind schema.FieldType) string {
	switch kind {
	case schema.Date:
		return "date"
	case schema.Datetime:
		return "datetime-local"
	default:
		return "text"
	}
}

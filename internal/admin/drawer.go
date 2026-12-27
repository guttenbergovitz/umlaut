package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// The related-record drawer (ADR 0025). The vendored admin script opens a record by its ID alone, so
// a record route first finds the record's type among the types the viewer may read. The drawer shows
// the record's form as a fragment without the page shell; a save answers with the record's id, label
// and status, or with the form again and its field errors.

// drawerPath is the route the drawer posts a saved record's form to.
func drawerPath(id string) string {
	return "/admin/records/" + id + "/drawer/edit"
}

// recordTypeOf finds the type of a record by its ID, among the types the viewer may read.
func (h *handler) recordTypeOf(ctx context.Context, s session, id string) (string, error) {
	for _, typ := range h.data.TypeNames() {
		t, err := h.loadTarget(ctx, s, typ, identity.ActionRead)
		if errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = h.recordOf(ctx, t, id)
		if err == nil {
			return typ, nil
		}
		if !errors.Is(err, errNoRecord) {
			return "", err
		}
	}
	return "", errNoRecord
}

// byRecordID runs next for the record with the given ID, once its type is known.
func (h *handler) byRecordID(next func(w http.ResponseWriter, r *http.Request, typ, id string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s := sessionFrom(r.Context())
		id := r.PathValue("id")
		typ, err := h.recordTypeOf(r.Context(), s, id)
		if err != nil {
			h.fail(w, r, "", err)
			return
		}
		next(w, r, typ, id)
	}
}

// redirectToRecord sends a record ID to the editor page of its type.
func (h *handler) redirectToRecord(w http.ResponseWriter, r *http.Request, typ, id string) {
	http.Redirect(w, r, "/admin/"+typ+"/"+id, http.StatusSeeOther)
}

// showDrawer shows one saved record's form as a fragment.
func (h *handler) showDrawer(w http.ResponseWriter, r *http.Request, typ, id string) {
	s := sessionFrom(r.Context())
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
	v := newEditorView(t.coll, t.rules, label(t.coll, rec, t.rules), drawerPath(id), s.csrf, recordValues(t.coll, rec), nil)
	rels, relErr := h.formRelations(r.Context(), s, t, &v, nil, rec.Data, rec.Data, nil)
	if relErr != nil {
		h.fail(w, r, typ, relErr)
		return
	}
	v.Relations = rels
	v.Drawer = true
	render(w, r, http.StatusOK, editorBody(v))
}

// newDrawer shows the form of a new record of a type, as a fragment.
func (h *handler) newDrawer(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ := r.PathValue("type")
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionCreate)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	v := newEditorView(t.coll, t.rules, "New "+typ, "/admin/"+typ+"/drawer/new", s.csrf, nil, nil)
	rels, relErr := h.formRelations(r.Context(), s, t, &v, nil, nil, nil, nil)
	if relErr != nil {
		h.fail(w, r, typ, relErr)
		return
	}
	v.Relations = rels
	v.Drawer = true
	render(w, r, http.StatusOK, editorBody(v))
}

// writeSummary answers a drawer save with the saved record's id, label and status.
func writeSummary(w http.ResponseWriter, rec content.Record, t target) {
	status := "draft"
	if rec.Published {
		status = "published"
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"id": rec.ID, "label": label(t.coll, rec, t.rules), "status": status})
}

// pickerOptions lists the records a picker offers: a plain array of id and label, filtered by the
// relation's filter (ADR 0024) as a JSON object. Text search is not offered (ADR 0052): id picks one record.
func (h *handler) pickerOptions(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	// The admin script asks for "media:image" where only images fit.
	typ, kind, _ := strings.Cut(r.PathValue("type"), ":")
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionRead)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	var filter map[string]any
	if raw := r.URL.Query().Get("filter"); raw != "" {
		if perr := json.Unmarshal([]byte(raw), &filter); perr != nil {
			http.Error(w, "filter must be a JSON object", http.StatusBadRequest)
			return
		}
	}
	opts, err := h.data.Options(r.Context(), typ, content.OptionQuery{
		Pattern: schema.ImplicitPattern,
		ID:      r.URL.Query().Get("id"),
		OwnedBy: ownedBy(t),
		Filter:  filter,
		Hidden:  hiddenFields(t.rules),
	})
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	// ponytail: matches labels among the first MaxOptions records only; a full search needs an index.
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	items := make([]map[string]string, 0, len(opts))
	for _, o := range opts {
		if !strings.Contains(strings.ToLower(o.Label), q) {
			continue
		}
		item := map[string]string{"id": o.ID, "label": o.Label}
		if typ == schema.MediaType && h.media != nil {
			rec, gerr := h.data.Get(r.Context(), typ, o.ID, false)
			if gerr != nil {
				h.fail(w, r, typ, gerr)
				return
			}
			if mime, _ := rec.Data["mime"].(string); kind == "image" && !strings.HasPrefix(mime, "image/") {
				continue
			}
			if !rec.Published {
				item["label"] = draftLabel(o.Label)
			}
			thumb, err := h.media.ThumbnailPath(r.Context(), o.ID)
			if err != nil {
				h.fail(w, r, typ, err)
				return
			}
			if thumb != "" {
				item["thumbnail"] = thumb
			}
		}
		items = append(items, item)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

// saveDrawerFor saves a record's form from the drawer.
func (h *handler) saveDrawerFor(w http.ResponseWriter, r *http.Request, typ, id string) {
	h.saveRecord(w, r, typ, id, true)
}

// createDrawer creates a record from the drawer's form.
func (h *handler) createDrawer(w http.ResponseWriter, r *http.Request) {
	h.saveNew(w, r, true)
}

// selectedPickID is the chosen record of a single relation, or empty when none is chosen.
func selectedPickID(r relationView) string {
	for _, p := range r.Picks {
		if p.Selected {
			return p.ID
		}
	}
	return ""
}

// labelsScript is the labels block as HTML: the script the picker reads once per page.
func (v editorView) labelsScript() string {
	return `<script type="application/json" data-reference-labels>` + v.labelsJSON() + `</script>`
}

// labelsJSON gives the labels of the chosen records of the single references, those inside sections
// too, for the picker to show without a search. Go escapes HTML characters in JSON, so the block is
// safe inside a script element.
func (v editorView) labelsJSON() string {
	relations := slices.Clone(v.Relations)
	for _, s := range v.Structured {
		for _, e := range s.Entries {
			for _, f := range e.Fields {
				if f.Relation != nil {
					relations = append(relations, *f.Relation)
				}
			}
		}
	}
	labels := map[string]string{}
	for _, r := range relations {
		if r.Multiple {
			continue
		}
		for _, p := range r.Picks {
			if p.Selected {
				labels[p.ID] = p.Label
			}
		}
	}
	b, err := json.Marshal(labels)
	if err != nil {
		return "{}"
	}
	return string(b)
}

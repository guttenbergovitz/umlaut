package httpapi

import (
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// translationRecord checks the right to edit the record and that it can be translated, and returns it.
func (h *handler) translationRecord(w http.ResponseWriter, r *http.Request) (content.Record, map[string]identity.FieldRule, bool) {
	typ, id := r.PathValue("type"), r.PathValue("id")
	if !h.allowRecord(w, r, typ, id, identity.ActionUpdate) {
		return content.Record{}, nil, false
	}
	if err := h.svc.Translatable(typ, r.PathValue("locale")); err != nil {
		writeServiceError(w, err)
		return content.Record{}, nil, false
	}
	rec, err := h.svc.Get(r.Context(), typ, id, false)
	if err != nil {
		writeServiceError(w, err)
		return content.Record{}, nil, false
	}
	rules, err := h.fieldRules(r, typ)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return content.Record{}, nil, false
	}
	return rec, rules, true
}

func (h *handler) writeTranslation(w http.ResponseWriter, r *http.Request, rec content.Record, rules map[string]identity.FieldRule) {
	if !h.setETag(w, r, rec) {
		return
	}
	locale := r.PathValue("locale")
	data := map[string]any{}
	for name, v := range rec.Translations[locale] {
		if rules[name] != identity.FieldHidden {
			data[name] = v
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"locale": locale, "data": data})
}

func (h *handler) getTranslation(w http.ResponseWriter, r *http.Request) {
	if rec, rules, ok := h.translationRecord(w, r); ok {
		h.writeTranslation(w, r, rec, rules)
	}
}

func (h *handler) putTranslation(w http.ResponseWriter, r *http.Request) {
	stored, rules, ok := h.translationRecord(w, r)
	if !ok {
		return
	}
	var data map[string]any
	if err := decodeBody(w, r, &data); err != nil || data == nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	if f := keepProtected(rules, stored.Translations[r.PathValue("locale")], data); f != "" {
		writeError(w, http.StatusForbidden, "field "+f+" cannot be changed by your role")
		return
	}
	wantRev, pinned, ok := ifMatch(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if pinned {
		ctx = content.ExpectRevision(ctx, wantRev)
	}
	rec, err := h.svc.SetTranslation(ctx, r.PathValue("type"), r.PathValue("id"), r.PathValue("locale"), data)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	h.writeTranslation(w, r, rec, rules)
}

package httpapi

import (
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// bySlug returns the published version of the record with a slug (ADR 0038). Every caller gets the
// published version, also one who may read drafts, so the answer carries no ETag to edit against.
func (h *handler) bySlug(w http.ResponseWriter, r *http.Request) {
	typ := r.PathValue("type")
	v, ok := h.readView(w, r, typ)
	if !ok {
		return
	}
	rules, err := h.fieldRules(r, typ)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return
	}
	// As in a list, a hidden field may not find a record: the answer would reveal its value.
	if field := h.svc.Model().Collections[typ].LookupSlug(); field != "" && rules[field] == identity.FieldHidden {
		writeProblems(w, []fieldProblem{{Field: field, Message: "is not visible to your role"}})
		return
	}
	rec, err := h.svc.BySlug(r.Context(), typ, r.PathValue("slug"))
	if err == nil && v.ownedBy != "" && rec.CreatedBy != v.ownedBy {
		err = content.ErrNotFound
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if rec, ok = h.inLocale(w, r, rec, true); !ok {
		return
	}
	writeJSON(w, http.StatusOK, viewJSON(rec, rules))
}

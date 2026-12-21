package httpapi

import (
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// singleton returns the one record of a singleton type. Visibility follows the same rules
// as a read of a record: anonymous callers get published records only, and an own scope
// sees only its own. A record they may not see is 404.
func (h *handler) singleton(w http.ResponseWriter, r *http.Request) {
	typ := r.PathValue("type")
	v, ok := h.readView(w, r, typ)
	if !ok {
		return
	}
	rec, err := h.svc.Singleton(r.Context(), typ)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if (v.publishedOnly && !rec.Published) || (v.ownedBy != "" && rec.CreatedBy != v.ownedBy) {
		writeServiceError(w, content.ErrNotFound)
		return
	}
	rules, err := h.fieldRules(r, typ)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return
	}
	writeJSON(w, http.StatusOK, viewJSON(rec, rules))
}

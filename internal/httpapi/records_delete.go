package httpapi

import (
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// deleteRecord removes a record. Deleting needs the delete action; a record another record
// refers to is refused with 409 and names the first blocker.
func (h *handler) deleteRecord(w http.ResponseWriter, r *http.Request) {
	if !h.allowRecord(w, r, r.PathValue("type"), r.PathValue("id"), identity.ActionDelete) {
		return
	}
	if err := h.svc.Delete(r.Context(), r.PathValue("type"), r.PathValue("id")); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

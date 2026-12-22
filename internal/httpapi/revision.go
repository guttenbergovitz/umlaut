package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// ifMatch reads the revision If-Match names. A missing header or "*" names none (pinned false). A
// value that is not a revision is a bad request, answered here, and ok is false (ADR 0040).
func ifMatch(w http.ResponseWriter, r *http.Request) (seq int, pinned, ok bool) {
	raw := strings.TrimSpace(r.Header.Get("If-Match"))
	if raw == "" || raw == "*" {
		return 0, false, true
	}
	seq, err := strconv.Atoi(strings.Trim(raw, `"`))
	if err != nil || seq < 0 {
		writeError(w, http.StatusBadRequest, `If-Match must name a revision, such as "3"`)
		return 0, false, false
	}
	return seq, true, true
}

// setETag sets the draft revision of rec as its ETag, so a client can pin its next write to it.
// If the revision cannot be read, the request is answered with that error and setETag returns false.
func (h *handler) setETag(w http.ResponseWriter, r *http.Request, rec content.Record) bool {
	seq, err := h.svc.DraftRevision(r.Context(), rec.Type, rec.ID)
	if err != nil {
		writeServiceError(w, err)
		return false
	}
	w.Header().Set("ETag", `"`+strconv.Itoa(seq)+`"`)
	return true
}

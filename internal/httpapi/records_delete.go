package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// deleteRecord moves a record to the trash (ADR 0078). A singleton has no trash, so it is removed for
// good. The caller needs the delete right on the type; an own scope covers only its own records. A
// record another one refers to is refused with 409, naming the first blocker.
func (h *handler) deleteRecord(w http.ResponseWriter, r *http.Request) {
	typ, id := r.PathValue("type"), r.PathValue("id")
	if !h.allowRecord(w, r, typ, id, identity.ActionDelete) {
		return
	}
	var err error
	if h.svc.Model().Collections[typ].Singleton {
		err = h.svc.Delete(r.Context(), typ, id)
	} else {
		_, err = h.svc.Trash(r.Context(), typ, id)
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type trashedJSON struct {
	recordJSON
	DeletedAt string `json:"deleted_at"`
}

// listTrash returns one page of a type's trash. It shows record data, so it needs the read right
// beside the delete right, as the panel's Trash page does.
func (h *handler) listTrash(w http.ResponseWriter, r *http.Request) {
	typ := r.PathValue("type")
	c, scope, ok := h.callerScope(w, r, typ, identity.ActionDelete)
	if !ok {
		return
	}
	if !c.authenticated && !c.static {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	if scope == identity.ScopeNone {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	v, ok := h.readView(w, r, typ)
	if !ok {
		return
	}
	q, problems := parseListQuery(r)
	if len(problems) > 0 {
		writeProblems(w, problems)
		return
	}
	q.OwnedBy = v.ownedBy
	if scope == identity.ScopeOwn {
		q.OwnedBy = c.user.ID
	}
	rules, err := h.fieldRules(r, typ)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return
	}
	page, err := h.svc.TrashPage(r.Context(), typ, q)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]trashedJSON, 0, len(page.Items))
	for _, rec := range page.Items {
		out = append(out, trashedJSON{viewJSON(rec, rules), rec.DeletedAt.UTC().Format(time.RFC3339)})
	}
	var next any // null on the last page
	if page.NextCursor != "" {
		next = page.NextCursor
		w.Header().Set("Link", nextPageLink(r, page.NextCursor))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "next_cursor": next})
}

// restoreFromTrash brings a trashed record back as a draft.
func (h *handler) restoreFromTrash(w http.ResponseWriter, r *http.Request) {
	typ, id := r.PathValue("type"), r.PathValue("id")
	if !h.allowRecord(w, r, typ, id, identity.ActionDelete) {
		return
	}
	rec, err := h.svc.RestoreFromTrash(r.Context(), typ, id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	h.writeRecord(w, r, rec)
}

// purge removes a trashed record for good, with the files of a media record.
func (h *handler) purge(w http.ResponseWriter, r *http.Request) {
	typ, id := r.PathValue("type"), r.PathValue("id")
	if !h.allowRecord(w, r, typ, id, identity.ActionDelete) {
		return
	}
	if err := h.svc.Purge(r.Context(), typ, id); err != nil {
		writeServiceError(w, err)
		return
	}
	if typ == schema.MediaType && h.media != nil {
		// The record is gone, so its files can no longer be served. A failure is logged, as in the panel.
		if err := h.media.Purge(id); err != nil {
			slog.ErrorContext(r.Context(), "purge media files", "media", id, "err", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

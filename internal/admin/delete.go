package admin

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/ui"
)

// deleteRecord removes a record. A record another one refers to is kept, and the page names the
// reference that blocks the delete.
func (h *handler) deleteRecord(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ, id := r.PathValue("type"), r.PathValue("id")
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionDelete)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if _, err = h.recordOf(r.Context(), t, id); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	err = h.data.Delete(r.Context(), typ, id)
	var blocked *content.ReferencedError
	if errors.As(err, &blocked) {
		h.page(w, r, http.StatusConflict, typ, typ, ui.Alert(ui.AlertProps{Message: blockerMessage(blocked)}))
		return
	}
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("delete %s/%s: %w", typ, id, err))
		return
	}
	if typ == schema.MediaType && h.media != nil {
		// The record is gone, so its variants can no longer be served. A failed purge leaves files
		// behind but not a reachable URL, so it is logged rather than failing a delete that succeeded.
		if perr := h.media.Purge(id); perr != nil {
			slog.ErrorContext(r.Context(), "purge media variants", "media", id, "err", perr)
		}
	}
	http.Redirect(w, r, "/admin/"+typ, http.StatusSeeOther)
}

// blockerMessage says which record and field keep this one in place, so the editor knows what to
// change first.
func blockerMessage(e *content.ReferencedError) string {
	return fmt.Sprintf("This record cannot be deleted: %s %s refers to it in field %s. Remove that reference first.", e.Type, e.ID, e.Field)
}

// discardRecord drops the changes made since the record was last published.
func (h *handler) discardRecord(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ, id := r.PathValue("type"), r.PathValue("id")
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionUpdate)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if _, err = h.recordOf(r.Context(), t, id); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	_, err = h.data.Discard(expectFormRevision(r.Context(), r.PostForm), typ, id)
	if stale(err) {
		http.Redirect(w, r, "/admin/"+typ+"/"+id+"?held=stale", http.StatusSeeOther)
		return
	}
	if errors.Is(err, content.ErrNoPublishedRevision) {
		h.page(w, r, http.StatusConflict, typ, typ, ui.Alert(ui.AlertProps{Message: "This record has no published version to return to."}))
		return
	}
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("discard %s/%s: %w", typ, id, err))
		return
	}
	http.Redirect(w, r, "/admin/"+typ+"/"+id, http.StatusSeeOther)
}

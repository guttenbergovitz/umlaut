package admin

import (
	"fmt"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// publishRecord makes a record live.
func (h *handler) publishRecord(w http.ResponseWriter, r *http.Request) {
	h.setPublished(w, r, true)
}

// unpublishRecord takes a record off the live site; it stays in the store as a draft.
func (h *handler) unpublishRecord(w http.ResponseWriter, r *http.Request) {
	h.setPublished(w, r, false)
}

// setPublished checks the CSRF token and the viewer's publish scope, changes the record, and goes
// back to its page.
func (h *handler) setPublished(w http.ResponseWriter, r *http.Request, publish bool) {
	s := sessionFrom(r.Context())
	typ, id := r.PathValue("type"), r.PathValue("id")
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionPublish)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	rec, err := h.recordOf(r.Context(), t, id)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	// Files go first, so the record is never public with a file that is not.
	if publish && r.PostForm.Get("publish_media") != "" {
		files, ferr := h.draftMedia(r.Context(), s, t.coll, rec)
		if ferr != nil {
			h.fail(w, r, typ, ferr)
			return
		}
		for _, f := range files {
			if _, ferr = h.data.Publish(r.Context(), schema.MediaType, f.ID); ferr != nil {
				h.fail(w, r, typ, fmt.Errorf("publish media %s: %w", f.ID, ferr))
				return
			}
		}
	}
	if publish {
		_, err = h.data.Publish(r.Context(), typ, id)
	} else {
		_, err = h.data.Unpublish(r.Context(), typ, id)
	}
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("publish %s/%s: %w", typ, id, err))
		return
	}
	http.Redirect(w, r, "/admin/"+typ+"/"+id, http.StatusSeeOther)
}

package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/guttenbergovitz/umlaut/internal/content"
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
	// A draft that waits for approval is refused before any of its files goes public.
	if publish {
		if err = h.data.Publishable(r.Context(), typ, id); errors.Is(err, content.ErrNotApproved) {
			http.Redirect(w, r, "/admin/"+typ+"/"+id+"?held=approval", http.StatusSeeOther)
			return
		}
	}
	// Files go first, so the record is never public with a file that is not.
	if publish && r.PostForm.Get("publish_media") != "" {
		if ferr := h.publishFiles(r.Context(), s, t, rec); ferr != nil {
			h.fail(w, r, typ, ferr)
			return
		}
	}
	ctx := expectFormRevision(r.Context(), r.PostForm)
	if publish {
		_, err = h.data.Publish(ctx, typ, id)
	} else {
		_, err = h.data.Unpublish(ctx, typ, id)
	}
	if stale(err) {
		http.Redirect(w, r, "/admin/"+typ+"/"+id+"?held=stale", http.StatusSeeOther)
		return
	}
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("publish %s/%s: %w", typ, id, err))
		return
	}
	http.Redirect(w, r, "/admin/"+typ+"/"+id, http.StatusSeeOther)
}

// publishFiles publishes the draft files a record shows.
func (h *handler) publishFiles(ctx context.Context, s session, t target, rec content.Record) error {
	files, err := h.draftMedia(ctx, s, t.coll, rec)
	if err != nil {
		return err
	}
	for _, f := range files {
		if _, err = h.data.Publish(ctx, schema.MediaType, f.ID); err != nil {
			return fmt.Errorf("publish media %s: %w", f.ID, err)
		}
	}
	return nil
}

// publishSaved publishes a record the editor has just saved, when the publish button sent the
// form. A draft file the page did not offer holds publication back, so the viewer can choose.
func (h *handler) publishSaved(w http.ResponseWriter, r *http.Request, s session, typ, id string) {
	ctx := r.Context()
	t, err := h.loadTarget(ctx, s, typ, identity.ActionPublish)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	rec, err := h.recordOf(ctx, t, id)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if err = h.data.Publishable(ctx, typ, id); errors.Is(err, content.ErrNotApproved) {
		http.Redirect(w, r, "/admin/"+typ+"/"+id+"?held=approval", http.StatusSeeOther)
		return
	}
	files, err := h.draftMedia(ctx, s, t.coll, rec)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	offered := r.PostForm["media_offered"]
	if slices.ContainsFunc(files, func(f pick) bool { return !slices.Contains(offered, f.ID) }) {
		http.Redirect(w, r, "/admin/"+typ+"/"+id+"?held=media", http.StatusSeeOther)
		return
	}
	if r.PostForm.Get("publish_media") != "" {
		if err := h.publishFiles(ctx, s, t, rec); err != nil {
			h.fail(w, r, typ, err)
			return
		}
	}
	if _, err := h.data.Publish(ctx, typ, id); err != nil {
		h.fail(w, r, typ, fmt.Errorf("publish %s/%s: %w", typ, id, err))
		return
	}
	http.Redirect(w, r, "/admin/"+typ+"/"+id, http.StatusSeeOther)
}

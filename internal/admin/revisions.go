package admin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strconv"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/ui"
)

// revisionsView is the revision history of one record, newest first.
type revisionsView struct {
	Heading       string
	CSRF          string
	Revision      string
	RestoreAction string
	Rows          []revisionRow
	CanRestore    bool
	RecordHref    string
}

// revisionRow is one saved version.
type revisionRow struct {
	Seq    int
	Author string
	When   string
	Status string
	Title  string
	// Changes is what differs from the current draft; restoring would bring back the "then" side.
	Changes []fieldChange
}

// revisionsPage lists the saved versions of a record. Anyone who can read the record can see its
// history; restoring needs the update right.
func (h *handler) revisionsPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	typ, id := r.PathValue("type"), r.PathValue("id")
	t, err := h.loadTarget(ctx, s, typ, identity.ActionRead)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	rec, err := h.recordOf(ctx, t, id)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	canRestore, err := h.canAct(ctx, t, rec, identity.ActionUpdate)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	revs, err := h.data.Revisions(ctx, typ, id)
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("revisions of %s/%s: %w", typ, id, err))
		return
	}
	v := revisionsView{
		Heading:       "Revisions of " + label(t.coll, rec, t.rules),
		CSRF:          s.csrf,
		Revision:      h.draftRevision(ctx, typ, id),
		RestoreAction: "/admin/" + typ + "/" + id + "/restore",
		CanRestore:    canRestore,
		RecordHref:    "/admin/" + typ + "/" + id,
	}
	for i := len(revs) - 1; i >= 0; i-- {
		rv := revs[i]
		v.Rows = append(v.Rows, revisionRow{
			Seq:     rv.Seq,
			Author:  rv.Author,
			When:    rv.CreatedAt.UTC().Format(shownTime),
			Status:  revisionStatus(rv),
			Title:   label(t.coll, content.Record{ID: id, Type: typ, Data: rv.Data}, t.rules),
			Changes: h.revisionChanges(ctx, s, t, rv, rec),
		})
	}
	h.page(w, r, http.StatusOK, typ, typ, revisionsBody(v))
}

// revisionStatus says what a saved version was when it was written.
func revisionStatus(rv content.Revision) string {
	switch {
	case rv.Publication:
		return "Published"
	case rv.Published:
		return "Edit of live record"
	default:
		return "Draft"
	}
}

// restoreRevision writes an earlier version back as a new revision. Fields the viewer cannot write
// keep their current value, so restoring never changes what the viewer could not change.
func (h *handler) restoreRevision(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ, id := r.PathValue("type"), r.PathValue("id")
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	seq, err := strconv.Atoi(r.PostForm.Get("seq"))
	if err != nil {
		h.fail(w, r, typ, errMalformed)
		return
	}
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionUpdate)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	rec, err := h.recordOf(r.Context(), t, id)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	rv, ok, err := findRevision(r.Context(), h, typ, id, seq)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if !ok {
		h.fail(w, r, typ, errNoRecord)
		return
	}
	_, err = h.data.Update(expectFormRevision(r.Context(), r.PostForm), typ, id, restoreValues(t.rules, rec.Data, rv.Data))
	if stale(err) {
		http.Redirect(w, r, "/admin/"+typ+"/"+id+"?held=stale", http.StatusSeeOther)
		return
	}
	var verr *content.ValidationError
	if errors.As(err, &verr) {
		h.page(w, r, http.StatusUnprocessableEntity, typ, typ, ui.Alert(ui.AlertProps{Message: "This version no longer fits the content model and cannot be restored."}))
		return
	}
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("restore %s/%s: %w", typ, id, err))
		return
	}
	http.Redirect(w, r, "/admin/"+typ+"/"+id, http.StatusSeeOther)
}

// findRevision returns the saved version with the given number, and whether it exists.
func findRevision(ctx context.Context, h *handler, typ, id string, seq int) (content.Revision, bool, error) {
	revs, err := h.data.Revisions(ctx, typ, id)
	if err != nil {
		return content.Revision{}, false, fmt.Errorf("revisions of %s/%s: %w", typ, id, err)
	}
	for _, rv := range revs {
		if rv.Seq == seq {
			return rv, true, nil
		}
	}
	return content.Revision{}, false, nil
}

// restoreValues is the data a restore writes: the saved version, except for hidden and read-only
// fields, which keep their current value (or stay absent).
func restoreValues(rules map[string]identity.FieldRule, current, saved map[string]any) map[string]any {
	out := maps.Clone(saved)
	if out == nil {
		out = map[string]any{}
	}
	for name, rule := range rules {
		if rule != identity.FieldHidden && rule != identity.FieldReadOnly {
			continue
		}
		if v, ok := current[name]; ok {
			out[name] = v
		} else {
			delete(out, name)
		}
	}
	return out
}

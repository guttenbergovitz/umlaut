package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// reviewView is the approval part of the publishing card (ADR 0067).
type reviewView struct {
	State             content.ReviewState
	Status            string
	Action            string
	CanAsk, CanDecide bool
}

// heldNotices say why the last action left the record as it was; the code comes back in the URL.
var heldNotices = map[string]string{
	"media":    "Saved, not published: this record uses files that are not published yet. Publish again to choose.",
	"approval": "Saved, not published: this draft is not approved.",
	"own":      "Someone else has to decide about your own draft or request.",
	"stale":    "The record changed since you opened it. Read it again before deciding.",
	"note":     "Say why you reject it, in at most 1000 characters.",
	"noreview": "This draft is not waiting for review.",
}

// reviewOf describes the approval state of a saved record and what the viewer may do about it.
func reviewOf(rec content.Record, action string, canEdit, canApprove bool) *reviewView {
	state := rec.ReviewState()
	v := &reviewView{State: state, Action: action, Status: "Needs approval before publishing."}
	switch state {
	case content.ReviewRequested:
		v.Status = "Waiting for review, asked by " + strings.Join(rec.Review.RequestedBy, ", ") + "."
		v.CanDecide = canApprove
	case content.ReviewApproved:
		v.Status = "Approved by " + rec.Review.DecidedBy + "."
	case content.ReviewRejected:
		v.Status = "Rejected by " + rec.Review.DecidedBy + ": " + rec.Review.Note
		v.CanAsk = canEdit
	default:
		v.CanAsk = canEdit
	}
	return v
}

// reviewRecord asks for review of the draft, approves it or rejects it.
func (h *handler) reviewRecord(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ, id := r.PathValue("type"), r.PathValue("id")
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	decision := r.PostForm.Get("decision")
	action := identity.ActionApprove
	switch decision {
	case "request":
		action = identity.ActionUpdate
	case "approve", "reject":
	default:
		h.fail(w, r, typ, errMalformed)
		return
	}
	t, err := h.loadTarget(r.Context(), s, typ, action)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if _, err = h.recordOf(r.Context(), t, id); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	ctx := expectFormRevision(r.Context(), r.PostForm)
	if decision == "request" {
		_, err = h.data.RequestReview(ctx, typ, id)
	} else {
		_, err = h.data.Decide(ctx, typ, id, decision == "approve", r.PostForm.Get("note"))
	}
	back := "/admin/" + typ + "/" + id
	if code := heldCode(err); code != "" {
		back += "?held=" + code
	} else if err != nil {
		h.fail(w, r, typ, fmt.Errorf("review %s/%s: %w", typ, id, err))
		return
	}
	logReview(ctx, decision, typ, id, err)
	http.Redirect(w, r, back, http.StatusSeeOther)
}

// heldCode is the notice for a refusal the viewer can act on, or empty.
func heldCode(err error) string {
	switch {
	case errors.Is(err, content.ErrNotApproved):
		return "approval"
	case errors.Is(err, content.ErrOwnWork):
		return "own"
	case stale(err):
		return "stale"
	case errors.Is(err, content.ErrNoteNeeded):
		return "note"
	case errors.Is(err, content.ErrNoReview):
		return "noreview"
	}
	return ""
}

func logReview(ctx context.Context, decision, typ, id string, err error) {
	if err == nil {
		slog.InfoContext(ctx, "review", "decision", decision, "type", typ, "id", id, "by", content.Actor(ctx))
	}
}

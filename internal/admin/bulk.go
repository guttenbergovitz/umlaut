package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// bulkActions maps the form's action names to the right each needs and the outcome text of a
// success.
var bulkActions = map[string]struct {
	act     identity.Action
	success string
}{
	"publish":   {identity.ActionPublish, "Published"},
	"unpublish": {identity.ActionPublish, "Unpublished"},
	"delete":    {identity.ActionDelete, "Moved to trash"},
}

// bulkView is the report of a bulk action: one outcome per selected record.
type bulkView struct {
	Heading string
	Path    string
	Rows    []bulkRow
}

// bulkRow is the outcome for one record.
type bulkRow struct {
	Label   string
	Outcome string
}

// bulkAction applies one action to each selected record. Each record is checked on its own: a
// refusal or failure is reported for that record and the rest still run. The page lists every
// outcome, so nothing changes without a report.
func (h *handler) bulkAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	typ := r.PathValue("type")
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	name := r.PostForm.Get("action")
	spec, ok := bulkActions[name]
	ids := r.PostForm["ids"]
	if !ok || len(ids) == 0 || len(ids) > content.MaxLimit {
		h.fail(w, r, typ, errMalformed)
		return
	}
	t, err := h.loadTarget(ctx, s, typ, spec.act)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	v := bulkView{Heading: typ + ": " + name, Path: "/admin/" + typ, Rows: make([]bulkRow, 0, len(ids))}
	for _, id := range ids {
		// Named before the action, which may delete it; one the viewer cannot read keeps its ID.
		shown := id
		if rec, rerr := h.recordOf(ctx, t, id); rerr == nil {
			shown = label(t.coll, rec, t.rules)
		}
		v.Rows = append(v.Rows, bulkRow{Label: shown, Outcome: h.bulkOne(ctx, t, name, id, spec.success)})
	}
	h.page(w, r, http.StatusOK, typ, typ, bulkBody(v))
}

// bulkOne applies one action to one record and returns the outcome text for it.
func (h *handler) bulkOne(ctx context.Context, t target, name, id, success string) string {
	if _, err := h.recordOf(ctx, t, id); err != nil {
		return "Not found"
	}
	var err error
	switch name {
	case "publish":
		_, err = h.data.Publish(ctx, t.typ, id)
	case "unpublish":
		_, err = h.data.Unpublish(ctx, t.typ, id)
	case "delete":
		_, err = h.data.Trash(ctx, t.typ, id)
	}
	var blocked *content.ReferencedError
	switch {
	case err == nil:
		return success
	case errors.As(err, &blocked):
		return fmt.Sprintf("Referenced by %s %s in %s", blocked.Type, blocked.ID, blocked.Field)
	case errors.Is(err, content.ErrNotFound):
		return "Not found"
	case errors.Is(err, content.ErrNotApproved):
		return "Not approved"
	default:
		slog.ErrorContext(ctx, "bulk action failed", "action", name, "type", t.typ, "id", id, "err", err)
		return "Failed"
	}
}

// typeAllowed says whether the viewer's scope for an action on the type is more than none. Records
// are still checked one by one.
func (h *handler) typeAllowed(ctx context.Context, s session, typ string, act identity.Action) (bool, error) {
	scope, err := h.accounts.Scope(ctx, s.user, typ, act)
	if err != nil {
		return false, fmt.Errorf("%s scope of %s: %w", act, typ, err)
	}
	return scope != identity.ScopeNone, nil
}

package admin

import (
	"context"
	"errors"
	"net/url"
	"strconv"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// staleMessage tells an editor why a save was refused and what saving again does.
const staleMessage = "Someone else saved this record since you opened it, so nothing was saved. " +
	"Your changes are still here. Open the record in a new tab to see their version; saving again replaces it."

// draftRevision is the revision a form is built from, as text for its hidden field. An error gives
// none, which leaves the save unpinned rather than the page unusable.
func (h *handler) draftRevision(ctx context.Context, typ, id string) string {
	seq, err := h.data.DraftRevision(ctx, typ, id)
	if err != nil {
		return ""
	}
	return strconv.Itoa(seq)
}

// expectFormRevision asks the next write to apply only if the draft is still the one the form
// showed. A form that carries no revision is not pinned.
func expectFormRevision(ctx context.Context, form url.Values) context.Context {
	seq, err := strconv.Atoi(form.Get("revision"))
	if err != nil {
		return ctx
	}
	return content.ExpectRevision(ctx, seq)
}

// stale reports whether a write was refused because someone else saved first.
func stale(err error) bool {
	var mismatch *content.RevisionMismatchError
	return errors.As(err, &mismatch)
}

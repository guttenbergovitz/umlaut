package admin

import (
	"fmt"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// usageView lists where a record is used.
type usageView struct {
	Heading    string
	RecordHref string
	Rows       []usageRow
	// Unseen says that some uses are in records the viewer may not open, so the list is not all.
	Unseen bool
}

// usageRow is one use the viewer may see.
type usageRow struct {
	Label string
	Href  string
	Type  string
	Field string
}

// usagePage lists the records that use this one. It has its own page because finding them reads
// every referring collection, which opening a record should not cost.
func (h *handler) usagePage(w http.ResponseWriter, r *http.Request, typ, id string) {
	ctx := r.Context()
	s := sessionFrom(ctx)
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
	refs, err := h.data.Usage(ctx, typ, id)
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("usage of %s/%s: %w", typ, id, err))
		return
	}
	v := usageView{Heading: "Where " + label(t.coll, rec, t.rules) + " is used", RecordHref: "/admin/" + typ + "/" + id}
	for _, ref := range refs {
		from, err := h.loadTarget(ctx, s, ref.Type, identity.ActionRead)
		if err != nil {
			v.Unseen = true
			continue
		}
		used, err := h.recordOf(ctx, from, ref.ID)
		if err != nil || from.rules[ref.Field] == identity.FieldHidden {
			v.Unseen = true
			continue
		}
		v.Rows = append(v.Rows, usageRow{
			Label: label(from.coll, used, from.rules),
			Href:  "/admin/" + ref.Type + "/" + ref.ID,
			Type:  h.typeName(ref.Type),
			Field: from.coll.Fields[ref.Field].DisplayLabel(ref.Field),
		})
	}
	h.page(w, r, http.StatusOK, typ, typ, usageBody(v))
}

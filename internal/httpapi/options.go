package httpapi

import (
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// options serves the picker lookup of a type: up to content.MaxOptions records whose label contains
// q, or whose ID is q. It shows exactly what the list shows to the same caller: published records
// for a public reader, only the caller's own under own scope, and no hidden field in labels.
func (h *handler) options(w http.ResponseWriter, r *http.Request) {
	typ := r.PathValue("type")
	v, ok := h.readView(w, r, typ)
	if !ok {
		return
	}
	rules, err := h.fieldRules(r, typ)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return
	}
	var hidden []string
	for name, rule := range rules {
		if rule == identity.FieldHidden {
			hidden = append(hidden, name)
		}
	}
	opts, err := h.svc.Options(r.Context(), typ, content.OptionQuery{
		Text:       r.URL.Query().Get("q"),
		PublicOnly: v.publishedOnly,
		OwnedBy:    v.ownedBy,
		Hidden:     hidden,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	items := make([]map[string]string, 0, len(opts))
	for _, o := range opts {
		items = append(items, map[string]string{"id": o.ID, "label": o.Label})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

package httpapi

import (
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// options serves the picker lookup of a type: the choices of one declared access pattern (ADR 0052),
// up to content.MaxOptions of them. The pattern's filter fields are query values, as on a list, and
// id picks one record. It shows what the list shows to the same caller: published records for a
// public reader, only the caller's own under own scope, and no hidden field in labels.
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
	q, problems := parseListQuery(r)
	if len(problems) > 0 {
		writeProblems(w, problems)
		return
	}
	// A hidden field may not pick a choice either: it would reveal the value through the filter.
	var refused []fieldProblem
	for f := range q.Equal {
		if rules[f] == identity.FieldHidden {
			refused = append(refused, fieldProblem{Field: f, Message: "is not visible to your role"})
		}
	}
	if len(refused) > 0 {
		writeProblems(w, refused)
		return
	}
	// id picks one record; it is not a filter field, so it is taken out of the equality values.
	id := r.URL.Query().Get("id")
	delete(q.Equal, "id")
	opts, err := h.svc.Options(r.Context(), typ, content.OptionQuery{
		Pattern:    q.Pattern,
		Equal:      q.Equal,
		ID:         id,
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

package httpapi

import (
	"net/http"
	"slices"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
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
	coll, err := h.svc.Type(typ)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	filter, problems := optionFilter(coll, r)
	if len(problems) > 0 {
		writeProblems(w, problems)
		return
	}
	opts, err := h.svc.Options(r.Context(), typ, content.OptionQuery{
		Text:       r.URL.Query().Get("q"),
		PublicOnly: v.publishedOnly,
		OwnedBy:    v.ownedBy,
		Filter:     filter,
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

// optionFilter reads filter[field]=value conditions, parsed as the list filters are. A value the
// field cannot hold is a problem with that field.
func optionFilter(coll schema.Collection, r *http.Request) (map[string]any, []fieldProblem) {
	var out map[string]any
	var problems []fieldProblem
	for key, vals := range r.URL.Query() {
		name, ok := strings.CutPrefix(key, "filter[")
		if !ok {
			continue
		}
		name = strings.TrimSuffix(name, "]")
		value, reason := coll.ParseFilter(name, vals[0])
		if reason != "" {
			problems = append(problems, fieldProblem{Field: key, Message: reason})
			continue
		}
		if out == nil {
			out = map[string]any{}
		}
		out[name] = value
	}
	slices.SortFunc(problems, func(a, b fieldProblem) int { return strings.Compare(a.Field, b.Field) })
	return out, problems
}

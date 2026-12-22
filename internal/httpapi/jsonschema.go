package httpapi

import (
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// jsonSchema answers the JSON Schema 2020-12 document of a content type (ADR 0021). The caller's
// read scope applies as it does to reads, and fields hidden from the caller are left out.
func (h *handler) jsonSchema(w http.ResponseWriter, r *http.Request) {
	typ := r.PathValue("type")
	if _, ok := h.readView(w, r, typ); !ok {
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
	writeJSON(w, http.StatusOK, schema.JSONSchema(coll, hidden))
}

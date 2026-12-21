package httpapi

import (
	"net/http"
	"strconv"
	"time"
)

// auditJSON is one audit event as the API shows it.
type auditJSON struct {
	At     string `json:"at"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Target string `json:"target"`
	Detail string `json:"detail"`
}

// listAudit returns the newest audit events. Only users.manage may read them.
func (h *handler) listAudit(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "limit must be a number")
			return
		}
		limit = n
	}
	events, err := h.ids.Audit(r.Context(), actor, limit)
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	out := make([]auditJSON, 0, len(events))
	for _, e := range events {
		out = append(out, auditJSON{At: e.At.Format(time.RFC3339Nano), Actor: e.Actor, Action: e.Action, Target: e.Target, Detail: e.Detail})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

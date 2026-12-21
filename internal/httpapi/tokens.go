package httpapi

import (
	"net/http"
	"time"
)

// tokenJSON is a token as the API shows it. Neither the token nor its digest is sent.
type tokenJSON struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at"`
	Revoked   bool   `json:"revoked"`
}

// listUserTokens returns a user's tokens for an administrator.
func (h *handler) listUserTokens(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	tokens, err := h.ids.ListTokens(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	out := make([]tokenJSON, 0, len(tokens))
	for _, t := range tokens {
		out = append(out, tokenJSON{ID: t.ID, CreatedAt: t.CreatedAt.Format(time.RFC3339Nano), Revoked: t.RevokedAt != nil})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

// revokeToken ends one token by ID.
func (h *handler) revokeToken(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.managerActor(w, r)
	if !ok {
		return
	}
	if err := h.ids.RevokeToken(r.Context(), actor, r.PathValue("id")); err != nil {
		writeIdentityError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

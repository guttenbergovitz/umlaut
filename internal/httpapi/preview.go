package httpapi

import (
	"net/http"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/preview"
)

// previewTTL is how long a preview token stays valid.
const previewTTL = time.Hour

// PreviewSecret enables signed draft previews (ADR 0053) with the HMAC key that signs the tokens.
// Without it the preview routes answer 404.
func PreviewSecret(secret []byte) Option {
	return func(h *handler) { h.previewSecret = secret }
}

type previewTokenJSON struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// previewToken issues a token that lets a separate frontend read the draft of one record. The
// caller must be allowed to read that record, drafts included.
func (h *handler) previewToken(w http.ResponseWriter, r *http.Request) {
	if len(h.previewSecret) == 0 {
		writeError(w, http.StatusNotFound, "preview is not configured")
		return
	}
	typ, id := r.PathValue("type"), r.PathValue("id")
	if !h.allowRecord(w, r, typ, id, identity.ActionRead) {
		return
	}
	rec, err := h.svc.Get(r.Context(), typ, id, false)
	if err == nil && rec.DeletedAt != nil {
		err = content.ErrNotFound
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	exp := time.Now().Add(previewTTL)
	tok, err := preview.Sign(h.previewSecret, typ, id, exp)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not sign preview token")
		return
	}
	writeJSON(w, http.StatusOK, previewTokenJSON{Token: tok, ExpiresAt: exp.UTC()})
}

// preview serves the draft named by a preview token. The token is the only credential: it needs
// no session or API token. The record is shown as the public reader would see it, so hidden
// fields stay hidden.
func (h *handler) preview(w http.ResponseWriter, r *http.Request) {
	if len(h.previewSecret) == 0 {
		writeError(w, http.StatusNotFound, "preview is not configured")
		return
	}
	typ, id := r.PathValue("type"), r.PathValue("id")
	gotTyp, gotID, err := preview.Verify(h.previewSecret, r.URL.Query().Get("token"), time.Now())
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or expired preview token")
		return
	}
	if gotTyp != typ || gotID != id {
		writeError(w, http.StatusForbidden, "preview token is for another record")
		return
	}
	rec, err := h.svc.Get(r.Context(), typ, id, false)
	if err == nil && rec.DeletedAt != nil {
		err = content.ErrNotFound
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if locale := r.URL.Query().Get("locale"); locale != "" {
		// The draft translations, with the editor's fallback (ADR 0058).
		resolved, served, ok := content.ResolveLocale(h.svc.Model(), typ, rec, locale, false)
		if !ok {
			writeServiceError(w, content.ErrNotFound)
			return
		}
		rec = resolved
		if served != "" {
			w.Header().Set("Content-Language", served)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	h.writeRecord(w, r, rec)
}

package admin

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/embed"
)

// WithVideoClient replaces the client that asks video providers for a title and picture.
func WithVideoClient(c *http.Client) Option {
	return func(h *handler) { h.videos = c }
}

// videoValue is a video as the editor stores it in a document.
type videoValue struct {
	Provider  string `json:"provider"`
	ID        string `json:"id"`
	Hash      string `json:"hash,omitempty"`
	Title     string `json:"title,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
}

// videoLookup reads a pasted link and asks its provider for the title and picture. Only the links
// of the allowlisted providers lead to a request, and only to their own fixed addresses (ADR 0031).
func (h *handler) videoLookup(w http.ResponseWriter, r *http.Request) {
	reply := func(status int, body any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	v, ok := embed.Parse(r.URL.Query().Get("url"))
	if !ok {
		reply(http.StatusUnprocessableEntity, map[string]string{"error": "Paste a YouTube or Vimeo video link, or a Google Maps or OpenStreetMap address. Short map links do not work."})
		return
	}
	value := videoValue{Provider: v.Provider, ID: v.ID, Hash: v.Hash}
	info, err := embed.Lookup(r.Context(), h.videos, v)
	if err != nil {
		slog.WarnContext(r.Context(), "video lookup failed", "provider", v.Provider, "err", err)
		reply(http.StatusBadGateway, map[string]any{"value": value, "error": "The provider did not answer. The video is added by its link."})
		return
	}
	value.Title, value.Thumbnail = info.Title, info.Thumbnail
	reply(http.StatusOK, value)
}

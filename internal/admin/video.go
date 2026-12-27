package admin

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/embed"
	"github.com/guttenbergovitz/umlaut/internal/schema"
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

// videoValues lists the video values of a record, the ones inside groups and sections too.
func videoValues(fields map[string]schema.Field, data map[string]any) []map[string]any {
	var out []map[string]any
	for name, f := range fields {
		items, many := data[name].([]any)
		if !many {
			items = []any{data[name]}
		}
		for _, item := range items {
			value, ok := item.(map[string]any)
			if !ok {
				continue
			}
			switch f.Type {
			case schema.Video:
				out = append(out, value)
			case schema.Group:
				out = append(out, videoValues(f.Fields, value)...)
			case schema.Blocks:
				block, _ := value["type"].(string)
				out = append(out, videoValues(f.Blocks[block].Fields, value)...)
			}
		}
	}
	return out
}

// describeVideos gives the videos of a form their title and picture. The form carries a link only,
// so those come from the record as stored, and the provider is asked about new videos alone. A
// provider that does not answer leaves the video with its link.
func (h *handler) describeVideos(ctx context.Context, fields map[string]schema.Field, data, stored map[string]any) {
	type key struct{ provider, id, hash string }
	keyOf := func(v map[string]any) key {
		provider, _ := v["provider"].(string)
		id, _ := v["id"].(string)
		hash, _ := v["hash"].(string)
		return key{provider, id, hash}
	}
	known := map[key]map[string]any{}
	for _, v := range videoValues(fields, stored) {
		if v["title"] != nil {
			known[keyOf(v)] = v
		}
	}
	for _, v := range videoValues(fields, data) {
		k := keyOf(v)
		if old, ok := known[k]; ok {
			maps.Copy(v, old)
			continue
		}
		info, err := embed.Lookup(ctx, h.videos, embed.Video{Provider: k.provider, ID: k.id, Hash: k.hash})
		if err != nil {
			slog.WarnContext(ctx, "video lookup failed", "provider", k.provider, "err", err)
			continue
		}
		if info.Title != "" {
			v["title"] = info.Title
		}
		if info.Thumbnail != "" {
			v["thumbnail"] = info.Thumbnail
		}
		known[k] = v
	}
}

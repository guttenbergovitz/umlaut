package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// titleLimit is content.TitleLimit; a test lowers it.
var titleLimit = content.TitleLimit

// choice is one record a picker or the title search offers.
type choice struct {
	Type      string `json:"type,omitempty"`
	ID        string `json:"id"`
	Label     string `json:"label"`
	Thumbnail string `json:"thumbnail,omitempty"`
	// Draft says that visitors cannot see the record. A file says so in its label instead.
	Draft bool `json:"draft,omitempty"`
}

// choices lists the records of a type the viewer may read, labelled with what the viewer may see.
// kind "image" or "accept:pdf,png" narrows media to those files. truncated says that the limit cut the list.
func (h *handler) choices(ctx context.Context, s session, typ, kind string, q content.OptionQuery) (out []choice, truncated bool, err error) {
	t, err := h.loadTarget(ctx, s, typ, identity.ActionRead)
	if err != nil {
		return nil, false, err
	}
	q.Pattern, q.OwnedBy, q.Hidden = schema.ImplicitPattern, ownedBy(t), hiddenFields(t.rules)
	limit := q.Limit
	if limit > 0 {
		q.Limit++
	}
	opts, err := h.data.Options(ctx, typ, q)
	if err != nil {
		return nil, false, err
	}
	if limit > 0 && len(opts) > limit {
		opts, truncated = opts[:limit], true
	}
	out = make([]choice, 0, len(opts))
	for _, o := range opts {
		c := choice{ID: o.ID, Label: o.Label, Draft: typ != schema.MediaType && !o.Published}
		if typ == schema.MediaType && h.media != nil {
			if !fits(kind, o.Mime) {
				continue
			}
			if !o.Published {
				c.Label = draftLabel(c.Label)
			}
			c.Thumbnail = h.media.ThumbnailFor(o.ID, o.Mime)
		}
		out = append(out, c)
	}
	return out, truncated, nil
}

// fits reports whether a media file is one the picker's kind asks for.
func fits(kind, mime string) bool {
	if list, ok := strings.CutPrefix(kind, "accept:"); ok {
		return schema.Field{Accept: strings.Split(list, ",")}.Accepts(mime)
	}
	return kind != "image" || strings.HasPrefix(mime, "image/")
}

func writeTitles(w http.ResponseWriter, items []choice, truncated bool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "truncated": truncated})
}

// typeTitles gives the browser every title of one type to search (ADR 0063).
func (h *handler) typeTitles(w http.ResponseWriter, r *http.Request) {
	var filter map[string]any
	if raw := r.URL.Query().Get("filter"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &filter); err != nil {
			http.Error(w, "filter must be a JSON object", http.StatusBadRequest)
			return
		}
	}
	typ, kind, _ := strings.Cut(r.PathValue("type"), ":")
	items, truncated, err := h.choices(r.Context(), sessionFrom(r.Context()), typ, kind, content.OptionQuery{Filter: filter, Limit: titleLimit})
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	for i := range items {
		items[i].Type = typ
	}
	writeTitles(w, items, truncated)
}

// allTitles gives the titles of every type the viewer reads, for the command palette.
func (h *handler) allTitles(w http.ResponseWriter, r *http.Request) {
	all, cut := []choice{}, false
	for _, typ := range slices.Sorted(slices.Values(h.data.TypeNames())) {
		// A singleton has its own page and is listed among the content types.
		if coll, err := h.data.Type(typ); err != nil || coll.Singleton {
			continue
		}
		items, truncated, err := h.choices(r.Context(), sessionFrom(r.Context()), typ, "", content.OptionQuery{Limit: titleLimit})
		if errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType) {
			continue
		}
		if err != nil {
			h.fail(w, r, typ, err)
			return
		}
		for i := range items {
			items[i].Type = typ
		}
		all, cut = append(all, items...), cut || truncated
	}
	writeTitles(w, all, cut)
}

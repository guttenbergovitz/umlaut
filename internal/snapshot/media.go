package snapshot

import (
	"context"
	"slices"

	"github.com/guttenbergovitz/umlaut/internal/richtext"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// AssetPoint is a focal point copied unchanged from the media record's focal_x / focal_y values.
type AssetPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// AssetVariant is one public media object (the original or a named preset) and its pixel dimensions.
type AssetVariant struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// MediaAsset is the public asset entry for one media record inside a snapshot's assets map (ADR 0069).
type MediaAsset struct {
	URL      string                  `json:"url"`
	Width    int                     `json:"width"`
	Height   int                     `json:"height"`
	Alt      string                  `json:"alt"`
	MIME     string                  `json:"mime"`
	Focal    *AssetPoint             `json:"focal,omitempty"`
	Variants map[string]AssetVariant `json:"variants"`
}

// ResolvedMedia bundles the JSON asset entry with the public sink objects to write. Files are keyed by
// full sink object keys (for example media/<id>/<version>/large.webp) and Asset URLs point to those keys.
type ResolvedMedia struct {
	Asset MediaAsset
	Files map[string][]byte
}

// MediaProvider resolves a media ID referenced by published content into public asset facts and files
// (ADR 0069). Implementations return (nil, nil) for media IDs that are not currently published in the
// media library (so unpublished or trashed media are never exposed), and a non-nil error on transient
// storage or derivation failure so the caller can retain its dirty marker and retry.
type MediaProvider interface {
	ResolvePublicMedia(ctx context.Context, mediaID string) (*ResolvedMedia, error)
}

// WithMediaProvider enables public media materialisation and the assets map on a Publisher.
func WithMediaProvider(p MediaProvider) Option {
	return func(publisher *Publisher) { publisher.media = p }
}

// referencedMediaIDs collects media IDs referenced by published data: media fields (single or multiple),
// rich-text image nodes (inside top-level or group/block fields) and group/block children. For the
// media collection itself, the record's own ID is included so a media JSON carries its own public URL.
func referencedMediaIDs(model *schema.Model, typ, recID string, data map[string]any) []string {
	if typ == schema.MediaType {
		return []string{recID}
	}
	if model == nil {
		return nil
	}
	coll, ok := model.Collections[typ]
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	collectMediaFromFields(coll.Fields, coll.FieldNames(), data, seen)
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func collectMediaFromFields(fields map[string]schema.Field, names []string, data map[string]any, out map[string]bool) {
	for _, name := range names {
		f, ok := fields[name]
		if !ok {
			continue
		}
		switch {
		case f.IsMediaRef():
			if f.Multiple {
				list, _ := data[name].([]any)
				for _, item := range list {
					if id, isStr := item.(string); isStr && id != "" {
						out[id] = true
					}
				}
			} else if id, isStr := data[name].(string); isStr && id != "" {
				out[id] = true
			}
		case f.Type == schema.RichText:
			for _, id := range richtext.MediaIDs(data[name]) {
				out[id] = true
			}
		case f.Type == schema.Group:
			if f.Repeatable {
				list, _ := data[name].([]any)
				for _, item := range list {
					if m, ok := item.(map[string]any); ok {
						collectMediaFromFields(f.Fields, f.FieldNames(), m, out)
					}
				}
			} else if m, ok := data[name].(map[string]any); ok {
				collectMediaFromFields(f.Fields, f.FieldNames(), m, out)
			}
		case f.Type == schema.Blocks:
			list, _ := data[name].([]any)
			for _, item := range list {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				kind, _ := m["type"].(string)
				bdef, exists := f.Blocks[kind]
				if !exists {
					continue
				}
				collectMediaFromFields(bdef.Fields, bdef.FieldNames(), m, out)
			}
		}
	}
}

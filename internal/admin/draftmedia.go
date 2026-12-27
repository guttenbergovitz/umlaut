package admin

import (
	"context"
	"errors"
	"slices"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// usedMedia names the media records a record shows: its image and file fields, those inside its
// sections and the images in its rich text, translations included.
func usedMedia(coll schema.Collection, rec content.Record) []string {
	var ids []string
	collect := func(data map[string]any) {
		for _, ref := range coll.Refs(data) {
			if ref.Def.Target() == schema.MediaType {
				ids = append(ids, ref.IDs...)
			}
		}
	}
	collect(rec.Data)
	for _, overlay := range rec.Translations {
		collect(overlay)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// draftMedia lists the unpublished media a record shows that the viewer may publish with it
// (ADR 0057). A file the viewer may not publish is not named.
func (h *handler) draftMedia(ctx context.Context, s session, coll schema.Collection, rec content.Record) ([]pick, error) {
	ids := usedMedia(coll, rec)
	if len(ids) == 0 {
		return nil, nil
	}
	t, err := h.loadTarget(ctx, s, schema.MediaType, identity.ActionPublish)
	if errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []pick
	for _, id := range ids {
		m, err := h.recordOf(ctx, t, id)
		if errors.Is(err, errNoRecord) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !m.Published {
			out = append(out, pick{ID: id, Label: label(t.coll, m, t.rules)})
		}
	}
	return out, nil
}

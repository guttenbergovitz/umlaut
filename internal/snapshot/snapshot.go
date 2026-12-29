// Package snapshot writes the public copy of published records to a Sink: one JSON object per published
// record, an index per type, and a manifest. It implements content.Publisher. Public readers need only these
// objects, so the public path needs no database (ADR 0050).
package snapshot

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/richtext"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// Sink stores the public copy as objects under slash-separated keys.
type Sink interface {
	// Put writes an object, replacing any earlier one.
	Put(ctx context.Context, key string, body []byte) error
	// Delete removes an object. A missing object is not an error.
	Delete(ctx context.Context, key string) error
	// List returns the keys that start with prefix, in any order.
	List(ctx context.Context, prefix string) ([]string, error)
}

// SnapshotVersion is the integer format version written to manifest.json (ADR 0075).
const SnapshotVersion = 1

const (
	indexName   = "index.json"
	manifestKey = "manifest.json"
	llmsKey     = "llms.txt"
)

// Publisher implements content.Publisher on a Sink.
type Publisher struct {
	sink  Sink
	now   func() time.Time
	model *schema.Model
	media MediaProvider
}

// Option customises a Publisher created by New.
type Option func(*Publisher)

// WithModel enables per-locale snapshot output for collections whose localisation mode is not
// shared (ADR 0032, ADR 0033).
func WithModel(model *schema.Model) Option {
	return func(p *Publisher) { p.model = model }
}

// New returns a publisher that writes to sink.
func New(sink Sink, opts ...Option) *Publisher {
	p := &Publisher{sink: sink, now: time.Now}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

var _ content.Publisher = (*Publisher)(nil)

// Sync makes the type's objects match live. It writes one object per record and the type's index, deletes
// the objects of records that are no longer published, and rewrites the manifest.
func (p *Publisher) Sync(ctx context.Context, typ string, live []content.Record) error {
	recs := slices.Clone(live)
	slices.SortFunc(recs, func(a, b content.Record) int { return strings.Compare(a.ID, b.ID) })
	keep := make(map[string]bool, len(recs)+1)
	ids := make([]string, 0, len(recs))
	mediaWritten := make(map[string]bool)
	writeMediaFiles := func(files map[string][]byte) error {
		for _, mk := range slices.Sorted(maps.Keys(files)) {
			keep[mk] = true
			if mediaWritten[mk] {
				continue
			}
			if err := p.sink.Put(ctx, mk, files[mk]); err != nil {
				return err
			}
			mediaWritten[mk] = true
		}
		return nil
	}
	for _, rec := range recs {
		body, assetFiles, err := p.recordBody(ctx, typ, rec, rec.Data, "")
		if err != nil {
			return err
		}
		key := typ + "/" + rec.ID + ".json"
		if err := p.sink.Put(ctx, key, body); err != nil {
			return err
		}
		keep[key] = true
		mdKey := typ + "/" + rec.ID + ".md"
		if err := p.sink.Put(ctx, mdKey, formatMarkdown(typ, rec)); err != nil {
			return err
		}
		keep[mdKey] = true
		if err := writeMediaFiles(assetFiles); err != nil {
			return err
		}
		if err := p.syncLocales(ctx, typ, rec, keep, mediaWritten); err != nil {
			return err
		}
		ids = append(ids, rec.ID)
	}
	index, err := json.Marshal(map[string]any{"type": typ, "count": len(ids), "ids": ids})
	if err != nil {
		return fmt.Errorf("encode index of %s: %w", typ, err)
	}
	indexKey := typ + "/" + indexName
	if err = p.sink.Put(ctx, indexKey, index); err != nil {
		return err
	}
	keep[indexKey] = true
	existing, err := p.sink.List(ctx, typ+"/")
	if err != nil {
		return err
	}
	for _, key := range existing {
		if !keep[key] {
			if err := p.sink.Delete(ctx, key); err != nil {
				return err
			}
		}
	}
	return p.writeManifest(ctx)
}

// writeManifest lists every type that has an index and records when the public copy was last synced.
func (p *Publisher) writeManifest(ctx context.Context) error {
	keys, err := p.sink.List(ctx, "")
	if err != nil {
		return err
	}
	types := []string{}
	for _, key := range keys {
		if typ, ok := strings.CutSuffix(key, "/"+indexName); ok && !strings.Contains(typ, "/") {
			types = append(types, typ)
		}
	}
	slices.Sort(types)
	body, err := json.Marshal(map[string]any{
		"snapshot_version": SnapshotVersion,
		"generated_at":     p.now().UTC().Format(time.RFC3339),
		"types":            types,
	})
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}
	if err := p.sink.Put(ctx, manifestKey, body); err != nil {
		return err
	}
	return p.sink.Put(ctx, llmsKey, formatLLMsTxt(types))
}

func (p *Publisher) syncLocales(ctx context.Context, typ string, rec content.Record, keep, mediaWritten map[string]bool) error {
	if p.model == nil {
		return nil
	}
	coll, ok := p.model.Collections[typ]
	if !ok || coll.Localisation.Effective().Mode == schema.LocaleModeShared {
		return nil
	}
	for _, loc := range p.model.Locales.Supported {
		if loc == p.model.Locales.Default {
			continue
		}
		resolved, _, ok := content.ResolveLocale(p.model, typ, rec, loc, true)
		if !ok {
			continue
		}
		body, assetFiles, err := p.recordBody(ctx, typ, rec, resolved.Data, loc)
		if err != nil {
			return err
		}
		key := typ + "/" + loc + "/" + rec.ID + ".json"
		if err := p.sink.Put(ctx, key, body); err != nil {
			return err
		}
		keep[key] = true
		mdKey := typ + "/" + loc + "/" + rec.ID + ".md"
		if err := p.sink.Put(ctx, mdKey, formatMarkdown(typ, resolved)); err != nil {
			return err
		}
		keep[mdKey] = true
		for _, mk := range slices.Sorted(maps.Keys(assetFiles)) {
			keep[mk] = true
			if mediaWritten[mk] {
				continue
			}
			if err := p.sink.Put(ctx, mk, assetFiles[mk]); err != nil {
				return err
			}
			mediaWritten[mk] = true
		}
	}
	return nil
}

func formatLLMsTxt(types []string) []byte {
	var b strings.Builder
	b.WriteString("# umlaut published content\n\n")
	b.WriteString("Static snapshot objects generated at publish time. Each record is available as `.json` and `.md`.\n")
	if len(types) > 0 {
		b.WriteString("\n## Collections\n\n")
		for _, typ := range types {
			fmt.Fprintf(&b, "- [%s](%s/index.json)\n", typ, typ)
		}
	}
	return []byte(b.String())
}

func formatMarkdown(typ string, rec content.Record) []byte {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "id: %q\n", rec.ID)
	fmt.Fprintf(&b, "type: %q\n", typ)
	if rec.FirstPublishedAt != nil {
		fmt.Fprintf(&b, "first_published_at: %q\n", rec.FirstPublishedAt.UTC().Format(time.RFC3339))
	}
	if rec.LastPublishedAt != nil {
		fmt.Fprintf(&b, "last_published_at: %q\n", rec.LastPublishedAt.UTC().Format(time.RFC3339))
	}
	b.WriteString("---\n\n")
	if title, ok := rec.Data["title"].(string); ok && title != "" {
		fmt.Fprintf(&b, "# %s\n\n", title)
	}
	for _, k := range slices.Sorted(maps.Keys(rec.Data)) {
		if k == "title" {
			continue
		}
		fmt.Fprintf(&b, "**%s:** %v\n\n", k, rec.Data[k])
	}
	return []byte(b.String())
}

// recordBody encodes one snapshot JSON object (id, type, data, optional locale, html and assets) and
// returns the public media files to write under versioned keys (ADR 0069).
func (p *Publisher) recordBody(ctx context.Context, typ string, rec content.Record, data map[string]any, locale string) ([]byte, map[string][]byte, error) {
	obj := map[string]any{"id": rec.ID, "type": typ, "data": data}
	if locale != "" {
		obj["locale"] = locale
	}
	var assets map[string]MediaAsset
	assetFiles := map[string][]byte{}
	var htmlOpts []richtext.HTMLOption
	if p.media != nil {
		for _, mid := range referencedMediaIDs(p.model, typ, rec.ID, data) {
			res, err := p.media.ResolvePublicMedia(ctx, mid)
			if err != nil {
				return nil, nil, fmt.Errorf("resolve public media %s for %s/%s: %w", mid, typ, rec.ID, err)
			}
			if res == nil {
				continue
			}
			if assets == nil {
				assets = make(map[string]MediaAsset)
			}
			assets[mid] = res.Asset
			for k, b := range res.Files {
				assetFiles[k] = b
			}
		}
		if len(assets) > 0 {
			obj["assets"] = assets
		}
		htmlOpts = append(htmlOpts, richtext.WithMediaURL(func(id string) string {
			if a, ok := assets[id]; ok {
				return a.URL
			}
			return ""
		}))
	}
	htmlMap := map[string]string{}
	if p.model != nil {
		if coll, ok := p.model.Collections[typ]; ok {
			if err := collectRichTextHTML(coll.Fields, coll.FieldNames(), data, "", htmlMap, htmlOpts...); err != nil {
				return nil, nil, fmt.Errorf("render rich text of %s/%s: %w", typ, rec.ID, err)
			}
		}
	}
	if len(htmlMap) > 0 {
		obj["html"] = htmlMap
	}
	body, err := json.Marshal(obj)
	if err != nil {
		return nil, nil, fmt.Errorf("encode %s/%s: %w", typ, rec.ID, err)
	}
	return body, assetFiles, nil
}

func collectRichTextHTML(fields map[string]schema.Field, names []string, data map[string]any, prefix string, out map[string]string, opts ...richtext.HTMLOption) error {
	for _, name := range names {
		f, ok := fields[name]
		if !ok {
			continue
		}
		switch f.Type {
		case schema.RichText:
			v, exists := data[name]
			if !exists || v == nil {
				continue
			}
			rendered, err := richtext.RenderHTML(v, opts...)
			if err != nil {
				return err
			}
			out[prefix+name] = rendered
		case schema.Group:
			subFields, subNames := f.Fields, f.FieldNames()
			if f.Repeatable {
				list, _ := data[name].([]any)
				for i, item := range list {
					if m, ok := item.(map[string]any); ok {
						if err := collectRichTextHTML(subFields, subNames, m, prefix+name+"."+strconv.Itoa(i)+".", out, opts...); err != nil {
							return err
						}
					}
				}
			} else if m, ok := data[name].(map[string]any); ok {
				if err := collectRichTextHTML(subFields, subNames, m, prefix+name+".", out, opts...); err != nil {
					return err
				}
			}
		case schema.Blocks:
			list, _ := data[name].([]any)
			for i, item := range list {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				kind, _ := m["type"].(string)
				bdef, exists := f.Blocks[kind]
				if !exists {
					continue
				}
				if err := collectRichTextHTML(bdef.Fields, bdef.FieldNames(), m, prefix+name+"."+strconv.Itoa(i)+".", out, opts...); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

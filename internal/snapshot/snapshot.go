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
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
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
	for _, rec := range recs {
		body, err := json.Marshal(map[string]any{"id": rec.ID, "type": typ, "data": rec.Data})
		if err != nil {
			return fmt.Errorf("encode %s/%s: %w", typ, rec.ID, err)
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
		if err := p.syncLocales(ctx, typ, rec, keep); err != nil {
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
		"generated_at": p.now().UTC().Format(time.RFC3339),
		"types":        types,
	})
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}
	if err := p.sink.Put(ctx, manifestKey, body); err != nil {
		return err
	}
	return p.sink.Put(ctx, llmsKey, formatLLMsTxt(types))
}

func (p *Publisher) syncLocales(ctx context.Context, typ string, rec content.Record, keep map[string]bool) error {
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
		body, err := json.Marshal(map[string]any{"id": rec.ID, "type": typ, "locale": loc, "data": resolved.Data})
		if err != nil {
			return fmt.Errorf("encode %s/%s/%s: %w", typ, loc, rec.ID, err)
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

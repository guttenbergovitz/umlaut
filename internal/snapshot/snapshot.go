// Package snapshot writes the public copy of published records to a Sink: one JSON object per published
// record, an index per type, and a manifest. It implements content.Publisher. Public readers need only these
// objects, so the public path needs no database (ADR 0050).
package snapshot

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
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
)

// Publisher implements content.Publisher on a Sink.
type Publisher struct {
	sink Sink
	now  func() time.Time
}

// New returns a publisher that writes to sink.
func New(sink Sink) *Publisher {
	return &Publisher{sink: sink, now: time.Now}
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
	return p.sink.Put(ctx, manifestKey, body)
}

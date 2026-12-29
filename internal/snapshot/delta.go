package snapshot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// ErrObjectNotFound is returned by VersionedSink.GetVersioned when a key has no object.
var ErrObjectNotFound = errors.New("snapshot: object not found")

// VersionedSink is a Sink that also supports ETag-guarded writes and deletes carrying a monotonic
// version number, so an older slow sync cannot overwrite or delete a newer public object (ADR 0070).
type VersionedSink interface {
	Sink
	// GetVersioned returns the body, current ETag and stored version, or ErrObjectNotFound.
	GetVersioned(ctx context.Context, key string) (body []byte, etag string, version int64, err error)
	// PutVersioned writes body when etag matches the current ETag (or when the key is absent and etag is "").
	PutVersioned(ctx context.Context, key string, body []byte, etag string, version int64) (written bool, err error)
	// DeleteVersioned deletes the key when etag matches the current ETag.
	DeleteVersioned(ctx context.Context, key string, etag string) (deleted bool, err error)
}

var _ content.DeltaPublisher = (*Publisher)(nil)

// ApplyDelta writes only the objects of the changed records (and removes the objects of removed ones),
// then updates the type index and manifest with compare-and-swap retries, without listing the bucket.
func (p *Publisher) ApplyDelta(ctx context.Context, typ string, changes []content.DeltaChange) error {
	vs, ok := p.sink.(VersionedSink)
	if !ok {
		return errors.New("snapshot: sink does not support versioned writes")
	}
	latest := make(map[string]content.DeltaChange, len(changes))
	for _, ch := range changes {
		if prev, exists := latest[ch.ID]; !exists || ch.Version >= prev.Version {
			latest[ch.ID] = ch
		}
	}
	dedup := make([]content.DeltaChange, 0, len(latest))
	for _, ch := range latest {
		dedup = append(dedup, ch)
	}
	slices.SortFunc(dedup, func(a, b content.DeltaChange) int { return strings.Compare(a.ID, b.ID) })
	if len(dedup) == 0 {
		return nil
	}

	maxVer := int64(0)
	for _, ch := range dedup {
		if ch.Version > maxVer {
			maxVer = ch.Version
		}
		if err := p.applyRecordChange(ctx, vs, typ, ch); err != nil {
			return err
		}
	}
	if err := p.updateIndexDelta(ctx, vs, typ, dedup); err != nil {
		return err
	}
	return p.updateManifestDelta(ctx, vs, typ, maxVer)
}

func (p *Publisher) applyRecordChange(ctx context.Context, vs VersionedSink, typ string, ch content.DeltaChange) error {
	writes := map[string][]byte{}
	var deletes []string
	locales := p.nonDefaultLocales(typ)
	if ch.Record != nil {
		body, assetFiles, err := p.recordBody(ctx, typ, *ch.Record, ch.Record.Data, "")
		if err != nil {
			return err
		}
		base := typ + "/" + ch.ID
		writes[base+".json"] = body
		writes[base+".md"] = formatMarkdown(typ, *ch.Record)
		for k, b := range assetFiles {
			writes[k] = b
		}
		writtenLocales := map[string]bool{}
		for _, loc := range locales {
			resolved, _, ok := content.ResolveLocale(p.model, typ, *ch.Record, loc, true)
			if !ok {
				continue
			}
			lbody, lassets, err := p.recordBody(ctx, typ, *ch.Record, resolved.Data, loc)
			if err != nil {
				return err
			}
			lkey := typ + "/" + loc + "/" + ch.ID
			writes[lkey+".json"] = lbody
			writes[lkey+".md"] = formatMarkdown(typ, resolved)
			for k, b := range lassets {
				writes[k] = b
			}
			writtenLocales[loc] = true
		}
		for _, loc := range locales {
			if !writtenLocales[loc] {
				lkey := typ + "/" + loc + "/" + ch.ID
				deletes = append(deletes, lkey+".json", lkey+".md")
			}
		}
	} else {
		deletes = append(deletes, typ+"/"+ch.ID+".json", typ+"/"+ch.ID+".md")
		for _, loc := range locales {
			lkey := typ + "/" + loc + "/" + ch.ID
			deletes = append(deletes, lkey+".json", lkey+".md")
		}
	}
	// Write media variant files and record JSON/MD deterministically by key before index/manifest.
	for _, key := range slices.Sorted(maps.Keys(writes)) {
		if err := putVersionedRetry(ctx, vs, key, writes[key], ch.Version); err != nil {
			return err
		}
	}
	for _, key := range deletes {
		if err := deleteVersionedRetry(ctx, vs, key, ch.Version); err != nil {
			return err
		}
	}
	return nil
}

func (p *Publisher) nonDefaultLocales(typ string) []string {
	if p.model == nil {
		return nil
	}
	coll, ok := p.model.Collections[typ]
	if !ok || coll.Localisation.Effective().Mode == schema.LocaleModeShared {
		return nil
	}
	var out []string
	for _, loc := range p.model.Locales.Supported {
		if loc != p.model.Locales.Default {
			out = append(out, loc)
		}
	}
	return out
}

func putVersionedRetry(ctx context.Context, vs VersionedSink, key string, body []byte, version int64) error {
	const attempts = 5
	for range attempts {
		_, etag, curVer, err := vs.GetVersioned(ctx, key)
		switch {
		case errors.Is(err, ErrObjectNotFound):
			etag = ""
		case err != nil:
			return err
		case curVer > version:
			return nil
		}
		written, err := vs.PutVersioned(ctx, key, body, etag, version)
		if err != nil {
			return err
		}
		if written {
			return nil
		}
	}
	return fmt.Errorf("snapshot: too many write conflicts for %s", key)
}

func deleteVersionedRetry(ctx context.Context, vs VersionedSink, key string, version int64) error {
	const attempts = 5
	for range attempts {
		_, etag, curVer, err := vs.GetVersioned(ctx, key)
		if errors.Is(err, ErrObjectNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if curVer > version {
			return nil
		}
		deleted, err := vs.DeleteVersioned(ctx, key, etag)
		if err != nil {
			return err
		}
		if deleted {
			return nil
		}
	}
	return fmt.Errorf("snapshot: too many delete conflicts for %s", key)
}

type indexDoc struct {
	Type  string   `json:"type"`
	Count int      `json:"count"`
	IDs   []string `json:"ids"`
}

func (p *Publisher) updateIndexDelta(ctx context.Context, vs VersionedSink, typ string, changes []content.DeltaChange) error {
	const attempts = 10
	indexKey := typ + "/" + indexName
	var maxVer int64
	remove := make(map[string]bool, len(changes))
	add := make(map[string]bool, len(changes))
	for _, ch := range changes {
		if ch.Version > maxVer {
			maxVer = ch.Version
		}
		if ch.Record == nil {
			remove[ch.ID] = true
		} else {
			add[ch.ID] = true
		}
	}
	for range attempts {
		body, etag, curVer, err := vs.GetVersioned(ctx, indexKey)
		set := map[string]bool{}
		switch {
		case errors.Is(err, ErrObjectNotFound):
			etag = ""
		case err != nil:
			return err
		default:
			var doc indexDoc
			if decErr := json.Unmarshal(body, &doc); decErr != nil {
				return fmt.Errorf("decode index %s: %w", indexKey, decErr)
			}
			for _, id := range doc.IDs {
				set[id] = true
			}
		}
		for id := range remove {
			delete(set, id)
		}
		for id := range add {
			set[id] = true
		}
		ids := make([]string, 0, len(set))
		for id := range set {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		encoded, err := json.Marshal(indexDoc{Type: typ, Count: len(ids), IDs: ids})
		if err != nil {
			return fmt.Errorf("encode index of %s: %w", typ, err)
		}
		nextVer := max(maxVer, curVer+1)
		written, err := vs.PutVersioned(ctx, indexKey, encoded, etag, nextVer)
		if err != nil {
			return err
		}
		if written {
			return nil
		}
	}
	return fmt.Errorf("snapshot: too many index conflicts for %s", typ)
}

func (p *Publisher) updateManifestDelta(ctx context.Context, vs VersionedSink, typ string, version int64) error {
	const attempts = 10
	for range attempts {
		body, etag, curVer, err := vs.GetVersioned(ctx, manifestKey)
		typeSet := map[string]bool{typ: true}
		switch {
		case errors.Is(err, ErrObjectNotFound):
			etag = ""
		case err != nil:
			return err
		default:
			var doc struct {
				Types []string `json:"types"`
			}
			if decErr := json.Unmarshal(body, &doc); decErr != nil {
				return fmt.Errorf("decode manifest: %w", decErr)
			}
			for _, t := range doc.Types {
				typeSet[t] = true
			}
		}
		types := make([]string, 0, len(typeSet))
		for t := range typeSet {
			types = append(types, t)
		}
		slices.Sort(types)
		encoded, err := json.Marshal(map[string]any{
			"snapshot_version": SnapshotVersion,
			"generated_at":     p.now().UTC().Format(time.RFC3339),
			"types":            types,
		})
		if err != nil {
			return fmt.Errorf("encode manifest: %w", err)
		}
		nextVer := max(version, curVer+1)
		written, err := vs.PutVersioned(ctx, manifestKey, encoded, etag, nextVer)
		if err != nil {
			return err
		}
		if written {
			return putVersionedRetry(ctx, vs, llmsKey, formatLLMsTxt(types), nextVer)
		}
	}
	return errors.New("snapshot: too many manifest conflicts")
}

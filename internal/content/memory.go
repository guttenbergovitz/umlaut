package content

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// MemoryRepository keeps records in process memory. Data is lost on restart (ADR 0005).
type MemoryRepository struct {
	mu        sync.RWMutex
	next      int
	records   map[string]map[string]Record     // type -> id -> record
	revisions map[string]map[string][]Revision // type -> id -> revisions, oldest first
}

// NewMemoryRepository returns an empty in-memory repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		records:   make(map[string]map[string]Record),
		revisions: make(map[string]map[string][]Revision),
	}
}

// Insert implements Repository.
func (r *MemoryRepository) Insert(ctx context.Context, rec Record) (Record, error) {
	return r.insert(ctx, rec, false)
}

// InsertSingleton implements Repository.
func (r *MemoryRepository) InsertSingleton(ctx context.Context, rec Record) (Record, error) {
	return r.insert(ctx, rec, true)
}

func (r *MemoryRepository) insert(ctx context.Context, rec Record, singleton bool) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if singleton && len(r.records[rec.Type]) > 0 {
		return Record{}, ErrSingletonExists
	}
	r.next++
	rec.ID = fmt.Sprintf("%08d", r.next)
	rec.Data = cloneData(rec.Data)
	if rec.Live != nil {
		rec.Live = cloneData(rec.Live)
	}
	if r.records[rec.Type] == nil {
		r.records[rec.Type] = make(map[string]Record)
		r.revisions[rec.Type] = make(map[string][]Revision)
	}
	r.records[rec.Type][rec.ID] = rec
	r.appendRevision(rec, 1, rec.Published)
	return cloneRecord(rec), nil
}

// Update implements Repository.
func (r *MemoryRepository) Update(ctx context.Context, rec Record) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.records[rec.Type][rec.ID]; !ok {
		return ErrNotFound
	}
	rec.Data = cloneData(rec.Data)
	if rec.Live != nil {
		rec.Live = cloneData(rec.Live)
	}
	r.records[rec.Type][rec.ID] = rec
	revs := r.revisions[rec.Type][rec.ID]
	last := revs[len(revs)-1]
	r.appendRevision(rec, last.Seq+1, rec.Published && !last.Published)
	return nil
}

// appendRevision adds a revision for rec and applies the retention bound. Caller holds the lock.
func (r *MemoryRepository) appendRevision(rec Record, seq int, publication bool) {
	revs := r.revisions[rec.Type][rec.ID]
	revs = append(revs, Revision{
		Seq: seq, Published: rec.Published, Publication: publication,
		Data: cloneData(rec.Data), CreatedAt: time.Now().UTC(),
	})
	r.revisions[rec.Type][rec.ID] = pruneRevisions(revs)
}

// pruneRevisions drops the oldest revisions beyond MaxRevisions, except the latest published one
// (see PrunePlan).
func pruneRevisions(revs []Revision) []Revision {
	published := make([]bool, len(revs))
	for i, rv := range revs {
		published[i] = rv.Publication
	}
	gone := map[int]bool{}
	for _, i := range PrunePlan(published) {
		gone[i] = true
	}
	out := make([]Revision, 0, len(revs))
	for i, rv := range revs {
		if !gone[i] {
			out = append(out, rv)
		}
	}
	return out
}

// Revisions implements Repository.
func (r *MemoryRepository) Revisions(ctx context.Context, typ, id string) ([]Revision, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if _, ok := r.records[typ][id]; !ok {
		return nil, ErrNotFound
	}
	src := r.revisions[typ][id]
	out := make([]Revision, 0, len(src))
	for _, rv := range src {
		rv.Data = cloneData(rv.Data)
		out = append(out, rv)
	}
	return out, nil
}

// Get implements Repository.
func (r *MemoryRepository) Get(ctx context.Context, typ, id string) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.records[typ][id]
	if !ok {
		return Record{}, ErrNotFound
	}
	return cloneRecord(rec), nil
}

// List implements Repository.
func (r *MemoryRepository) List(ctx context.Context, typ string) ([]Record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Record, 0, len(r.records[typ]))
	for _, rec := range r.records[typ] {
		out = append(out, cloneRecord(rec))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// cloneData copies the top-level map. Nested values are not copied; the proof of
// concept stores only scalar fields, and ADR 0005 covers the limit.
func cloneData(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneRecord(rec Record) Record {
	rec.Data = cloneData(rec.Data)
	if rec.Live != nil {
		rec.Live = cloneData(rec.Live)
	}
	return rec
}

// Delete implements Repository.
func (r *MemoryRepository) Delete(ctx context.Context, typ, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.records[typ][id]; !ok {
		return ErrNotFound
	}
	delete(r.records[typ], id)
	delete(r.revisions[typ], id)
	return nil
}

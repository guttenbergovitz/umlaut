package content

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// MemoryRepository keeps records in process memory. Data is lost on restart (ADR 0005).
type MemoryRepository struct {
	mu      sync.RWMutex
	next    int
	records map[string]map[string]Record // type -> id -> record
}

// NewMemoryRepository returns an empty in-memory repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{records: make(map[string]map[string]Record)}
}

// Insert implements Repository.
func (r *MemoryRepository) Insert(ctx context.Context, rec Record) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next++
	rec.ID = fmt.Sprintf("%08d", r.next)
	rec.Data = cloneData(rec.Data)
	if r.records[rec.Type] == nil {
		r.records[rec.Type] = make(map[string]Record)
	}
	r.records[rec.Type][rec.ID] = rec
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
	r.records[rec.Type][rec.ID] = rec
	return nil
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
	return rec
}

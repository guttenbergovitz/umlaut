package content

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"sync"
	"time"
)

// MemoryRepository keeps records in process memory. Data is lost on restart (ADR 0005).
type MemoryRepository struct {
	mu         sync.RWMutex
	next       int
	records    map[string]map[string]Record            // type -> id -> record
	revisions  map[string]map[string][]Revision        // type -> id -> revisions, oldest first
	claims     map[string]map[string]map[string]string // type -> field -> value -> record ID
	publicSync map[string]PublicSyncJob                // type+"\x1f"+id -> pending public job
	schedules  map[string]ScheduleEntry                // type+"\x1f"+id -> due schedule index entry
}

// NewMemoryRepository returns an empty in-memory repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		records:    make(map[string]map[string]Record),
		revisions:  make(map[string]map[string][]Revision),
		claims:     make(map[string]map[string]map[string]string),
		publicSync: make(map[string]PublicSyncJob),
		schedules:  make(map[string]ScheduleEntry),
	}
}

// SetSlugClaims implements Repository.
func (r *MemoryRepository) SetSlugClaims(ctx context.Context, typ, id string, claims map[string]string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.checkClaims(typ, id, claims); err != nil {
		return err
	}
	r.setClaims(typ, id, claims)
	return nil
}

// SlugOwner implements Repository.
func (r *MemoryRepository) SlugOwner(ctx context.Context, typ, field, value string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.claims[typ][field][value]
	if !ok {
		return "", ErrNotFound
	}
	return id, nil
}

// checkClaims reports the first value of claims that a record other than id holds. Caller holds the lock.
func (r *MemoryRepository) checkClaims(typ, id string, claims map[string]string) error {
	for field, value := range claims {
		if owner, ok := r.claims[typ][field][value]; ok && owner != id {
			return &SlugClaimedError{Field: field}
		}
	}
	return nil
}

// setClaims replaces the claims of record id. Caller holds the lock and has checked them.
func (r *MemoryRepository) setClaims(typ, id string, claims map[string]string) {
	r.releaseClaims(typ, id)
	for field, value := range claims {
		if r.claims[typ] == nil {
			r.claims[typ] = make(map[string]map[string]string)
		}
		if r.claims[typ][field] == nil {
			r.claims[typ][field] = make(map[string]string)
		}
		r.claims[typ][field][value] = id
	}
}

// releaseClaims drops every claim the record holds. The caller holds the lock.
func (r *MemoryRepository) releaseClaims(typ, id string) {
	for _, values := range r.claims[typ] {
		for value, owner := range values {
			if owner == id {
				delete(values, value)
			}
		}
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
	if err := r.checkClaims(rec.Type, "", rec.Claims); err != nil {
		return Record{}, err
	}
	r.next++
	rec.ID = fmt.Sprintf("%08d", r.next)
	r.setClaims(rec.Type, rec.ID, rec.Claims)
	rec.Claims = nil
	r.setPublicJob(rec.PublicSync)
	rec.PublicSync = nil
	rec = cloneRecord(rec)
	Stamp(ctx, &rec)
	if r.records[rec.Type] == nil {
		r.records[rec.Type] = make(map[string]Record)
		r.revisions[rec.Type] = make(map[string][]Revision)
	}
	r.records[rec.Type][rec.ID] = rec
	r.syncScheduleEntry(rec)
	r.appendRevision(rec, 1, rec.Published, Actor(ctx))
	return cloneRecord(rec), nil
}

// Update implements Repository.
func (r *MemoryRepository) Update(ctx context.Context, rec Record) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	prev, ok := r.records[rec.Type][rec.ID]
	if !ok {
		return ErrNotFound
	}
	if rec.Claims != nil {
		if err := r.checkClaims(rec.Type, rec.ID, rec.Claims); err != nil {
			return err
		}
		r.setClaims(rec.Type, rec.ID, rec.Claims)
	}
	rec.Claims = nil
	r.setPublicJob(rec.PublicSync)
	rec.PublicSync = nil
	rec = cloneRecord(rec)
	Stamp(ctx, &rec)
	r.records[rec.Type][rec.ID] = rec
	r.syncScheduleEntry(rec)
	revs := r.revisions[rec.Type][rec.ID]
	last := revs[len(revs)-1]
	r.appendRevision(rec, last.Seq+1, Publishes(prev, rec), Actor(ctx))
	return nil
}

// appendRevision adds a revision for rec and applies the retention bound. Caller holds the lock.
func (r *MemoryRepository) appendRevision(rec Record, seq int, publication bool, author string) {
	revs := r.revisions[rec.Type][rec.ID]
	revs = append(revs, Revision{
		Seq: seq, Published: rec.Published, Publication: publication,
		Data: cloneData(rec.Data), Translations: cloneTranslations(rec.Translations), CreatedAt: time.Now().UTC(),
		Author: author, Schedule: cloneSchedule(rec.Schedule),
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
		rv.Translations = cloneTranslations(rv.Translations)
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

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}

// cloneTranslations copies each locale's map; nil stays nil.
func cloneTranslations(in map[string]map[string]any) map[string]map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]map[string]any, len(in))
	for loc, overlay := range in {
		out[loc] = cloneData(overlay)
	}
	return out
}

func cloneRecord(rec Record) Record {
	rec.Data = cloneData(rec.Data)
	if rec.Live != nil {
		rec.Live = cloneData(rec.Live)
	}
	rec.FirstPublishedAt = cloneTimePtr(rec.FirstPublishedAt)
	rec.LastPublishedAt = cloneTimePtr(rec.LastPublishedAt)
	rec.DeletedAt = cloneTimePtr(rec.DeletedAt)
	rec.UpdatedAt = cloneTimePtr(rec.UpdatedAt)
	if rec.Review != nil {
		review := *rec.Review
		review.RequestedBy = slices.Clone(review.RequestedBy)
		rec.Review = &review
	}
	rec.Translations = cloneTranslations(rec.Translations)
	rec.LiveTranslations = cloneTranslations(rec.LiveTranslations)
	rec.Schedule = cloneSchedule(rec.Schedule)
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
	delete(r.schedules, typ+"\x1f"+id)
	r.releaseClaims(typ, id)
	return nil
}

var _ PublicSyncRepository = (*MemoryRepository)(nil)

func (r *MemoryRepository) setPublicJob(job *PublicSyncJob) {
	if job == nil {
		return
	}
	r.publicSync[job.Type+"\x1f"+job.ID] = *job
}

// PendingPublicSync implements PublicSyncRepository.
func (r *MemoryRepository) PendingPublicSync(ctx context.Context, limit int) ([]PublicSyncJob, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]PublicSyncJob, 0, len(r.publicSync))
	for _, j := range r.publicSync {
		out = append(out, j)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].ID < out[j].ID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ClearPublicSync implements PublicSyncRepository.
func (r *MemoryRepository) ClearPublicSync(ctx context.Context, jobs []PublicSyncJob) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, j := range jobs {
		key := j.Type + "\x1f" + j.ID
		if cur, ok := r.publicSync[key]; ok && cur.Version <= j.Version {
			delete(r.publicSync, key)
		}
	}
	return nil
}

// PutPublicSync implements PublicSyncRepository.
func (r *MemoryRepository) PutPublicSync(ctx context.Context, job PublicSyncJob) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	key := job.Type + "\x1f" + job.ID
	if cur, ok := r.publicSync[key]; !ok || cur.Version <= job.Version {
		r.publicSync[key] = job
	}
	return nil
}

func (r *MemoryRepository) syncScheduleEntry(rec Record) {
	key := rec.Type + "\x1f" + rec.ID
	if due, ok := rec.Schedule.EarliestDue(); ok {
		r.schedules[key] = ScheduleEntry{
			Type: rec.Type, ID: rec.ID, DueAt: due, PublishAt: cloneTimePtr(rec.Schedule.PublishAt),
			ExpireAt: cloneTimePtr(rec.Schedule.ExpireAt), PinnedSeq: rec.Schedule.PinnedSeq, Version: rec.Schedule.Version,
		}
		return
	}
	delete(r.schedules, key)
}

var _ ScheduleRepository = (*MemoryRepository)(nil)

// DueSchedules implements ScheduleRepository without scanning records.
func (r *MemoryRepository) DueSchedules(ctx context.Context, now time.Time, limit int) ([]ScheduleEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if limit <= 0 {
		limit = 50
	}
	var out []ScheduleEntry
	for _, e := range r.schedules {
		if !e.DueAt.After(now) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].DueAt.Equal(out[j].DueAt) {
			return out[i].DueAt.Before(out[j].DueAt)
		}
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// DropScheduleEntry implements ScheduleRepository.
func (r *MemoryRepository) DropScheduleEntry(ctx context.Context, typ, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.schedules, typ+"\x1f"+id)
	return nil
}

// ApplyScheduleOutcome implements ScheduleRepository with an atomic version guard.
func (r *MemoryRepository) ApplyScheduleOutcome(ctx context.Context, typ, id string, expectedVersion int64, o ScheduleOutcome) (Record, bool, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.records[typ][id]
	if !ok || cur.Schedule == nil || cur.Schedule.Version != expectedVersion {
		return Record{}, false, nil
	}
	next := cloneRecord(cur)
	next.Claims = nil
	o.ApplyToRecord(&next)
	next.PublicSync = nil
	if o.Claims != nil {
		if err := r.checkClaims(typ, id, o.Claims); err != nil {
			return Record{}, false, err
		}
		r.setClaims(typ, id, o.Claims)
	}
	Stamp(ctx, &next)
	r.records[typ][id] = next
	r.syncScheduleEntry(next)
	if o.Job != nil {
		r.publicSync[o.Job.Type+"\x1f"+o.Job.ID] = *o.Job
	}
	revs := r.revisions[typ][id]
	r.appendRevision(next, revs[len(revs)-1].Seq+1, Publishes(cur, next), Actor(ctx))
	return cloneRecord(next), true, nil
}

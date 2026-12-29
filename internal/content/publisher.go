package content

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ErrPublicCopy is returned when a publisher without delta support could not write the public copy after
// the record change committed. Delta publishers (ADR 0070) report public_copy_pending on the record instead.
var ErrPublicCopy = errors.New("the public copy could not be written; publish again to retry")

// Publisher receives the public copy of a type after its published set changes (ADR 0050).
type Publisher interface {
	// Sync makes the public copy of typ match live: the published records of that type, each in its
	// public form. A record that is not in live must have no public copy.
	Sync(ctx context.Context, typ string, live []Record) error
}

// SetPublisher sets where the public copy goes. Without one, nothing is written.
func (s *Service) SetPublisher(p Publisher) { s.publisher = p }

// syncPublic brings the public copy of typ up to date with the repository.
func (s *Service) syncPublic(ctx context.Context, typ string) error {
	if s.publisher == nil {
		return nil
	}
	recs, err := s.repo.List(ctx, typ)
	if err != nil {
		return err
	}
	var live []Record
	for _, r := range recs {
		if r.Published {
			live = append(live, r.public())
		}
	}
	if err := s.publisher.Sync(ctx, typ, live); err != nil {
		return fmt.Errorf("%w: %w", ErrPublicCopy, err)
	}
	return nil
}

// SyncPublic writes the public copy of every type (full reconciliation, ADR 0070). It also clears
// pending sync markers that existed when it started. Call it once after SetPublisher, and from
// scheduled reconciliation triggers.
func (s *Service) SyncPublic(ctx context.Context) error {
	var snapshotJobs []PublicSyncJob
	psr, tracks := s.repo.(PublicSyncRepository)
	if tracks {
		jobs, err := psr.PendingPublicSync(ctx, 10000)
		if err == nil {
			snapshotJobs = jobs
		}
	}
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return lockErr
	}
	for _, typ := range s.TypeNames() {
		if err := s.syncPublic(ctx, typ); err != nil {
			unlock()
			return err
		}
	}
	unlock()
	if tracks && len(snapshotJobs) > 0 {
		if err := psr.ClearPublicSync(ctx, snapshotJobs); err != nil {
			return err
		}
	}
	return nil
}

// publicSyncBatch is how many records one delta carries. Markers are cleared after each batch, so a run
// that is cut off keeps its progress and one bad record holds back only its own batch.
const publicSyncBatch = 25

// ReconcilePublic retries pending public-copy deliveries without rewriting unchanged records (ADR 0070).
// The schedule loop, the worker Lambda and `umlaut worker schedules` call it on every run.
func (s *Service) ReconcilePublic(ctx context.Context) error {
	psr, tracks := s.repo.(PublicSyncRepository)
	dp, delta := s.publisher.(DeltaPublisher)
	if !tracks || !delta {
		return nil
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	failed, err := s.applyPendingJobsLocked(ctx, psr, dp, nil)
	if err != nil {
		return fmt.Errorf("list pending public copies: %w", err)
	}
	if len(failed) > 0 {
		names := make([]string, 0, len(failed))
		for t := range failed {
			names = append(names, t)
		}
		slices.Sort(names)
		return fmt.Errorf("public delta failed for types: %s", strings.Join(names, ", "))
	}
	return nil
}

func (s *Service) nextPublicVersion() int64 {
	s.versionMu.Lock()
	defer s.versionMu.Unlock()
	v := s.now().UTC().UnixNano()
	if v <= s.lastPublicVer {
		v = s.lastPublicVer + 1
	}
	s.lastPublicVer = v
	return v
}

// trackPublic prepares a pending job for a write that changes the published state. Returns nil when
// incremental delivery is unavailable and the caller should fall back to syncPublic.
func (s *Service) trackPublicVersion(typ, id string, remove bool, version int64) *PublicSyncJob {
	if s.publisher == nil {
		return nil
	}
	if _, ok := s.repo.(PublicSyncRepository); !ok {
		return nil
	}
	if _, ok := s.publisher.(DeltaPublisher); !ok {
		return nil
	}
	return &PublicSyncJob{Type: typ, ID: id, Version: version, Remove: remove}
}

// afterPublicRecord delivers the public copy after a committed publish, unpublish or trash. When the
// repository tracks sync jobs and the publisher applies deltas, delivery runs outside the write lock
// and S3 failures mark the record's public_copy_pending instead of failing the committed publish.
func (s *Service) afterPublicRecord(ctx context.Context, typ string, rec Record, job *PublicSyncJob) (Record, error) {
	if job != nil {
		dp := s.publisher.(DeltaPublisher)
		psr := s.repo.(PublicSyncRepository)
		s.syncMu.Lock()
		failed, _ := s.applyPendingJobsLocked(ctx, psr, dp, job)
		s.syncMu.Unlock()
		if failed[typ] {
			rec.PublicPending = true
		}
		return rec, nil
	}
	if err := s.syncPublic(ctx, typ); err != nil {
		return rec, err
	}
	return rec, nil
}

// afterPublicDelete removes a hard-deleted record's public objects outside the write lock. A failed
// removal leaves a tombstone job for retry and still returns nil, because the record row is gone.
func (s *Service) afterPublicDelete(ctx context.Context, typ string, job *PublicSyncJob) error {
	if job != nil {
		dp := s.publisher.(DeltaPublisher)
		psr := s.repo.(PublicSyncRepository)
		s.syncMu.Lock()
		failed, _ := s.applyPendingJobsLocked(ctx, psr, dp, job)
		s.syncMu.Unlock()
		if failed[typ] {
			_ = psr.PutPublicSync(ctx, *job)
		}
		return nil
	}
	return s.syncPublic(ctx, typ)
}

// applyPendingJobsLocked runs under syncMu and delivers all pending jobs plus extra. It returns the set
// of type names whose record read, delta or marker cleanup failed, and the error of listing pending jobs;
// extra is delivered even when listing fails.
func (s *Service) applyPendingJobsLocked(ctx context.Context, psr PublicSyncRepository, dp DeltaPublisher, extra *PublicSyncJob) (map[string]bool, error) {
	merged := map[string]PublicSyncJob{}
	jobs, listErr := psr.PendingPublicSync(ctx, 500)
	if listErr == nil {
		for _, j := range jobs {
			merged[j.Type+"\x1f"+j.ID] = j
		}
	}
	if extra != nil {
		key := extra.Type + "\x1f" + extra.ID
		if prev, ok := merged[key]; !ok || prev.Version <= extra.Version {
			merged[key] = *extra
		}
	}
	failedTypes := map[string]bool{}
	type pendingChange struct {
		job    PublicSyncJob
		change DeltaChange
	}
	byType := map[string][]pendingChange{}
	for _, j := range merged {
		ch := DeltaChange{ID: j.ID, Version: j.Version}
		if !j.Remove {
			pub, getErr := s.publicForm(ctx, j.Type, j.ID)
			if getErr != nil {
				// The record is unknown, not gone: keep the marker instead of removing public objects.
				failedTypes[j.Type] = true
				continue
			}
			ch.Record = pub
		}
		byType[j.Type] = append(byType[j.Type], pendingChange{job: j, change: ch})
	}
	for _, typ := range slices.Sorted(maps.Keys(byType)) {
		pending := byType[typ]
		slices.SortFunc(pending, func(a, b pendingChange) int { return strings.Compare(a.job.ID, b.job.ID) })
		for batch := range slices.Chunk(pending, publicSyncBatch) {
			changes := make([]DeltaChange, len(batch))
			done := make([]PublicSyncJob, len(batch))
			for i, p := range batch {
				changes[i], done[i] = p.change, p.job
			}
			if err := s.deliver(ctx, dp, typ, changes); err != nil {
				failedTypes[typ] = true
				continue
			}
			if err := psr.ClearPublicSync(ctx, done); err != nil {
				failedTypes[typ] = true
			}
		}
	}
	return failedTypes, listErr
}

// publicForm returns the public form of a stored record, or nil when it is not public.
func (s *Service) publicForm(ctx context.Context, typ, id string) (*Record, error) {
	rec, err := s.repo.Get(ctx, typ, id)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !rec.Published || rec.DeletedAt != nil {
		return nil, nil
	}
	pub := rec.public()
	return &pub, nil
}

// deliver applies changes and then reads each record again. Another process may have published or
// withdrawn it meanwhile, and a deleted object keeps no version that would stop an older write, so a
// record whose public state moved is applied again. The version is kept: a newer object stays in place.
func (s *Service) deliver(ctx context.Context, dp DeltaPublisher, typ string, changes []DeltaChange) error {
	const attempts = 3
	for range attempts {
		if err := dp.ApplyDelta(ctx, typ, changes); err != nil {
			return err
		}
		var moved []DeltaChange
		for _, ch := range changes {
			now, err := s.publicForm(ctx, typ, ch.ID)
			if err != nil {
				return err
			}
			if (now == nil) != (ch.Record == nil) {
				moved = append(moved, DeltaChange{ID: ch.ID, Record: now, Version: ch.Version})
			}
		}
		if len(moved) == 0 {
			return nil
		}
		changes = moved
	}
	return fmt.Errorf("public state of %s keeps changing", typ)
}

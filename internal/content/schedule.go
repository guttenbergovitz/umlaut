package content

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// ErrScheduleVersionMismatch is returned when a schedule write names an expected schedule_version
// that no longer matches the stored schedule (ADR 0073).
var ErrScheduleVersionMismatch = errors.New("the schedule changed since the schedule_version you read")

// Schedule pins a draft revision and its publication and/or expiry UTC deadlines (ADR 0046, ADR 0073).
type Schedule struct {
	PublishAt *time.Time `json:"publish_at,omitempty"`
	ExpireAt  *time.Time `json:"expire_at,omitempty"`
	PinnedSeq int        `json:"pinned_seq"`
	Version   int64      `json:"version"`
	Failure   string     `json:"failure,omitempty"`
}

// EarliestDue returns the earliest non-nil deadline in UTC, or false when no deadline is set.
func (s *Schedule) EarliestDue() (time.Time, bool) {
	if s == nil {
		return time.Time{}, false
	}
	var best time.Time
	if s.PublishAt != nil {
		best = s.PublishAt.UTC()
	}
	if s.ExpireAt != nil && (best.IsZero() || s.ExpireAt.UTC().Before(best)) {
		best = s.ExpireAt.UTC()
	}
	if best.IsZero() {
		return time.Time{}, false
	}
	return best, true
}

// ScheduleEntry is one row of the due-work index (ADR 0073, Option D1).
type ScheduleEntry struct {
	Type      string
	ID        string
	DueAt     time.Time
	PublishAt *time.Time
	ExpireAt  *time.Time
	PinnedSeq int
	Version   int64
}

// ScheduleRepository maintains a due-work index atomically with record writes. All three built-in
// repositories implement it and synchronise the index from rec.Schedule in the same transaction as
// Insert/Update and remove it on Delete.
type ScheduleOutcomeKind int

const (
	// SchedulePublish copies pinned data into Live, keeping the current draft Data untouched.
	SchedulePublish ScheduleOutcomeKind = iota + 1
	// ScheduleExpire unpublishes the record.
	ScheduleExpire
	// ScheduleFail records Schedule.Failure and leaves publication and draft data unchanged.
	ScheduleFail
)

// ScheduleOutcome is the decided outcome of one due schedule entry to commit conditionally.
type ScheduleOutcome struct {
	Kind         ScheduleOutcomeKind
	Data         map[string]any
	Translations map[string]map[string]any
	At           time.Time
	// NextSchedule is the next schedule state (cleared PublishAt as appropriate, bumped Version).
	NextSchedule Schedule
	// Job, when non-nil, records the pending public snapshot job in the same transaction (ADR 0070).
	Job *PublicSyncJob
	// Claims, when not nil, replace the record's slug claims in the same transaction, as on Record.
	Claims map[string]string
}

type ScheduleRepository interface {
	// DueSchedules returns index entries with DueAt <= now ordered by DueAt ascending, up to limit (no Scan).
	DueSchedules(ctx context.Context, now time.Time, limit int) ([]ScheduleEntry, error)
	// DropScheduleEntry removes an orphaned index entry (for example when the record no longer exists).
	DropScheduleEntry(ctx context.Context, typ, id string) error
	// ApplyScheduleOutcome commits outcome in one transaction only if the stored record exists and its
	// Schedule.Version still equals expectedVersion. It applies outcome on the freshly read record so a
	// newer draft Data/Translations is never overwritten, syncs the due index and appends a revision.
	// Returns (record, true, nil) when applied and (Record{}, false, nil) when the version/record moved on.
	ApplyScheduleOutcome(ctx context.Context, typ, id string, expectedVersion int64, outcome ScheduleOutcome) (Record, bool, error)
}

func cloneSchedule(in *Schedule) *Schedule {
	if in == nil {
		return nil
	}
	out := *in
	out.PublishAt = cloneTimePtr(in.PublishAt)
	out.ExpireAt = cloneTimePtr(in.ExpireAt)
	return &out
}

func scheduleVersionOf(sc *Schedule) int64 {
	if sc == nil {
		return 0
	}
	return sc.Version
}

func clearScheduleDeadlines(rec *Record) {
	if rec.Schedule == nil {
		return
	}
	if rec.Schedule.PublishAt == nil && rec.Schedule.ExpireAt == nil {
		return
	}
	rec.Schedule.PublishAt = nil
	rec.Schedule.ExpireAt = nil
	rec.Schedule.Version++
}

// SetSchedule pins the current draft revision and sets UTC publish and/or expiry deadlines (ADR 0073).
// expectedVersion >= 0 requires the current schedule.Version to match (0 for no schedule yet); pass -1
// to skip the schedule_version check (If-Match on the draft revision still applies). It leaves live
// untouched and emits no snapshot delta or change webhook.
func (s *Service) SetSchedule(ctx context.Context, typ, id string, publishAt, expireAt *time.Time, expectedVersion int64) (Record, error) {
	if _, err := s.collection(typ); err != nil {
		return Record{}, err
	}
	var pubUTC, expUTC *time.Time
	if publishAt != nil {
		t := publishAt.UTC()
		pubUTC = &t
	}
	if expireAt != nil {
		t := expireAt.UTC()
		expUTC = &t
	}
	if pubUTC == nil && expUTC == nil {
		return Record{}, &ValidationError{Errors: []schema.FieldError{{Field: "publish_at", Message: "set publish_at or expire_at, or cancel the schedule"}}}
	}
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return Record{}, lockErr
	}
	defer unlock()
	if err := s.checkExpected(ctx, typ, id); err != nil {
		return Record{}, err
	}
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	curVer := scheduleVersionOf(rec.Schedule)
	if expectedVersion >= 0 && curVer != expectedVersion {
		return Record{}, fmt.Errorf("%w (current schedule_version %d)", ErrScheduleVersionMismatch, curVer)
	}
	if pubUTC != nil {
		// Only content eligible for publication may be scheduled on approval workflows (ADR 0073).
		if appErr := s.approved(rec); appErr != nil {
			return Record{}, appErr
		}
	}
	seq, err := s.DraftRevision(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	rec.Schedule = &Schedule{PublishAt: pubUTC, ExpireAt: expUTC, PinnedSeq: seq, Version: curVer + 1}
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, err
	}
	return rec, nil
}

// CancelSchedule clears pending deadlines and advances schedule_version, with the same version check
// convention as SetSchedule. It never changes live.
func (s *Service) CancelSchedule(ctx context.Context, typ, id string, expectedVersion int64) (Record, error) {
	if _, err := s.collection(typ); err != nil {
		return Record{}, err
	}
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return Record{}, lockErr
	}
	defer unlock()
	if err := s.checkExpected(ctx, typ, id); err != nil {
		return Record{}, err
	}
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	curVer := scheduleVersionOf(rec.Schedule)
	if expectedVersion >= 0 && curVer != expectedVersion {
		return Record{}, fmt.Errorf("%w (current schedule_version %d)", ErrScheduleVersionMismatch, curVer)
	}
	if rec.Schedule == nil || (rec.Schedule.PublishAt == nil && rec.Schedule.ExpireAt == nil && rec.Schedule.Failure == "") {
		return rec, nil
	}
	rec.Schedule.PublishAt = nil
	rec.Schedule.ExpireAt = nil
	rec.Schedule.Failure = ""
	rec.Schedule.Version = curVer + 1
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, err
	}
	return rec, nil
}

// ApplyDueSchedules processes one bounded batch of due index entries, taking the content write lock
// per record and releasing it before any public snapshot or webhook I/O (ADR 0073). Returns the number
// of schedules applied (published or expired) and a joined error of transient failures left for retry.
func (s *Service) ApplyDueSchedules(ctx context.Context, now time.Time, batchSize int) (int, error) {
	srepo, ok := s.repo.(ScheduleRepository)
	if !ok {
		return 0, nil
	}
	if batchSize <= 0 {
		batchSize = 50
	}
	nowUTC := now.UTC()
	entries, err := srepo.DueSchedules(ctx, nowUTC, batchSize)
	if err != nil {
		return 0, err
	}
	applied := 0
	var errs []error
	for _, entry := range entries {
		if ctx.Err() != nil {
			break
		}
		ok, runErr := s.applyDueOne(ctx, srepo, entry, nowUTC)
		if ok {
			applied++
		}
		if runErr != nil {
			errs = append(errs, runErr)
		}
	}
	return applied, errors.Join(errs...)
}

func (s *Service) applyDueOne(ctx context.Context, srepo ScheduleRepository, entry ScheduleEntry, now time.Time) (bool, error) {
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return false, lockErr
	}
	rec, err := s.repo.Get(ctx, entry.Type, entry.ID)
	gone := errors.Is(err, ErrNotFound)
	if err != nil && !gone {
		// The record is unknown, not gone: keep the entry for the next run.
		unlock()
		return false, err
	}
	if gone || rec.DeletedAt != nil || rec.Schedule == nil || (rec.Schedule.PublishAt == nil && rec.Schedule.ExpireAt == nil) {
		unlock()
		_ = srepo.DropScheduleEntry(ctx, entry.Type, entry.ID)
		return false, nil
	}
	if rec.Schedule.Version != entry.Version {
		unlock()
		return false, nil
	}
	sc := *cloneSchedule(rec.Schedule)
	wasPublished := rec.Published
	expireDue := sc.ExpireAt != nil && !now.Before(sc.ExpireAt.UTC())
	publishDue := sc.PublishAt != nil && !now.Before(sc.PublishAt.UTC())

	if expireDue {
		// Expiry wins when both deadlines passed (ADR 0046). The lock is held until the commit, as its claims come from rec.
		nextSc := sc
		nextSc.PublishAt, nextSc.ExpireAt, nextSc.Failure = nil, nil, ""
		nextSc.Version = entry.Version + 1
		pubVer := s.nextPublicVersion()
		job := s.trackPublicVersion(entry.Type, entry.ID, true, pubVer)
		outcome := ScheduleOutcome{Kind: ScheduleExpire, At: now, NextSchedule: nextSc, Job: job}
		outcome.Claims = s.claimsAfter(rec, outcome)
		updated, applied, applyErr := srepo.ApplyScheduleOutcome(ctx, entry.Type, entry.ID, entry.Version, outcome)
		if errors.Is(applyErr, ErrSlugClaimed) {
			// As in Unpublish: a record that never held its slugs still expires.
			outcome.Claims = nil
			updated, applied, applyErr = srepo.ApplyScheduleOutcome(ctx, entry.Type, entry.ID, entry.Version, outcome)
		}
		unlock()
		if applyErr != nil || !applied {
			return false, applyErr
		}
		_, pubErr := s.afterPublicRecord(ctx, entry.Type, updated, job)
		if wasPublished {
			s.emitChange(ctx, PublicChange{Event: ChangeUnpublished, Type: entry.Type, ID: entry.ID, Version: changeVersionString(pubVer), At: now})
		}
		return true, pubErr
	}
	if !publishDue {
		unlock()
		return false, nil
	}

	revs, revErr := s.repo.Revisions(ctx, entry.Type, entry.ID)
	if revErr != nil {
		unlock()
		return false, revErr
	}
	pinIdx := -1
	for i := range revs {
		if revs[i].Seq == sc.PinnedSeq {
			pinIdx = i
			break
		}
	}
	coll, collErr := s.collection(entry.Type)
	if collErr != nil {
		unlock()
		return false, collErr
	}
	var reasons []string
	if pinIdx < 0 {
		reasons = append(reasons, fmt.Sprintf("pinned revision %d is no longer kept", sc.PinnedSeq))
	} else {
		cand := rec
		cand.Data = cloneData(revs[pinIdx].Data)
		cand.Translations = cloneTranslations(revs[pinIdx].Translations)
		// Review eligibility is checked against the pinned content digest via ReviewState().
		if appErr := s.approved(cand); appErr != nil {
			reasons = append(reasons, appErr.Error())
		}
		if dataErr := checkData(coll, cand.Data); dataErr != nil {
			reasons = append(reasons, dataErr.Error())
		}
		refs, refsErr := s.refProblems(ctx, coll, cand.Data)
		if refsErr != nil {
			// Transient reference lookup storage failure: keep the deadline for the next run.
			unlock()
			return false, refsErr
		}
		if len(refs) > 0 {
			reasons = append(reasons, (&ValidationError{Errors: refs}).Error())
		}
		// Another record may have taken the slug since the draft was pinned.
		used, usedErr := s.slugProblems(ctx, entry.Type, entry.ID, coll, cand.Data)
		if usedErr != nil {
			unlock()
			return false, usedErr
		}
		if len(used) > 0 {
			reasons = append(reasons, (&ValidationError{Errors: used}).Error())
		}
	}
	if len(reasons) > 0 {
		msg := strings.Join(reasons, "; ")
		if len(msg) > 600 {
			msg = msg[:600] + "..."
		}
		nextSc := sc
		nextSc.Failure = msg
		nextSc.PublishAt, nextSc.ExpireAt = nil, nil
		nextSc.Version = entry.Version + 1
		unlock()
		_, _, casErr := srepo.ApplyScheduleOutcome(ctx, entry.Type, entry.ID, entry.Version, ScheduleOutcome{
			Kind: ScheduleFail, At: now, NextSchedule: nextSc,
		})
		return false, casErr
	}

	nextSc := sc
	nextSc.PublishAt, nextSc.Failure = nil, ""
	nextSc.Version = entry.Version + 1
	pubVer := s.nextPublicVersion()
	job := s.trackPublicVersion(entry.Type, entry.ID, false, pubVer)
	outcome := ScheduleOutcome{
		Kind: SchedulePublish, Data: revs[pinIdx].Data, Translations: revs[pinIdx].Translations,
		At: now, NextSchedule: nextSc, Job: job,
	}
	outcome.Claims = s.claimsAfter(rec, outcome)
	updated, applied, applyErr := srepo.ApplyScheduleOutcome(ctx, entry.Type, entry.ID, entry.Version, outcome)
	unlock()
	if applyErr != nil || !applied {
		return false, applyErr
	}
	_, pubErr := s.afterPublicRecord(ctx, entry.Type, updated, job)
	s.emitChange(ctx, PublicChange{Event: ChangePublished, Type: entry.Type, ID: entry.ID, Version: changeVersionString(pubVer), At: now})
	return true, pubErr
}

// claimsAfter are the slug claims of rec once the outcome is applied to it.
func (s *Service) claimsAfter(rec Record, o ScheduleOutcome) map[string]string {
	o.ApplyToRecord(&rec)
	return claimsOf(s.model.Collections[rec.Type], rec)
}

// ApplyToRecord applies the outcome on a fresh stored record copy, setting Live/publication fields
// according to Kind and storing NextSchedule. It never changes the draft Data or Translations.
func (o ScheduleOutcome) ApplyToRecord(next *Record) {
	ts := o.At.UTC()
	switch o.Kind {
	case SchedulePublish:
		if next.FirstPublishedAt == nil {
			first := ts
			next.FirstPublishedAt = &first
		}
		last := ts
		next.LastPublishedAt = &last
		next.Published = true
		next.Live = cloneData(o.Data)
		next.LiveTranslations = cloneTranslations(o.Translations)
	case ScheduleExpire:
		next.Published = false
		next.Live = nil
		next.LiveTranslations = nil
	case ScheduleFail:
		// Only Schedule (Failure and cleared deadlines) changes.
	}
	next.Schedule = cloneSchedule(&o.NextSchedule)
}

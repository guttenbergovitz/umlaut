package content

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// ValidationError lists every problem with a record that was refused.
type ValidationError struct {
	Errors []schema.FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Errors))
	for _, fe := range e.Errors {
		parts = append(parts, fe.Error())
	}
	return "invalid record: " + strings.Join(parts, "; ")
}

// Service applies the content model to records.
type Service struct {
	model *schema.Model
	repo  Repository
	// writeMu serialises writes, so a reference check and the write it guards see the same
	// records (ADR 0015). It covers one process; several processes need storage locking.
	writeMu sync.Mutex
	// locker extends writeMu across processes (ADR 0054); nil for a single process.
	locker Locker
	// publisher receives the public copy after a publish, unpublish or delete; nil writes none.
	publisher Publisher
	// notifier receives public-change signals outside the write lock; nil disables them (ADR 0074).
	notifier ChangeNotifier
	// syncMu serialises delta deliveries and their dirty-marker cleanup outside writeMu (ADR 0070).
	syncMu sync.Mutex
	// versionMu guards lastPublicVer, a strictly increasing per-process public change version.
	versionMu     sync.Mutex
	lastPublicVer int64
	// now returns the current time for publication and trash timestamps.
	now func() time.Time
}

// ErrReferenced is returned when a record cannot be deleted because another record names it.
var ErrReferenced = errors.New("record is referenced by another record")

// ReferencedError names the first record that blocks a delete.
type ReferencedError struct {
	Type  string
	ID    string
	Field string
}

func (e *ReferencedError) Error() string {
	return fmt.Sprintf("referenced by %s %s in field %s", e.Type, e.ID, e.Field)
}

// Unwrap lets errors.Is match ErrReferenced.
func (e *ReferencedError) Unwrap() error { return ErrReferenced }

// NewService returns a service that checks records against model and stores them in repo.
func NewService(model *schema.Model, repo Repository) *Service {
	return &Service{model: model, repo: repo, now: time.Now}
}

// SetClock sets the clock used for publication and Trash timestamps. Nil restores time.Now.
func (s *Service) SetClock(now func() time.Time) {
	if now == nil {
		s.now = time.Now
		return
	}
	s.now = now
}

// Locker is a lock held across processes. Lock waits until it is free or ctx ends and returns
// the function that releases it.
type Locker interface {
	Lock(ctx context.Context) (unlock func(), err error)
}

// ErrBusy is returned when another process kept the write lock too long.
var ErrBusy = errors.New("another write is in progress; try again")

// SetLocker makes writes exclusive across processes that share the storage. Nil, the default,
// locks this process only.
func (s *Service) SetLocker(l Locker) { s.locker = l }

// lock takes the process lock, then the shared one if there is one.
func (s *Service) lock(ctx context.Context) (func(), error) {
	s.writeMu.Lock()
	if s.locker == nil {
		return s.writeMu.Unlock, nil
	}
	release, err := s.locker.Lock(ctx)
	if err != nil {
		s.writeMu.Unlock()
		return nil, fmt.Errorf("write lock: %w", err)
	}
	return func() {
		release()
		s.writeMu.Unlock()
	}, nil
}

// Create validates data against the collection and stores it as a draft.
func (s *Service) Create(ctx context.Context, typ string, data map[string]any) (Record, error) {
	return s.CreateOwned(ctx, typ, data, "")
}

// ErrUploadOnly means a media record was asked to be created other than by an upload (ADR 0049).
var ErrUploadOnly = errors.New("content: media records are created by upload only")

// mediaFileFields are the media fields only an upload sets (ADR 0049).
var mediaFileFields = []string{"filename", "mime", "bytes", "width", "height"}

// CreateOwned creates a record and records owner as its creator (ADR 0012). Media records are
// refused here: they come from an upload (CreateMedia).
func (s *Service) CreateOwned(ctx context.Context, typ string, data map[string]any, owner string) (Record, error) {
	if typ == schema.MediaType {
		return Record{}, ErrUploadOnly
	}
	return s.createRecord(ctx, typ, data, owner)
}

// CreateMedia stores a media record made by an upload, with the file fields the upload measured.
func (s *Service) CreateMedia(ctx context.Context, owner string, data map[string]any) (Record, error) {
	return s.createRecord(ctx, schema.MediaType, data, owner)
}

func (s *Service) createRecord(ctx context.Context, typ string, data map[string]any, owner string) (Record, error) {
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return Record{}, lockErr
	}
	defer unlock()
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	data, verr := s.withGeneratedSlugs(ctx, typ, "", coll, data)
	if verr != nil {
		return Record{}, verr
	}
	if verr := s.validate(ctx, typ, "", coll, data); verr != nil {
		return Record{}, verr
	}
	// The claims travel with the record: the repository stores both in one transaction, so a refused
	// claim leaves no record behind.
	rec := Record{Type: typ, Data: data, CreatedBy: owner}
	rec.Claims = claimsOf(coll, rec)
	var stored Record
	if coll.Singleton {
		stored, err = s.repo.InsertSingleton(ctx, rec)
	} else {
		stored, err = s.repo.Insert(ctx, rec)
	}
	if err != nil {
		return Record{}, claimError(typ, err)
	}
	return stored, nil
}

// Singleton returns the one record of a singleton type, or ErrNotFound while it has none.
func (s *Service) Singleton(ctx context.Context, typ string) (Record, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	if !coll.Singleton {
		return Record{}, ErrNotSingleton
	}
	recs, err := s.repo.List(ctx, typ)
	if err != nil {
		return Record{}, err
	}
	if len(recs) == 0 {
		return Record{}, ErrNotFound
	}
	return recs[0], nil
}

// Update replaces the data of an existing record. The ID and the published state are
// kept. Data that does not match the model is refused and the stored record is unchanged.
func (s *Service) Update(ctx context.Context, typ, id string, data map[string]any) (Record, error) {
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return Record{}, lockErr
	}
	defer unlock()
	if err := s.checkExpected(ctx, typ, id); err != nil {
		return Record{}, err
	}
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	if typ == schema.MediaType {
		if data, err = s.keepMediaFiles(ctx, id, data); err != nil {
			return Record{}, err
		}
	}
	data, verr := s.withGeneratedSlugs(ctx, typ, id, coll, data)
	if verr != nil {
		return Record{}, verr
	}
	if verr := s.validate(ctx, typ, id, coll, data); verr != nil {
		return Record{}, verr
	}
	if coll.Hierarchical {
		if err = s.checkParentChain(ctx, typ, id, data["parent"]); err != nil {
			return Record{}, err
		}
	}
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	return s.storeData(ctx, typ, coll, rec, data)
}

// active returns a record that is not in the trash. Writes go through it, so a trashed record
// changes only by being restored or removed.
func (s *Service) active(ctx context.Context, typ, id string) (Record, error) {
	rec, err := s.repo.Get(ctx, typ, id)
	if err == nil && rec.DeletedAt != nil {
		return Record{}, ErrNotFound
	}
	return rec, err
}

// Unpublish returns a record to draft. Admins can still read it.
func (s *Service) Unpublish(ctx context.Context, typ, id string) (Record, error) {
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return Record{}, lockErr
	}
	committed := false
	defer func() {
		if !committed {
			unlock()
		}
	}()
	if err := s.checkExpected(ctx, typ, id); err != nil {
		return Record{}, err
	}
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	wasPublished := rec.Published
	rec.Published = false
	rec.Live = nil
	rec.LiveTranslations = nil
	ver := s.nextPublicVersion()
	clearScheduleDeadlines(&rec)
	job := s.trackPublicVersion(typ, id, true, ver)
	rec.PublicSync = job
	rec.Claims = claimsOf(coll, rec)
	err = s.repo.Update(ctx, rec)
	if errors.Is(err, ErrSlugClaimed) {
		// A record that never held its slugs can still be taken off the public site.
		rec.Claims = nil
		err = s.repo.Update(ctx, rec)
	}
	if err != nil {
		return Record{}, err
	}
	rec.PublicSync, rec.Claims = nil, nil
	committed = true
	unlock()
	out, pubErr := s.afterPublicRecord(ctx, typ, rec, job)
	if wasPublished {
		s.emitChange(ctx, PublicChange{Event: ChangeUnpublished, Type: typ, ID: id, Version: changeVersionString(ver), At: s.now().UTC()})
	}
	return out, pubErr
}

// checkData reports every field that is undefined or does not match the collection.
func checkData(coll schema.Collection, data map[string]any) error {
	var problems []schema.FieldError
	for name := range data {
		if _, ok := coll.Fields[name]; !ok {
			problems = append(problems, schema.FieldError{Field: name, Message: "is not defined in the model"})
		}
	}
	problems = append(problems, coll.Validate(data)...)
	if len(problems) > 0 {
		return &ValidationError{Errors: problems}
	}
	return nil
}

// Get returns one record. With publicOnly set, drafts are reported as ErrNotFound.
func (s *Service) Get(ctx context.Context, typ, id string, publicOnly bool) (Record, error) {
	if _, err := s.collection(typ); err != nil {
		return Record{}, err
	}
	rec, err := s.repo.Get(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	if publicOnly {
		if !rec.Published || rec.DeletedAt != nil {
			return Record{}, ErrNotFound
		}
		rec = rec.public()
	}
	return rec, nil
}

// Publish marks a record as published.
func (s *Service) Publish(ctx context.Context, typ, id string) (Record, error) {
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return Record{}, lockErr
	}
	committed := false
	defer func() {
		if !committed {
			unlock()
		}
	}()
	if err := s.checkExpected(ctx, typ, id); err != nil {
		return Record{}, err
	}
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	if err = s.approved(rec); err != nil {
		return Record{}, err
	}
	ts := s.now().UTC()
	if rec.FirstPublishedAt == nil {
		first := ts
		rec.FirstPublishedAt = &first
	}
	last := ts
	rec.LastPublishedAt = &last
	rec.Published = true
	rec.Live = cloneData(rec.Data)
	rec.LiveTranslations = cloneTranslations(rec.Translations)
	ver := s.nextPublicVersion()
	clearScheduleDeadlines(&rec)
	job := s.trackPublicVersion(typ, id, false, ver)
	rec.PublicSync = job
	rec.Claims = claimsOf(coll, rec)
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, claimError(typ, err)
	}
	rec.PublicSync, rec.Claims = nil, nil
	committed = true
	unlock()
	out, pubErr := s.afterPublicRecord(ctx, typ, rec, job)
	s.emitChange(ctx, PublicChange{Event: ChangePublished, Type: typ, ID: id, Version: changeVersionString(ver), At: ts})
	return out, pubErr
}

func (s *Service) collection(typ string) (schema.Collection, error) {
	coll, ok := s.model.Collections[typ]
	if !ok {
		return schema.Collection{}, fmt.Errorf("%w: %s", ErrUnknownType, typ)
	}
	return coll, nil
}

// validate checks a record's fields against the model and that every relation names an
// existing record.
func (s *Service) validate(ctx context.Context, typ, self string, coll schema.Collection, data map[string]any) error {
	if err := checkData(coll, data); err != nil {
		return err
	}
	var problems []schema.FieldError
	if typ == schema.MediaType {
		problems = append(problems, focalProblems(data)...)
		problems = append(problems, cropProblems(data)...)
	}
	used, err := s.slugProblems(ctx, typ, self, coll, data)
	if err != nil {
		return err
	}
	problems = append(problems, used...)
	broken, err := s.refProblems(ctx, coll, data)
	if err != nil {
		return err
	}
	problems = append(problems, broken...)
	if len(problems) > 0 {
		slices.SortFunc(problems, func(a, b schema.FieldError) int { return strings.Compare(a.Field, b.Field) })
		return &ValidationError{Errors: problems}
	}
	return nil
}

// refProblems checks every reference in data: it names a record that exists and is not in the
// trash, an image where an image is shown, and one that meets the filter (ADR 0060).
func (s *Service) refProblems(ctx context.Context, coll schema.Collection, data map[string]any) ([]schema.FieldError, error) {
	var problems []schema.FieldError
	for _, ref := range coll.Refs(data) {
		to := ref.Def.Target()
		if ref.Def.IsMediaRef() && ref.Def.MaxItems > 0 && len(ref.IDs) > ref.Def.MaxItems {
			message := fmt.Sprintf("takes at most %d files", ref.Def.MaxItems)
			problems = append(problems, schema.FieldError{Field: ref.Field, Message: ref.Where() + message, Entry: ref.Entry, Sub: ref.Sub})
			continue
		}
		for _, id := range ref.IDs {
			target, err := s.active(ctx, to, id)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return nil, err
			}
			var message string
			mime, _ := target.Data["mime"].(string)
			switch {
			case err != nil:
				message = "must name an existing " + to + " record"
			case ref.Def.Type == schema.Image && !strings.HasPrefix(mime, "image/"):
				message = "must name an image media record"
			case ref.Def.IsMediaRef() && !ref.Def.Accepts(mime):
				message = "must be a file of: " + strings.Join(ref.Def.Accept, ", ")
			// A filtered relation accepts only records that meet its filter (ADR 0024).
			case ref.Def.Type == schema.Relation && !schema.MatchesFilter(target.Data, ref.Def.Filter):
				message = "must name a " + to + " record that matches the filter"
			default:
				continue
			}
			problems = append(problems, schema.FieldError{Field: ref.Field, Message: ref.Where() + message, Entry: ref.Entry, Sub: ref.Sub})
			break
		}
	}
	return problems, nil
}

// Delete removes a record unless another record names it through a relation. A record that
// refers to itself does not block its own delete. The first blocker in name order is
// reported.
func (s *Service) Delete(ctx context.Context, typ, id string) error {
	return s.remove(ctx, typ, id, false)
}

// Purge is Delete for a record in the trash only. Any other record is refused with ErrNotTrashed.
func (s *Service) Purge(ctx context.Context, typ, id string) error {
	return s.remove(ctx, typ, id, true)
}

func (s *Service) remove(ctx context.Context, typ, id string, trashedOnly bool) error {
	if _, err := s.collection(typ); err != nil {
		return err
	}
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return lockErr
	}
	committed := false
	defer func() {
		if !committed {
			unlock()
		}
	}()
	prev, err := s.repo.Get(ctx, typ, id)
	if err != nil {
		return err
	}
	if trashedOnly && prev.DeletedAt == nil {
		return ErrNotTrashed
	}
	if err := s.checkDeleteBlockers(ctx, typ, id); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, typ, id); err != nil {
		return err
	}
	ver := s.nextPublicVersion()
	job := s.trackPublicVersion(typ, id, true, ver)
	committed = true
	unlock()
	delErr := s.afterPublicDelete(ctx, typ, job)
	if prev.Published {
		s.emitChange(ctx, PublicChange{Event: ChangeRemoved, Type: typ, ID: id, Version: changeVersionString(ver), At: s.now().UTC(), Reason: "deleted"})
	}
	return delErr
}

// Trash moves a record to Trash (soft delete): it unpublishes the record, clears its live copy,
// releases its slug claims, and sets DeletedAt. Referenced records cannot be trashed.
func (s *Service) Trash(ctx context.Context, typ, id string) (Record, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	if coll.Singleton {
		return Record{}, &ValidationError{Errors: []schema.FieldError{{Field: "type", Message: "a singleton has no trash"}}}
	}
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return Record{}, lockErr
	}
	committed := false
	defer func() {
		if !committed {
			unlock()
		}
	}()
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	if err := s.checkDeleteBlockers(ctx, typ, id); err != nil {
		return Record{}, err
	}
	ts := s.now().UTC()
	prevPublishedForTrash := rec.Published
	rec.Published = false
	rec.Live = nil
	rec.LiveTranslations = nil
	rec.DeletedAt = &ts
	// Empty non-nil map releases all slug claims in the same transaction as the update.
	rec.Claims = map[string]string{}
	wasPublished := prevPublishedForTrash
	ver := s.nextPublicVersion()
	clearScheduleDeadlines(&rec)
	job := s.trackPublicVersion(typ, id, true, ver)
	rec.PublicSync = job
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, err
	}
	rec.Claims = nil
	rec.PublicSync = nil
	committed = true
	unlock()
	out, pubErr := s.afterPublicRecord(ctx, typ, rec, job)
	if wasPublished {
		s.emitChange(ctx, PublicChange{Event: ChangeRemoved, Type: typ, ID: id, Version: changeVersionString(ver), At: ts, Reason: "trashed"})
	}
	return out, pubErr
}

// RestoreFromTrash restores a trashed record as a draft and re-claims its slugs.
// If another record took one of its slugs while trashed, it returns a ValidationError.
func (s *Service) RestoreFromTrash(ctx context.Context, typ, id string) (Record, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return Record{}, lockErr
	}
	defer unlock()
	rec, err := s.repo.Get(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	if rec.DeletedAt == nil {
		return Record{}, ErrNotFound
	}
	// A slug that is only public still, after its record's draft moved on, is taken too.
	used, err := s.slugProblems(ctx, typ, "", coll, rec.Data)
	if err != nil {
		return Record{}, err
	}
	if len(used) > 0 {
		return Record{}, &ValidationError{Errors: used}
	}
	rec.DeletedAt = nil
	rec.Published = false
	rec.Live = nil
	rec.LiveTranslations = nil
	rec.Claims = claimsOf(coll, rec)
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, claimError(typ, err)
	}
	rec.Claims = nil
	return rec, nil
}

// ListTrash returns all trashed records of a collection ordered by ID.
func (s *Service) ListTrash(ctx context.Context, typ string) ([]Record, error) {
	if _, err := s.collection(typ); err != nil {
		return nil, err
	}
	recs, err := s.repo.List(ctx, typ)
	if err != nil {
		return nil, err
	}
	var trashed []Record
	for _, rec := range recs {
		if rec.DeletedAt != nil {
			trashed = append(trashed, rec)
		}
	}
	return trashed, nil
}

// TrashPage returns one page of trashed records in ID order. Only the page fields and OwnedBy of q apply.
// ponytail: reads every record of the type, as ListTrash does; an index when a type grows large.
func (s *Service) TrashPage(ctx context.Context, typ string, q ListQuery) (Page, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Page{}, err
	}
	plan, err := planList(coll, ListQuery{Pattern: "all", Limit: q.Limit, Cursor: q.Cursor})
	if err != nil {
		return Page{}, err
	}
	recs, err := s.ListTrash(ctx, typ)
	if err != nil {
		return Page{}, err
	}
	if q.OwnedBy != "" {
		recs = slices.DeleteFunc(recs, func(r Record) bool { return r.CreatedBy != q.OwnedBy })
	}
	return plan.page(recs), nil
}

// Reference is one place a record is used: a record of a type, through one of its fields.
type Reference struct {
	Type  string
	ID    string
	Field string
}

// Usage lists every record that uses the record, in type, record and field order. A use counts
// whether it is in the draft, in the public copy or in a translation.
// ponytail: lists every referring collection, as a delete does; an index when collections grow.
func (s *Service) Usage(ctx context.Context, typ, id string) ([]Reference, error) {
	var out []Reference
	for _, cname := range slices.Sorted(maps.Keys(s.model.Collections)) {
		coll := s.model.Collections[cname]
		if !coll.CanRefer(typ) {
			continue
		}
		recs, err := s.repo.List(ctx, cname)
		if err != nil {
			return nil, err
		}
		for _, rec := range recs {
			if cname == typ && rec.ID == id {
				continue
			}
			used := map[string]bool{}
			for _, data := range versions(rec) {
				for _, ref := range coll.Refs(data) {
					if ref.Def.Target() == typ && slices.Contains(ref.IDs, id) && !used[ref.Field] {
						used[ref.Field] = true
						out = append(out, Reference{Type: cname, ID: rec.ID, Field: ref.Field})
					}
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b Reference) int {
		return cmp.Or(strings.Compare(a.Type, b.Type), strings.Compare(a.Field, b.Field), strings.Compare(a.ID, b.ID))
	})
	return out, nil
}

// versions are all the data a record may show: its draft, its public copy and their translations.
func versions(rec Record) []map[string]any {
	out := []map[string]any{rec.Data, rec.Live}
	for _, translations := range []map[string]map[string]any{rec.Translations, rec.LiveTranslations} {
		for _, overlay := range translations {
			out = append(out, overlay)
		}
	}
	return out
}

func (s *Service) checkDeleteBlockers(ctx context.Context, typ, id string) error {
	refs, err := s.Usage(ctx, typ, id)
	if err != nil || len(refs) == 0 {
		return err
	}
	return &ReferencedError{Type: refs[0].Type, ID: refs[0].ID, Field: refs[0].Field}
}

// checkParentChain refuses a parent that would make the term its own ancestor. The walk
// starts at the proposed parent and follows parents up; reaching the term itself is a loop.
func (s *Service) checkParentChain(ctx context.Context, typ, id string, parent any) error {
	cur, _ := parent.(string)
	seen := map[string]bool{}
	for cur != "" {
		if cur == id {
			return &ValidationError{Errors: []schema.FieldError{{Field: "parent", Message: "would make the term its own ancestor"}}}
		}
		if seen[cur] {
			return nil
		}
		seen[cur] = true
		rec, err := s.repo.Get(ctx, typ, cur)
		if errors.Is(err, ErrNotFound) {
			return nil // a dangling parent is reported by validate
		}
		if err != nil {
			return err
		}
		cur, _ = rec.Data["parent"].(string)
	}
	return nil
}

// slugProblems names each slug in data that another record of the type uses.
func (s *Service) slugProblems(ctx context.Context, typ, self string, coll schema.Collection, data map[string]any) ([]schema.FieldError, error) {
	taken, err := s.takenSlugs(ctx, typ, self, coll)
	if err != nil {
		return nil, err
	}
	var problems []schema.FieldError
	for name := range taken {
		if v, _ := data[name].(string); taken[name][v] {
			problems = append(problems, schema.FieldError{Field: name, Message: "is already used by another " + typ + " record"})
		}
	}
	return problems, nil
}

// takenSlugs returns, per slug field, the values other records of the type already hold, in their
// drafts or on the public site. A published value the record itself holds too is left to it, so that
// records which came to share one before that was checked can still be edited.
// The record self is skipped, so an update may keep its own slug. The check runs under the
// write lock, so it holds for this process only (see writeMu).
func (s *Service) takenSlugs(ctx context.Context, typ, self string, coll schema.Collection) (map[string]map[string]bool, error) {
	taken := map[string]map[string]bool{}
	var slugFields []string
	for name, f := range coll.Fields {
		if f.Type == schema.Slug {
			slugFields = append(slugFields, name)
			taken[name] = map[string]bool{}
		}
	}
	if len(slugFields) == 0 {
		return taken, nil
	}
	recs, err := s.repo.List(ctx, typ)
	if err != nil {
		return nil, err
	}
	var own Record
	for _, rec := range recs {
		if rec.ID == self {
			own = rec
		}
	}
	for _, rec := range recs {
		if rec.ID == self || rec.DeletedAt != nil {
			continue
		}
		for _, name := range slugFields {
			if v, _ := rec.Data[name].(string); v != "" {
				taken[name][v] = true
			}
			if v, _ := rec.Live[name].(string); v != "" && v != own.Data[name] && v != own.Live[name] {
				taken[name][v] = true
			}
		}
	}
	return taken, nil
}

// withGeneratedSlugs fills each slug field that is absent or empty from its source text
// field, returning a copy. A generated slug that is taken gets the smallest free "-n"
// suffix from 2. It is cut to the field's max_length, suffix included. A source that yields no letters or digits is refused on the slug field.
// An explicit slug is never rewritten, even when it is taken; validate refuses it instead.
func (s *Service) withGeneratedSlugs(ctx context.Context, typ, self string, coll schema.Collection, data map[string]any) (map[string]any, error) {
	var gen []string
	for name, f := range coll.Fields {
		if f.Type != schema.Slug || f.From == "" {
			continue
		}
		if v, ok := data[name].(string); ok && v != "" {
			continue
		}
		gen = append(gen, name)
	}
	if len(gen) == 0 {
		return data, nil
	}
	slices.Sort(gen)
	out := maps.Clone(data)
	if out == nil {
		out = map[string]any{}
	}
	taken, err := s.takenSlugs(ctx, typ, self, coll)
	if err != nil {
		return nil, err
	}
	var problems []schema.FieldError
	for _, name := range gen {
		base := slugify(fmt.Sprint(data[coll.Fields[name].From]))
		if base == "" {
			problems = append(problems, schema.FieldError{Field: name, Message: "cannot be generated: the source has no letters or digits"})
			continue
		}
		limit := coll.Fields[name].MaxLength
		candidate := cutSlug(base, limit, "")
		for n := 2; taken[name][candidate]; n++ {
			candidate = cutSlug(base, limit, fmt.Sprintf("-%d", n))
		}
		taken[name][candidate] = true
		out[name] = candidate
	}
	if len(problems) > 0 {
		return nil, &ValidationError{Errors: problems}
	}
	return out, nil
}

// cutSlug appends suffix to a generated slug, shortened so that both fit in limit characters; zero is
// no limit. It cuts between words, or inside the first word when that alone is too long.
func cutSlug(slug string, limit int, suffix string) string {
	room := limit - len(suffix)
	if limit == 0 || len(slug) <= room || room < 1 {
		return slug + suffix
	}
	cut := slug[:room]
	if slug[room] != '-' {
		if i := strings.LastIndexByte(cut, '-'); i > 0 {
			cut = cut[:i]
		}
	}
	return strings.TrimRight(cut, "-") + suffix
}

// slugLetters are the letters Unicode does not decompose; the panel's script has the same list.
var slugLetters = map[rune]string{
	'ß': "ss", 'æ': "ae", 'ø': "o", 'đ': "d", 'ð': "d", 'þ': "th", 'ł': "l", 'œ': "oe", 'ı': "i",
}

// slugify turns text into a slug: ASCII letters and digits, lowercase, single hyphens
// between runs, no leading or trailing hyphen. Accented letters keep their plain form, so
// "Łódź" gives "lodz"; other characters separate words.
func slugify(text string) string {
	var b strings.Builder
	pending := false
	// Decomposing splits a letter from its accent, which is then dropped.
	for _, r := range norm.NFKD.String(strings.ToLower(text)) {
		if unicode.Is(unicode.M, r) {
			continue
		}
		plain, special := slugLetters[r]
		if !special {
			plain = string(r)
		}
		if special || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if pending && b.Len() > 0 {
				b.WriteByte('-')
			}
			pending = false
			b.WriteString(plain)
		} else {
			pending = true
		}
	}
	return b.String()
}

// keepMediaFiles gives a media update its stored file fields, whatever the form sent: an edit changes
// the title and the alt text, never the file (ADR 0049).
func (s *Service) keepMediaFiles(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	stored, err := s.repo.Get(ctx, schema.MediaType, id)
	if err != nil {
		return nil, err
	}
	out := maps.Clone(data)
	if out == nil {
		out = map[string]any{}
	}
	for _, f := range mediaFileFields {
		delete(out, f)
		if v, ok := stored.Data[f]; ok {
			out[f] = v
		}
	}
	return out, nil
}

// cropProblems checks a crop rectangle (ADR 0028): all four values or none, each origin in [0, 1),
// each size in (0, 1], and the rectangle inside the image. Each axis is a fraction of the image.
func cropProblems(data map[string]any) []schema.FieldError {
	names := []string{"crop_x", "crop_y", "crop_w", "crop_h"}
	vals := map[string]float64{}
	var out []schema.FieldError
	for _, n := range names {
		v, ok := data[n]
		if !ok || v == nil {
			continue
		}
		f, isNum := v.(float64)
		if !isNum {
			out = append(out, schema.FieldError{Field: n, Message: "must be a number"})
			continue
		}
		vals[n] = f
	}
	if len(vals) == 0 && len(out) == 0 {
		return nil
	}
	if len(out) > 0 {
		return out
	}
	if len(vals) < len(names) {
		for _, n := range names {
			if _, ok := vals[n]; !ok {
				out = append(out, schema.FieldError{Field: n, Message: "is required when the other crop values are set"})
			}
		}
		return out
	}
	x, y, w, h := vals["crop_x"], vals["crop_y"], vals["crop_w"], vals["crop_h"]
	const eps = 1e-9
	if x < 0 || x >= 1 {
		out = append(out, schema.FieldError{Field: "crop_x", Message: "must be at least 0 and below 1"})
	}
	if y < 0 || y >= 1 {
		out = append(out, schema.FieldError{Field: "crop_y", Message: "must be at least 0 and below 1"})
	}
	if w <= 0 || w > 1 {
		out = append(out, schema.FieldError{Field: "crop_w", Message: "must be above 0 and at most 1"})
	} else if x+w > 1+eps {
		out = append(out, schema.FieldError{Field: "crop_w", Message: "must keep the crop inside the image"})
	}
	if h <= 0 || h > 1 {
		out = append(out, schema.FieldError{Field: "crop_h", Message: "must be above 0 and at most 1"})
	} else if y+h > 1+eps {
		out = append(out, schema.FieldError{Field: "crop_h", Message: "must keep the crop inside the image"})
	}
	return out
}

// focalProblems refuses a focal point outside the image: each axis is a fraction in [0, 1] (ADR 0049).
// An axis left out is not checked; the focal point is optional.
func focalProblems(data map[string]any) []schema.FieldError {
	var out []schema.FieldError
	for _, axis := range []string{"focal_x", "focal_y"} {
		v, ok := data[axis]
		if !ok || v == nil {
			continue
		}
		f, isNum := v.(float64)
		if !isNum || f < 0 || f > 1 {
			out = append(out, schema.FieldError{Field: axis, Message: "must be between 0 and 1"})
		}
	}
	return out
}

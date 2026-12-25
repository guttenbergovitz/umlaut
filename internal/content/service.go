package content

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/richtext"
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
	rec := Record{Type: typ, Data: data, CreatedBy: owner, Claims: claimsOf(coll, data)}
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
	defer unlock()
	if err := s.checkExpected(ctx, typ, id); err != nil {
		return Record{}, err
	}
	if _, err := s.collection(typ); err != nil {
		return Record{}, err
	}
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	rec.Published = false
	rec.Live = nil
	rec.LiveTranslations = nil
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, err
	}
	if err := s.syncPublic(ctx, typ); err != nil {
		return rec, err
	}
	return rec, nil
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
	defer unlock()
	if err := s.checkExpected(ctx, typ, id); err != nil {
		return Record{}, err
	}
	if _, err := s.collection(typ); err != nil {
		return Record{}, err
	}
	rec, err := s.active(ctx, typ, id)
	if err != nil {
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
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, err
	}
	if err := s.syncPublic(ctx, typ); err != nil {
		return rec, err
	}
	return rec, nil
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
	taken, err := s.takenSlugs(ctx, typ, self, coll)
	if err != nil {
		return err
	}
	for name, v := range data {
		if f, ok := coll.Fields[name]; ok && f.Type == schema.Slug {
			if val, _ := v.(string); taken[name][val] {
				problems = append(problems, schema.FieldError{Field: name, Message: "is already used by another " + typ + " record"})
			}
		}
	}
	for name, f := range coll.Fields {
		if f.Type != schema.Relation && !f.IsMediaRef() {
			continue
		}
		to := f.Target()
		for _, id := range relationIDs(data[name]) {
			target, err := s.active(ctx, to, id)
			if errors.Is(err, ErrNotFound) {
				problems = append(problems, schema.FieldError{Field: name, Message: "must name an existing " + to + " record"})
				break
			}
			if err != nil {
				return err
			}
			if f.Type == schema.Image {
				mime, _ := target.Data["mime"].(string)
				if !strings.HasPrefix(mime, "image/") {
					problems = append(problems, schema.FieldError{Field: name, Message: "must name an image media record"})
					break
				}
			}
			// A filtered relation accepts only records that meet its filter (ADR 0024).
			if f.Type == schema.Relation && !schema.MatchesFilter(target.Data, f.Filter) {
				problems = append(problems, schema.FieldError{Field: name, Message: "must name a " + to + " record that matches the filter"})
				break
			}
		}
	}
	if len(problems) > 0 {
		slices.SortFunc(problems, func(a, b schema.FieldError) int { return strings.Compare(a.Field, b.Field) })
		return &ValidationError{Errors: problems}
	}
	return nil
}

// Delete removes a record unless another record names it through a relation. A record that
// refers to itself does not block its own delete. The first blocker in name order is
// reported.
func (s *Service) Delete(ctx context.Context, typ, id string) error {
	if _, err := s.collection(typ); err != nil {
		return err
	}
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return lockErr
	}
	defer unlock()
	if _, err := s.repo.Get(ctx, typ, id); err != nil {
		return err
	}
	if err := s.checkDeleteBlockers(ctx, typ, id); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, typ, id); err != nil {
		return err
	}
	return s.syncPublic(ctx, typ)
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
	defer unlock()
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	if err := s.checkDeleteBlockers(ctx, typ, id); err != nil {
		return Record{}, err
	}
	ts := s.now().UTC()
	rec.Published = false
	rec.Live = nil
	rec.LiveTranslations = nil
	rec.DeletedAt = &ts
	// Empty non-nil map releases all slug claims in the same transaction as the update.
	rec.Claims = map[string]string{}
	if err := s.repo.Update(ctx, rec); err != nil {
		return Record{}, err
	}
	rec.Claims = nil
	if err := s.syncPublic(ctx, typ); err != nil {
		return rec, err
	}
	return rec, nil
}

// RestoreFromTrash restores a trashed record as a draft and re-claims its slugs.
// If another record took one of its slugs while trashed, it returns a SlugClaimedError.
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
	rec.DeletedAt = nil
	rec.Published = false
	rec.Live = nil
	rec.LiveTranslations = nil
	rec.Claims = claimsOf(coll, rec.Data)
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
		var recs []Record
		for _, fname := range slices.Sorted(maps.Keys(coll.Fields)) {
			f := coll.Fields[fname]
			isRel := (f.Type == schema.Relation || f.IsMediaRef()) && f.Target() == typ
			isMediaScan := typ == schema.MediaType && (f.Type == schema.RichText || f.Type == schema.Group || f.Type == schema.Blocks)
			if !isRel && !isMediaScan {
				continue
			}
			if recs == nil {
				var err error
				if recs, err = s.repo.List(ctx, cname); err != nil {
					return nil, err
				}
			}
			for _, rec := range recs {
				if cname == typ && rec.ID == id {
					continue
				}
				for _, data := range versions(rec) {
					if (isRel && refersTo(data[fname], id)) || (isMediaScan && slices.Contains(fieldMediaIDs(f, data[fname]), id)) {
						out = append(out, Reference{Type: cname, ID: rec.ID, Field: fname})
						break
					}
				}
			}
		}
	}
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

// fieldMediaIDs collects media record IDs referenced by richtext fields, including those nested
// inside group and blocks entries.
func fieldMediaIDs(f schema.Field, v any) []string {
	switch f.Type {
	case schema.RichText:
		return richtext.MediaIDs(v)
	case schema.Group:
		return entryMediaIDs(f.Fields, v)
	case schema.Blocks:
		items, _ := v.([]any)
		var out []string
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			bt, _ := m["type"].(string)
			b, ok := f.Blocks[bt]
			if !ok {
				continue
			}
			for name, sf := range b.Fields {
				if sf.Type == schema.RichText {
					out = append(out, richtext.MediaIDs(m[name])...)
				}
			}
		}
		return out
	}
	return nil
}

func entryMediaIDs(fields map[string]schema.Field, v any) []string {
	items, _ := v.([]any)
	var out []string
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		for name, sf := range fields {
			if sf.Type == schema.RichText {
				out = append(out, richtext.MediaIDs(m[name])...)
			}
		}
	}
	return out
}

// relationIDs returns the IDs a relation value names, for a single reference or a list.
func relationIDs(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// refersTo reports whether a relation value names the record ID.
func refersTo(v any, id string) bool {
	return slices.Contains(relationIDs(v), id)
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

// takenSlugs returns, per slug field, the values other records of the type already hold.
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
	for _, rec := range recs {
		if rec.ID == self || rec.DeletedAt != nil {
			continue
		}
		for _, name := range slugFields {
			if v, ok := rec.Data[name].(string); ok && v != "" {
				taken[name][v] = true
			}
		}
	}
	return taken, nil
}

// withGeneratedSlugs fills each slug field that is absent or empty from its source text
// field, returning a copy. A generated slug that is taken gets the smallest free "-n"
// suffix from 2. A source that yields no letters or digits is refused on the slug field.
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
		candidate := base
		for n := 2; taken[name][candidate]; n++ {
			candidate = fmt.Sprintf("%s-%d", base, n)
		}
		taken[name][candidate] = true
		out[name] = candidate
	}
	if len(problems) > 0 {
		return nil, &ValidationError{Errors: problems}
	}
	return out, nil
}

// slugify turns text into a slug: ASCII letters and digits, lowercase, single hyphens
// between runs, no leading or trailing hyphen. Other characters, including accented
// letters, separate words.
func slugify(text string) string {
	var b strings.Builder
	pending := false
	for _, r := range strings.ToLower(text) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if pending && b.Len() > 0 {
				b.WriteByte('-')
			}
			pending = false
			b.WriteRune(r)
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

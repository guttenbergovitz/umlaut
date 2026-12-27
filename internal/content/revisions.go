package content

import "context"

// Revisions returns the kept history of a record, oldest first (ADR 0011).
func (s *Service) Revisions(ctx context.Context, typ, id string) ([]Revision, error) {
	if _, err := s.collection(typ); err != nil {
		return nil, err
	}
	return s.repo.Revisions(ctx, typ, id)
}

// Restore copies the data of revision seq into the record. The published state is kept,
// and the restore is recorded as a new revision.
func (s *Service) Restore(ctx context.Context, typ, id string, seq int) (Record, error) {
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return Record{}, lockErr
	}
	defer unlock()
	if err := s.checkExpected(ctx, typ, id); err != nil {
		return Record{}, err
	}
	revs, err := s.Revisions(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	for _, rv := range revs {
		if rv.Seq == seq {
			// What the old revision names may be gone by now.
			coll, err := s.collection(typ)
			if err != nil {
				return Record{}, err
			}
			broken, err := s.refProblems(ctx, coll, rv.Data)
			if err != nil {
				return Record{}, err
			}
			if len(broken) > 0 {
				return Record{}, &ValidationError{Errors: broken}
			}
			return s.setData(ctx, typ, id, rv)
		}
	}
	return Record{}, ErrNotFound
}

// Discard drops changes made after publication by copying the data of the latest
// publication revision into the record. A record that was never published has nothing to
// discard to.
func (s *Service) Discard(ctx context.Context, typ, id string) (Record, error) {
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return Record{}, lockErr
	}
	defer unlock()
	if err := s.checkExpected(ctx, typ, id); err != nil {
		return Record{}, err
	}
	revs, err := s.Revisions(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	for i := len(revs) - 1; i >= 0; i-- {
		if revs[i].Publication {
			return s.setData(ctx, typ, id, revs[i])
		}
	}
	return Record{}, ErrNoPublishedRevision
}

func (s *Service) setData(ctx context.Context, typ, id string, rv Revision) (Record, error) {
	coll, err := s.collection(typ)
	if err != nil {
		return Record{}, err
	}
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	rec.Translations = cloneTranslations(rv.Translations)
	return s.storeData(ctx, typ, coll, rec, cloneData(rv.Data))
}

package content

import (
	"context"
	"errors"
	"fmt"
)

// ErrRevisionMismatch is returned when a write pinned to a revision finds the draft has moved on.
var ErrRevisionMismatch = errors.New("the record changed since the revision you read")

// RevisionMismatchError names the draft revision the record has now.
type RevisionMismatchError struct{ Current int }

func (e *RevisionMismatchError) Error() string {
	return fmt.Sprintf("%s: draft is at revision %d", ErrRevisionMismatch, e.Current)
}

// Is makes errors.Is(err, ErrRevisionMismatch) true for a RevisionMismatchError.
func (e *RevisionMismatchError) Is(target error) bool { return target == ErrRevisionMismatch }

type expectKey struct{}

// ExpectRevision returns a context that asks the next write to the record to apply only if the
// draft is still at revision seq (ADR 0040). A write that finds another revision changes nothing.
func ExpectRevision(ctx context.Context, seq int) context.Context {
	return context.WithValue(ctx, expectKey{}, seq)
}

// DraftRevision returns the revision of a record's draft: the sequence number of its latest
// revision. Every insert and update adds one, so the number grows with each change.
func (s *Service) DraftRevision(ctx context.Context, typ, id string) (int, error) {
	if _, err := s.collection(typ); err != nil {
		return 0, err
	}
	revs, err := s.repo.Revisions(ctx, typ, id)
	if err != nil {
		return 0, err
	}
	if len(revs) == 0 {
		return 0, nil
	}
	return revs[len(revs)-1].Seq, nil
}

// checkExpected refuses a write whose context pins a revision the draft no longer has. It runs
// under the write lock, so no other write can move the draft between the check and the write.
func (s *Service) checkExpected(ctx context.Context, typ, id string) error {
	want, pinned := ctx.Value(expectKey{}).(int)
	if !pinned {
		return nil
	}
	cur, err := s.DraftRevision(ctx, typ, id)
	if err != nil {
		return err
	}
	if cur != want {
		return &RevisionMismatchError{Current: cur}
	}
	return nil
}

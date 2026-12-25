package content

import (
	"context"
	"errors"
	"fmt"
)

// ErrPublicCopy is returned when a publish, unpublish or delete committed but its public copy could not be
// written. Publishing the record again writes the copy.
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

// SyncPublic writes the public copy of every type. Call it once after SetPublisher, so records published before
// a publisher was set have their public copy too.
func (s *Service) SyncPublic(ctx context.Context) error {
	unlock, lockErr := s.lock(ctx)
	if lockErr != nil {
		return lockErr
	}
	defer unlock()
	for _, typ := range s.TypeNames() {
		if err := s.syncPublic(ctx, typ); err != nil {
			return err
		}
	}
	return nil
}

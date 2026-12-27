package content

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// ReviewState is where the current draft stands with its reviewer (ADR 0067).
type ReviewState string

const (
	ReviewRequested ReviewState = "requested"
	ReviewApproved  ReviewState = "approved"
	ReviewRejected  ReviewState = "rejected"
)

// Review is the last request or decision about a record. It counts only while Digest matches the
// draft.
type Review struct {
	State       ReviewState `json:"state"`
	Digest      string      `json:"digest"`
	RequestedBy []string    `json:"requested_by"`
	DecidedBy   string      `json:"decided_by,omitempty"`
	Note        string      `json:"note,omitempty"`
	At          time.Time   `json:"at"`
}

const maxReviewNote = 1000

var (
	// ErrNotApproved refuses publishing a draft that needs approval and has none.
	ErrNotApproved = errors.New("this draft is not approved yet")
	// ErrNoReview refuses a decision nobody asked for, or one about an earlier draft.
	ErrNoReview = errors.New("this draft is not waiting for review")
	// ErrOwnWork refuses approving or rejecting one's own draft or request.
	ErrOwnWork = errors.New("someone else has to decide about your own draft or request")
	// ErrNoteNeeded refuses a rejection that does not say why.
	ErrNoteNeeded = errors.New("say why, in at most 1000 characters")
)

// digest names the content a review is about: the draft and its translations.
func digest(data map[string]any, translations map[string]map[string]any) string {
	if len(translations) == 0 {
		translations = nil
	}
	// Maps are written with sorted keys, so equal content has one digest. Stored data is JSON.
	body, err := json.Marshal([]any{data, translations})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// ReviewState is the state of the current draft, empty when nothing was asked or decided about it.
func (r Record) ReviewState() ReviewState {
	if r.Review == nil || r.Review.Digest != digest(r.Data, r.Translations) {
		return ""
	}
	return r.Review.State
}

// NeedsApproval reports whether records of the type are published only once approved.
func (s *Service) NeedsApproval(typ string) bool {
	return s.model.Collections[typ].Workflow == "approval"
}

// approved refuses a draft that has to be approved and is not.
func (s *Service) approved(rec Record) error {
	if s.NeedsApproval(rec.Type) && rec.ReviewState() != ReviewApproved {
		return ErrNotApproved
	}
	return nil
}

// Publishable reports why the record cannot be published as it stands, before anything that goes
// with it, such as its files, is published.
func (s *Service) Publishable(ctx context.Context, typ, id string) error {
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return err
	}
	return s.approved(rec)
}

// RequestReview asks for someone to decide about the current draft.
func (s *Service) RequestReview(ctx context.Context, typ, id string) (Record, error) {
	return s.review(ctx, typ, id, func(rec *Record) error {
		asked := []string{Actor(ctx)}
		switch rec.ReviewState() {
		case ReviewApproved:
			return nil
		case ReviewRequested:
			// Everyone who asked stays barred from deciding.
			asked = append(rec.Review.RequestedBy, asked...)
		}
		rec.Review = &Review{State: ReviewRequested, Digest: digest(rec.Data, rec.Translations), RequestedBy: asked, At: s.now().UTC()}
		return nil
	})
}

// Decide approves or rejects the draft under review.
func (s *Service) Decide(ctx context.Context, typ, id string, approve bool, note string) (Record, error) {
	note = strings.TrimSpace(note)
	if !approve && note == "" || utf8.RuneCountInString(note) > maxReviewNote {
		return Record{}, ErrNoteNeeded
	}
	return s.review(ctx, typ, id, func(rec *Record) error {
		if rec.ReviewState() != ReviewRequested {
			return ErrNoReview
		}
		author, err := s.draftAuthor(ctx, *rec)
		if err != nil {
			return err
		}
		who := Actor(ctx)
		if who == "" || who == author || slices.Contains(rec.Review.RequestedBy, who) {
			return ErrOwnWork
		}
		next := *rec.Review
		next.State, next.DecidedBy, next.Note, next.At = ReviewApproved, who, note, s.now().UTC()
		if !approve {
			next.State = ReviewRejected
		}
		rec.Review = &next
		return nil
	})
}

// draftAuthor is who gave the draft the content it has now: the writer of the oldest of the newest
// revisions that hold it.
func (s *Service) draftAuthor(ctx context.Context, rec Record) (string, error) {
	revisions, err := s.repo.Revisions(ctx, rec.Type, rec.ID)
	if err != nil {
		return "", fmt.Errorf("revisions of %s: %w", rec.ID, err)
	}
	slices.SortFunc(revisions, func(a, b Revision) int { return b.Seq - a.Seq })
	author, now := "", digest(rec.Data, rec.Translations)
	for _, r := range revisions {
		if digest(r.Data, r.Translations) != now {
			break
		}
		author = r.Author
	}
	return author, nil
}

// review changes the review of a record under the write lock, for the draft the caller saw.
func (s *Service) review(ctx context.Context, typ, id string, change func(*Record) error) (Record, error) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return Record{}, err
	}
	defer unlock()
	if err = s.checkExpected(ctx, typ, id); err != nil {
		return Record{}, err
	}
	if _, err = s.collection(typ); err != nil {
		return Record{}, err
	}
	if !s.NeedsApproval(typ) {
		return Record{}, ErrNoReview
	}
	rec, err := s.active(ctx, typ, id)
	if err != nil {
		return Record{}, err
	}
	if err = change(&rec); err != nil {
		return Record{}, err
	}
	if err = s.repo.Update(ctx, rec); err != nil {
		return Record{}, err
	}
	return rec, nil
}

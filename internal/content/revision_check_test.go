package content

import (
	"context"
	"errors"
	"testing"
)

// A write pinned to a revision is refused when the draft has moved on (ADR 0040, umlaut-j5p).
func TestRevisionCheck_UpdateAndPublishRefuseAStaleRevision(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	rec, err := s.Create(ctx, "articles", map[string]any{"title": "A"})
	if err != nil {
		t.Fatal(err)
	}
	seen, err := s.DraftRevision(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Update(ExpectRevision(ctx, seen), "articles", rec.ID, map[string]any{"title": "B"}); err != nil {
		t.Fatalf("update at the current revision = %v", err)
	}
	if _, err = s.Update(ExpectRevision(ctx, seen), "articles", rec.ID, map[string]any{"title": "C"}); !errors.Is(err, ErrRevisionMismatch) {
		t.Fatalf("update at a stale revision = %v, want ErrRevisionMismatch", err)
	}
	if _, err = s.Publish(ExpectRevision(ctx, seen), "articles", rec.ID); !errors.Is(err, ErrRevisionMismatch) {
		t.Fatalf("publish at a stale revision = %v, want ErrRevisionMismatch", err)
	}
	current, err := s.DraftRevision(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Publish(ExpectRevision(ctx, current), "articles", rec.ID); err != nil {
		t.Fatalf("publish at the current revision = %v", err)
	}
}

// A refused write changes nothing: the draft keeps the value it had.
func TestRevisionCheck_ARefusedWriteChangesNothing(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	rec, err := s.Create(ctx, "articles", map[string]any{"title": "A"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Update(ExpectRevision(ctx, 99), "articles", rec.ID, map[string]any{"title": "X"}); !errors.Is(err, ErrRevisionMismatch) {
		t.Fatalf("update = %v, want ErrRevisionMismatch", err)
	}
	got, err := s.Get(ctx, "articles", rec.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Data["title"] != "A" {
		t.Fatalf("title = %v after a refused write, want A", got.Data["title"])
	}
}

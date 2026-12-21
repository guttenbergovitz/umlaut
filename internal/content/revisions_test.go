package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

func TestRevisions_EveryWriteIsRecorded(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "A"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "B"}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	revs, err := svc.Revisions(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatalf("Revisions error = %v", err)
	}
	if len(revs) != 3 || revs[2].Published != true || revs[1].Data["title"] != "B" {
		t.Fatalf("Revisions = %+v, want create, update and publish", revs)
	}
}

func TestRestore_BringsBackAnOldRevisionAndRecordsIt(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	rec, _ := svc.Create(ctx, "articles", map[string]any{"title": "A"})
	if _, err := svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "B"}); err != nil {
		t.Fatal(err)
	}

	got, err := svc.Restore(ctx, "articles", rec.ID, 1)
	if err != nil {
		t.Fatalf("Restore error = %v", err)
	}
	if got.Data["title"] != "A" {
		t.Fatalf("after Restore, title = %v, want A", got.Data["title"])
	}
	revs, _ := svc.Revisions(ctx, "articles", rec.ID)
	if len(revs) != 3 {
		t.Fatalf("restore must append, not rewrite: %d revisions, want 3", len(revs))
	}
}

func TestDiscard_RevertsDraftChangesToTheLastPublished(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	rec, _ := svc.Create(ctx, "articles", map[string]any{"title": "Live"})
	if _, err := svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "Unsaved edit"}); err != nil {
		t.Fatal(err)
	}

	got, err := svc.Discard(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatalf("Discard error = %v", err)
	}
	if got.Data["title"] != "Live" || !got.Published {
		t.Fatalf("after Discard = %+v, want the published title and still published", got)
	}
}

func TestDiscard_NeverPublishedIsRefused(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	rec, _ := svc.Create(ctx, "articles", map[string]any{"title": "Draft only"})
	if _, err := svc.Discard(ctx, "articles", rec.ID); !errors.Is(err, content.ErrNoPublishedRevision) {
		t.Fatalf("Discard of a never-published record error = %v, want ErrNoPublishedRevision", err)
	}
}

func TestRestore_UnknownRevisionIsNotFound(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	rec, _ := svc.Create(ctx, "articles", map[string]any{"title": "A"})
	if _, err := svc.Restore(ctx, "articles", rec.ID, 99); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("Restore(99) error = %v, want ErrNotFound", err)
	}
}

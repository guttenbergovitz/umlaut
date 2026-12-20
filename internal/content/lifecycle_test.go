package content_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func newLifecycleService(t *testing.T) *content.Service {
	t.Helper()
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return content.NewService(model, content.NewMemoryRepository())
}

func TestUpdate_ReplacesDataAndKeepsPublishedState(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Old"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "New"})
	if err != nil {
		t.Fatalf("Update error = %v", err)
	}
	if got.Data["title"] != "New" || !got.Published {
		t.Fatalf("Update returned %+v, want new title and still published", got)
	}
}

func TestUpdate_RefusesDataThatDoesNotMatchTheModel(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Kept"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(ctx, "articles", rec.ID, map[string]any{"rating": "not a number"})
	var verr *content.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("Update error = %v, want ValidationError", err)
	}
	stored, _ := svc.Get(ctx, "articles", rec.ID, false)
	if stored.Data["title"] != "Kept" {
		t.Fatalf("refused update changed the stored record: %+v", stored.Data)
	}
}

func TestUpdate_MissingRecordIsNotFound(t *testing.T) {
	svc := newLifecycleService(t)
	_, err := svc.Update(context.Background(), "articles", "missing", map[string]any{"title": "x"})
	if !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("Update(missing) error = %v, want ErrNotFound", err)
	}
}

func TestUnpublish_HidesTheRecordFromThePublicView(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Live"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Unpublish(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatalf("Unpublish error = %v", err)
	}
	if got.Published {
		t.Fatal("Unpublish returned a published record")
	}
	if _, err := svc.Get(ctx, "articles", rec.ID, true); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("public Get after unpublish error = %v, want ErrNotFound", err)
	}
	if _, err := svc.Get(ctx, "articles", rec.ID, false); err != nil {
		t.Fatalf("admin Get after unpublish error = %v, the record must still exist", err)
	}
}

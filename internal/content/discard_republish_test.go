package content_test

import (
	"context"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestDiscardAfterRepublishReturnsToTheLiveVersion(t *testing.T) {
	model, err := schema.Load([]byte("collections:\n  articles:\n    fields:\n      title: {type: text}\n"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc := content.NewService(model, content.NewMemoryRepository())
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "first"})
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"first", "second"} {
		if _, err = svc.Update(ctx, "articles", rec.ID, map[string]any{"title": title}); err != nil {
			t.Fatal(err)
		}
		if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "third"}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Discard(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Data["title"] != "second" {
		t.Fatalf("discard returned %v, want the live version", got.Data["title"])
	}
}

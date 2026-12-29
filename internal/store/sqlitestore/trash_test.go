package sqlitestore_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

func TestSQLite_PersistsPublicationTimestampsAndTrash(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "umlaut.db")
	store, err := sqlitestore.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	model, err := schema.Load([]byte(`
collections:
  articles:
    name: Articles
    fields:
      title:
        type: text
        required: true
      slug:
        type: slug
        from: title
`))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, store)
	t1 := time.Date(2026, 12, 20, 8, 30, 0, 0, time.UTC)
	t2 := t1.Add(3 * time.Hour)
	now := t1
	svc.SetClock(func() time.Time { return now })

	ctx := context.Background()
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "SQLite Post"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	now = t2
	if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.FirstPublishedAt == nil || !got.FirstPublishedAt.Equal(t1) {
		t.Fatalf("FirstPublishedAt = %v, want %v", got.FirstPublishedAt, t1)
	}
	if got.LastPublishedAt == nil || !got.LastPublishedAt.Equal(t2) {
		t.Fatalf("LastPublishedAt = %v, want %v", got.LastPublishedAt, t2)
	}

	if _, err = svc.Trash(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	trashed, err := store.Get(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if trashed.DeletedAt == nil || trashed.Published {
		t.Fatalf("trashed record = %+v", trashed)
	}
	if _, err = svc.RestoreFromTrash(ctx, "articles", rec.ID); err != nil {
		t.Fatalf("RestoreFromTrash error = %v", err)
	}
	restored, err := store.Get(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.DeletedAt != nil || restored.Published {
		t.Fatalf("restored record = %+v, want active draft", restored)
	}
}

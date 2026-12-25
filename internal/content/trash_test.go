package content_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func trashTestModel(t *testing.T) *schema.Model {
	t.Helper()
	m, err := schema.Load([]byte(`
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
      author:
        type: relation
        to: authors
  authors:
    name: Authors
    fields:
      name:
        type: text
        required: true
`))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestPublish_TracksFirstAndLastPublishedTimestamps(t *testing.T) {
	ctx := context.Background()
	svc := content.NewService(trashTestModel(t), content.NewMemoryRepository())
	t1 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(2 * time.Hour)
	now := t1
	svc.SetClock(func() time.Time { return now })

	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Launch"})
	if err != nil {
		t.Fatal(err)
	}
	if rec.FirstPublishedAt != nil || rec.LastPublishedAt != nil {
		t.Fatalf("draft should have nil publish timestamps: first=%v last=%v", rec.FirstPublishedAt, rec.LastPublishedAt)
	}

	pub1, err := svc.Publish(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if pub1.FirstPublishedAt == nil || !pub1.FirstPublishedAt.Equal(t1) || pub1.LastPublishedAt == nil || !pub1.LastPublishedAt.Equal(t1) {
		t.Fatalf("first publish timestamps = (%v, %v), want (%v, %v)", pub1.FirstPublishedAt, pub1.LastPublishedAt, t1, t1)
	}

	if _, err = svc.Unpublish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	now = t2
	pub2, err := svc.Publish(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if pub2.FirstPublishedAt == nil || !pub2.FirstPublishedAt.Equal(t1) {
		t.Fatalf("FirstPublishedAt = %v, want preserved %v", pub2.FirstPublishedAt, t1)
	}
	if pub2.LastPublishedAt == nil || !pub2.LastPublishedAt.Equal(t2) {
		t.Fatalf("LastPublishedAt = %v, want updated %v", pub2.LastPublishedAt, t2)
	}
}

func TestTrash_ReleasesSlugAndRestoresAsDraft(t *testing.T) {
	ctx := context.Background()
	svc := content.NewService(trashTestModel(t), content.NewMemoryRepository())
	now := time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return now })

	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Hello World"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}

	trashed, err := svc.Trash(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatalf("Trash error = %v", err)
	}
	if trashed.Published || trashed.Live != nil || trashed.DeletedAt == nil || !trashed.DeletedAt.Equal(now) {
		t.Fatalf("trashed record = %+v", trashed)
	}
	if _, err = svc.Get(ctx, "articles", rec.ID, true); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("public Get of trashed record = %v, want ErrNotFound", err)
	}
	list, err := svc.ListTrash(ctx, "articles")
	if err != nil || len(list) != 1 || list[0].ID != rec.ID {
		t.Fatalf("ListTrash = (%v, %v), want [%s]", list, err, rec.ID)
	}

	// Slug is released while trashed so a new record can take it.
	replacement, err := svc.Create(ctx, "articles", map[string]any{"title": "Other", "slug": "hello-world"})
	if err != nil {
		t.Fatalf("Create with released slug error = %v", err)
	}
	// Restoring while the slug is taken fails with a validation error on the slug field.
	_, err = svc.RestoreFromTrash(ctx, "articles", rec.ID)
	var verr *content.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("RestoreFromTrash with conflicting slug = %v, want *ValidationError", err)
	}
	// Once the conflicting record is deleted, restore succeeds as a draft.
	if err = svc.Delete(ctx, "articles", replacement.ID); err != nil {
		t.Fatal(err)
	}
	restored, err := svc.RestoreFromTrash(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatalf("RestoreFromTrash error = %v", err)
	}
	if restored.DeletedAt != nil || restored.Published {
		t.Fatalf("restored record = %+v, want active draft", restored)
	}
	if list, err := svc.ListTrash(ctx, "articles"); err != nil || len(list) != 0 {
		t.Fatalf("ListTrash after restore = (%v, %v), want empty", list, err)
	}
}

func TestTrash_RefusesReferencedRecord(t *testing.T) {
	ctx := context.Background()
	svc := content.NewService(trashTestModel(t), content.NewMemoryRepository())

	author, err := svc.Create(ctx, "authors", map[string]any{"name": "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Create(ctx, "articles", map[string]any{"title": "Notes", "author": author.ID}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Trash(ctx, "authors", author.ID)
	var refErr *content.ReferencedError
	if !errors.As(err, &refErr) {
		t.Fatalf("Trash error = %v, want *ReferencedError", err)
	}
}

func TestTrash_TrashedRecordIsOutOfListsAndCannotBeChanged(t *testing.T) {
	ctx := context.Background()
	svc := content.NewService(trashTestModel(t), content.NewMemoryRepository())
	author, _ := svc.Create(ctx, "authors", map[string]any{"name": "Ada"})
	if _, err := svc.Trash(ctx, "authors", author.ID); err != nil {
		t.Fatal(err)
	}
	page, err := svc.ListPage(ctx, "authors", false, content.ListQuery{Pattern: schema.ImplicitPattern})
	if err != nil || len(page.Items) != 0 {
		t.Errorf("list = %v, %v; want empty", page.Items, err)
	}
	if n, _ := svc.Count(ctx, "authors", false, ""); n.Total != 0 {
		t.Errorf("count = %d, want 0", n.Total)
	}
	if opts, _ := svc.Options(ctx, "authors", content.OptionQuery{}); len(opts) != 0 {
		t.Errorf("picker offers %v", opts)
	}
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "x", "author": author.ID}); err == nil {
		t.Error("a new reference to a trashed record was accepted")
	}
	for name, op := range map[string]func() error{
		"update":  func() error { _, err := svc.Update(ctx, "authors", author.ID, map[string]any{"name": "B"}); return err },
		"publish": func() error { _, err := svc.Publish(ctx, "authors", author.ID); return err },
		"trash":   func() error { _, err := svc.Trash(ctx, "authors", author.ID); return err },
	} {
		if err := op(); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("%s of a trashed record = %v, want ErrNotFound", name, err)
		}
	}
	if _, err := svc.RestoreFromTrash(ctx, "authors", author.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RestoreFromTrash(ctx, "authors", author.ID); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("restore of a record not in the trash = %v, want ErrNotFound", err)
	}
}

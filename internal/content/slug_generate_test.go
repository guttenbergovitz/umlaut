package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func generatingService(t *testing.T) *content.Service {
	t.Helper()
	model, err := schema.Load([]byte(`collections:
  articles:
    fields:
      title: {type: text}
      slug: {type: slug, from: title}
`))
	if err != nil {
		t.Fatal(err)
	}
	return content.NewService(model, content.NewMemoryRepository())
}

func TestSlugGenerate_FromSourceWhenAbsent(t *testing.T) {
	ctx := context.Background()
	svc := generatingService(t)
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "  Hello,  World! 2026 "})
	if err != nil {
		t.Fatalf("create = %v", err)
	}
	if got := rec.Data["slug"]; got != "hello-world-2026" {
		t.Fatalf("slug = %v, want hello-world-2026", got)
	}
}

func TestSlugGenerate_CollisionGetsSuffix(t *testing.T) {
	ctx := context.Background()
	svc := generatingService(t)
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "News"}); err != nil {
		t.Fatal(err)
	}
	b, err := svc.Create(ctx, "articles", map[string]any{"title": "News"})
	if err != nil {
		t.Fatalf("second create = %v", err)
	}
	c, err := svc.Create(ctx, "articles", map[string]any{"title": "News"})
	if err != nil {
		t.Fatalf("third create = %v", err)
	}
	if b.Data["slug"] != "news-2" || c.Data["slug"] != "news-3" {
		t.Fatalf("slugs = %v, %v; want news-2, news-3", b.Data["slug"], c.Data["slug"])
	}
}

func TestSlugGenerate_FitsTheLengthLimit(t *testing.T) {
	model, err := schema.Load([]byte(`collections:
  articles:
    fields:
      title: {type: text}
      slug: {type: slug, from: title, max_length: 12}
`))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	for _, want := range []string{"spring-in", "spring-in-2", "spring-in-3"} {
		rec, err := svc.Create(context.Background(), "articles", map[string]any{"title": "Spring in Kraków"})
		if err != nil {
			t.Fatal(err)
		}
		if rec.Data["slug"] != want {
			t.Errorf("slug = %v, want %s", rec.Data["slug"], want)
		}
	}
	if _, err := svc.Create(context.Background(), "articles", map[string]any{"title": "x", "slug": "typed-by-hand-too-long"}); err == nil {
		t.Error("a slug that was typed must be refused, not cut")
	}
}

func TestSlugGenerate_ExplicitSlugIsNotRewritten(t *testing.T) {
	ctx := context.Background()
	svc := generatingService(t)
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "News", "slug": "news"}); err != nil {
		t.Fatal(err)
	}
	var verr *content.ValidationError
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "News", "slug": "news"}); !errors.As(err, &verr) {
		t.Fatalf("explicit duplicate = %v, want ValidationError", err)
	}
}

func TestSlugGenerate_NoUsableTextIsRefused(t *testing.T) {
	ctx := context.Background()
	svc := generatingService(t)
	var verr *content.ValidationError
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "!!! ???"}); !errors.As(err, &verr) {
		t.Fatalf("title with no letters = %v, want ValidationError", err)
	}
}

func TestSlugGenerate_UpdateRegeneratesOnlyWhenSlugCleared(t *testing.T) {
	ctx := context.Background()
	svc := generatingService(t)
	rec, _ := svc.Create(ctx, "articles", map[string]any{"title": "Old"})
	kept, err := svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "New", "slug": "old"})
	if err != nil || kept.Data["slug"] != "old" {
		t.Fatalf("explicit slug kept = %v, %v", kept.Data["slug"], err)
	}
	gen, err := svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "New", "slug": ""})
	if err != nil || gen.Data["slug"] != "new" {
		t.Fatalf("cleared slug = %v, %v; want new", gen.Data["slug"], err)
	}
}

func TestSlugGenerate_FromMustBeTextFieldOfTheCollection(t *testing.T) {
	if _, err := schema.Load([]byte("collections:\n  a:\n    fields:\n      n: {type: number}\n      slug: {type: slug, from: n}\n")); err == nil {
		t.Fatal("from a number field accepted")
	}
	if _, err := schema.Load([]byte("collections:\n  a:\n    fields:\n      slug: {type: slug, from: missing}\n")); err == nil {
		t.Fatal("from an unknown field accepted")
	}
}

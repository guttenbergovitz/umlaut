package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func relationService(t *testing.T) *content.Service {
	t.Helper()
	model, err := schema.Load([]byte(`collections:
  authors:
    fields:
      name: {type: text, required: true}
  articles:
    fields:
      title: {type: text}
      author: {type: relation, to: authors}
  pages:
    fields:
      title: {type: text}
      parent: {type: relation, to: pages}
`))
	if err != nil {
		t.Fatal(err)
	}
	return content.NewService(model, content.NewMemoryRepository())
}

func TestRelation_TargetMustExist(t *testing.T) {
	ctx := context.Background()
	svc := relationService(t)
	var verr *content.ValidationError
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "x", "author": "nobody"}); !errors.As(err, &verr) {
		t.Fatalf("dangling reference = %v, want ValidationError", err)
	}
	au, err := svc.Create(ctx, "authors", map[string]any{"name": "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "x", "author": au.ID}); err != nil {
		t.Fatalf("valid reference = %v", err)
	}
}

func TestRelation_ReferencedRecordCannotBeDeleted(t *testing.T) {
	ctx := context.Background()
	svc := relationService(t)
	au, _ := svc.Create(ctx, "authors", map[string]any{"name": "Ana"})
	art, _ := svc.Create(ctx, "articles", map[string]any{"title": "x", "author": au.ID})

	err := svc.Delete(ctx, "authors", au.ID)
	var refErr *content.ReferencedError
	if !errors.Is(err, content.ErrReferenced) || !errors.As(err, &refErr) {
		t.Fatalf("delete referenced author = %v, want ErrReferenced", err)
	}
	if refErr.Type != "articles" || refErr.ID != art.ID || refErr.Field != "author" {
		t.Fatalf("first blocker = %+v; want article %s field author", refErr, art.ID)
	}
	if err := svc.Delete(ctx, "articles", art.ID); err != nil {
		t.Fatalf("delete referencing article = %v", err)
	}
	if err := svc.Delete(ctx, "authors", au.ID); err != nil {
		t.Fatalf("delete author after its reference is gone = %v", err)
	}
}

func TestRelation_SelfReferenceDoesNotBlockItsOwnDelete(t *testing.T) {
	ctx := context.Background()
	svc := relationService(t)
	p, _ := svc.Create(ctx, "pages", map[string]any{"title": "root"})
	if _, err := svc.Update(ctx, "pages", p.ID, map[string]any{"title": "root", "parent": p.ID}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, "pages", p.ID); err != nil {
		t.Fatalf("self-referencing page delete = %v, want nil", err)
	}
}

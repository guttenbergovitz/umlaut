package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func multiService(t *testing.T) *content.Service {
	t.Helper()
	model, err := schema.Load([]byte(`collections:
  tags:
    fields:
      name: {type: text, required: true}
  articles:
    fields:
      title: {type: text}
      tags: {type: relation, to: tags, multiple: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	return content.NewService(model, content.NewMemoryRepository())
}

func TestMultiRelation_EveryTargetMustExistAndNoRepeats(t *testing.T) {
	ctx := context.Background()
	svc := multiService(t)
	a, _ := svc.Create(ctx, "tags", map[string]any{"name": "a"})
	b, _ := svc.Create(ctx, "tags", map[string]any{"name": "b"})
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "x", "tags": []any{a.ID, b.ID}}); err != nil {
		t.Fatalf("valid list = %v", err)
	}
	var verr *content.ValidationError
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "x", "tags": []any{a.ID, "nobody"}}); !errors.As(err, &verr) {
		t.Fatalf("dangling entry = %v, want ValidationError", err)
	}
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "x", "tags": []any{a.ID, a.ID}}); !errors.As(err, &verr) {
		t.Fatalf("repeated entry = %v, want ValidationError", err)
	}
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "x", "tags": a.ID}); !errors.As(err, &verr) {
		t.Fatalf("single value in a multiple field = %v, want ValidationError", err)
	}
}

func TestMultiRelation_AnyEntryBlocksDelete(t *testing.T) {
	ctx := context.Background()
	svc := multiService(t)
	a, _ := svc.Create(ctx, "tags", map[string]any{"name": "a"})
	b, _ := svc.Create(ctx, "tags", map[string]any{"name": "b"})
	art, _ := svc.Create(ctx, "articles", map[string]any{"title": "x", "tags": []any{a.ID, b.ID}})
	var refErr *content.ReferencedError
	if err := svc.Delete(ctx, "tags", b.ID); !errors.As(err, &refErr) || refErr.ID != art.ID || refErr.Field != "tags" {
		t.Fatalf("delete second tag = %v, want blocked by the article", err)
	}
}

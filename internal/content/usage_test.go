package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// A record the public or a translation still shows must not be deleted, even when the draft no
// longer names it.
func TestUsage_CountsThePublicCopyAndTranslations(t *testing.T) {
	model, err := schema.Load([]byte(`locales:
  default: en
  supported: [en, pl]
collections:
  authors:
    fields:
      name: {type: text}
  articles:
    localisation: {mode: fields}
    fields:
      title: {type: text}
      author: {type: relation, to: authors}
      body: {type: richtext, localized: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	repo := content.NewMemoryRepository()
	svc := content.NewService(model, repo)
	ada, err := svc.Create(ctx, "authors", map[string]any{"name": "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	art, err := svc.Create(ctx, "articles", map[string]any{"title": "T", "author": ada.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(ctx, "articles", art.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Update(ctx, "articles", art.ID, map[string]any{"title": "T"}); err != nil {
		t.Fatal(err)
	}
	refs, err := svc.Usage(ctx, "authors", ada.ID)
	if err != nil || len(refs) != 1 || refs[0] != (content.Reference{Type: "articles", ID: art.ID, Field: "author"}) {
		t.Fatalf("usage = %v %v, want the article, which the public still sees with this author", refs, err)
	}
	if err = svc.Delete(ctx, "authors", ada.ID); !errors.Is(err, content.ErrReferenced) {
		t.Fatalf("delete = %v, want it refused", err)
	}

	// Media records are made by upload, so put one straight into the store.
	pic, err := repo.Insert(ctx, content.Record{ID: "pic", Type: "media", Data: map[string]any{"title": "p", "mime": "image/png"}})
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{"type": "doc", "content": []any{map[string]any{"type": "image", "attrs": map[string]any{"media": pic.ID, "alt": "a"}}}}
	if _, err = svc.SetTranslation(ctx, "articles", art.ID, "pl", map[string]any{"body": doc}); err != nil {
		t.Fatal(err)
	}
	if refs, err = svc.Usage(ctx, "media", pic.ID); err != nil || len(refs) != 1 {
		t.Fatalf("usage of a picture in a translation = %v %v", refs, err)
	}
}

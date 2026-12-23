package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestDelete_RefusesMediaReferencedInRichText(t *testing.T) {
	model, err := schema.Load([]byte(`
collections:
  articles:
    name: Articles
    fields:
      title:
        type: text
        required: true
      body:
        type: richtext
`))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	ctx := context.Background()

	mediaRec, err := svc.CreateMedia(ctx, "root", map[string]any{
		"title":    "Hero",
		"filename": "hero.png",
		"mime":     "image/png",
		"bytes":    float64(1234),
		"width":    float64(800),
		"height":   float64(600),
	})
	if err != nil {
		t.Fatal(err)
	}
	article, err := svc.Create(ctx, "articles", map[string]any{
		"title": "Post",
		"body": map[string]any{
			"type": "doc",
			"content": []any{
				map[string]any{
					"type":  "image",
					"attrs": map[string]any{"media": mediaRec.ID, "alt": "Hero"},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	err = svc.Delete(ctx, schema.MediaType, mediaRec.ID)
	var refErr *content.ReferencedError
	if !errors.As(err, &refErr) {
		t.Fatalf("Delete error = %v, want *ReferencedError", err)
	}
	if refErr.Type != "articles" || refErr.ID != article.ID || refErr.Field != "body" {
		t.Fatalf("ReferencedError = %+v, want articles/%s/body", refErr, article.ID)
	}
}

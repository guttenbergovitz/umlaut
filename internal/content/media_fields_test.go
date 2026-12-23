package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestMediaFields_ValidateTypeAndBlockDelete(t *testing.T) {
	model, err := schema.Load([]byte(`
collections:
  articles:
    name: Articles
    fields:
      title: {type: text, required: true}
      cover: {type: image}
      attachment: {type: file}
`))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	ctx := context.Background()

	img, err := svc.CreateMedia(ctx, "root", map[string]any{
		"title": "Cover", "filename": "cover.png", "mime": "image/png",
		"bytes": float64(100), "width": float64(10), "height": float64(10),
	})
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := svc.CreateMedia(ctx, "root", map[string]any{
		"title": "Spec", "filename": "spec.pdf", "mime": "application/pdf",
		"bytes": float64(200), "width": float64(0), "height": float64(0),
	})
	if err != nil {
		t.Fatal(err)
	}

	// PDF in an image field is refused.
	_, err = svc.Create(ctx, "articles", map[string]any{"title": "Bad", "cover": pdf.ID})
	var verr *content.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("Create(pdf in image field) = %v, want *ValidationError", err)
	}

	// Image in cover and PDF in attachment succeed.
	art, err := svc.Create(ctx, "articles", map[string]any{"title": "Good", "cover": img.ID, "attachment": pdf.ID})
	if err != nil {
		t.Fatalf("Create(valid media fields) = %v", err)
	}

	// Deleting either referenced media item is blocked.
	for _, id := range []string{img.ID, pdf.ID} {
		err = svc.Delete(ctx, schema.MediaType, id)
		var refErr *content.ReferencedError
		if !errors.As(err, &refErr) {
			t.Fatalf("Delete(%s) = %v, want *ReferencedError", id, err)
		}
		if refErr.Type != "articles" || refErr.ID != art.ID {
			t.Fatalf("ReferencedError = %+v, want articles/%s", refErr, art.ID)
		}
	}
}

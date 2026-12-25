package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestAPI_LocaleQueryResolvesOverlayAndSetsHeader(t *testing.T) {
	model, err := schema.Load([]byte(`
locales:
  default: en
  supported: [en, pl]
collections:
  articles:
    localisation:
      mode: fields
      fallback: chain
      public_fallback: none
    fields:
      title: {type: text, required: true, localized: true}
      author: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}
	repo := content.NewMemoryRepository()
	svc := content.NewService(model, repo)
	h := NewHandler(svc, token)

	ctx := context.Background()
	rec, err := repo.Insert(ctx, content.Record{
		Type:      "articles",
		Published: true,
		Data:      map[string]any{"title": "Hello", "author": "Ada"},
		Live:      map[string]any{"title": "Hello", "author": "Ada"},
		Translations: map[string]map[string]any{
			"pl": {"title": "Cześć"},
		},
		LiveTranslations: map[string]map[string]any{
			"pl": {"title": "Cześć"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	got := do(t, h, "GET", "/api/v1/articles/"+rec.ID+"?locale=pl", "", "")
	if got.Code != http.StatusOK {
		t.Fatalf("GET ?locale=pl = %d %s", got.Code, got.Body.String())
	}
	if lang := got.Header().Get("Content-Language"); lang != "pl" {
		t.Fatalf("Content-Language = %q, want pl", lang)
	}
	data := decode(t, got)["data"].(map[string]any)
	if data["title"] != "Cześć" || data["author"] != "Ada" {
		t.Fatalf("resolved data = %v", data)
	}

	// Missing translation on public read returns 404 when public_fallback is none.
	missing := do(t, h, "GET", "/api/v1/articles/"+rec.ID+"?locale=de", "", "")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("GET ?locale=de = %d, want 404", missing.Code)
	}
}

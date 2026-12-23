package content_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestResolveLocale_FieldsDocumentAndFallbackPolicies(t *testing.T) {
	model, err := schema.Load([]byte(`
locales:
  default: en
  supported: [en, pl, pt, pt-BR]
  fallbacks:
    pt-BR: [pt, en]
collections:
  articles:
    localisation:
      mode: fields
      fallback: chain
      public_fallback: none
    fields:
      title: {type: text, localized: true}
      author: {type: text}
  pages:
    localisation:
      mode: document
      fallback: chain
      public_fallback: none
    fields:
      title: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}

	art := content.Record{
		ID:   "a1",
		Type: "articles",
		Data: map[string]any{"title": "English title", "author": "Ada"},
		Translations: map[string]map[string]any{
			"pt": {"title": "Título PT", "author": "Ignored because not localized"},
		},
	}

	// Editorial pt-BR falls back through pt to overlay title while keeping shared author.
	got, served, ok := content.ResolveLocale(model, "articles", art, "pt-BR", false)
	if !ok || served != "pt" || got.Data["title"] != "Título PT" || got.Data["author"] != "Ada" {
		t.Fatalf("editorial fields pt-BR = (%v, %q, %v)", got.Data, served, ok)
	}
	// Public pt-BR with public_fallback: none returns ok=false instead of wrong language.
	if _, _, ok = content.ResolveLocale(model, "articles", art, "pt-BR", true); ok {
		t.Fatal("public pt-BR should not fall back when public_fallback is none")
	}

	page := content.Record{
		ID:   "p1",
		Type: "pages",
		Data: map[string]any{"title": "Home EN"},
		Translations: map[string]map[string]any{
			"pl": {"title": "Start PL"},
		},
	}
	gotPage, served, ok := content.ResolveLocale(model, "pages", page, "pl", true)
	if !ok || served != "pl" || gotPage.Data["title"] != "Start PL" {
		t.Fatalf("public document pl = (%v, %q, %v)", gotPage.Data, served, ok)
	}
	if _, _, ok := content.ResolveLocale(model, "pages", page, "pt-BR", true); ok {
		t.Fatal("public document pt-BR should return ok=false")
	}
}

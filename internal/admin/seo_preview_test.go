package admin

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestEditorView_BuildsSEOPreview(t *testing.T) {
	model, err := schema.Load([]byte(`
collections:
  landing:
    seo: true
    fields:
      title: {type: text}
      slug: {type: slug}
  notes:
    fields:
      title: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}

	v := newEditorView(model.Collections["landing"], nil, "Edit", "/admin/landing/1", "csrf", map[string]string{
		"title":           "Fallback title",
		"slug":            "spring",
		"seo_description": "Launch summary.",
		"seo_noindex":     "on",
	}, nil)
	if v.SEO == nil {
		t.Fatal("expected SEO preview for seo: true collection")
	}
	if v.SEO.Title != "Fallback title" || v.SEO.URL != "/spring" || v.SEO.Description != "Launch summary." || !v.SEO.NoIndex {
		t.Fatalf("SEO preview = %+v", *v.SEO)
	}

	plain := newEditorView(model.Collections["notes"], nil, "Edit", "/admin/notes/1", "csrf", nil, nil)
	if plain.SEO != nil {
		t.Fatalf("expected no SEO preview for plain collection, got %+v", *plain.SEO)
	}
}

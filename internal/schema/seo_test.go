package schema

import (
	"strings"
	"testing"
)

func TestSchema_SEOPresetAddsValidatedFields(t *testing.T) {
	model, err := Load([]byte(`
collections:
  landing_pages:
    name: Landing pages
    seo: true
    fields:
      title:
        type: text
        required: true
`))
	if err != nil {
		t.Fatalf("Load error = %v", err)
	}
	coll := model.Collections["landing_pages"]
	for _, name := range []string{"seo_title", "seo_description", "seo_canonical", "seo_noindex"} {
		if _, ok := coll.Fields[name]; !ok {
			t.Fatalf("expected %q to be added by seo preset", name)
		}
	}

	okRec := map[string]any{
		"title":           "Spring launch",
		"seo_title":       "Spring launch — Example",
		"seo_description": "A short summary for search engines.",
		"seo_canonical":   "https://example.com/spring-launch",
		"seo_noindex":     false,
	}
	if errs := coll.Validate(okRec); len(errs) != 0 {
		t.Fatalf("Validate(okRec) = %v, want none", errs)
	}

	badRec := map[string]any{
		"title":           "Spring launch",
		"seo_title":       strings.Repeat("a", 71),
		"seo_description": strings.Repeat("b", 161),
		"seo_noindex":     "nope",
	}
	if errs := coll.Validate(badRec); len(errs) != 3 {
		t.Fatalf("Validate(badRec) = %v, want 3 field errors", errs)
	}
}

func TestSchema_SEOPresetRefusesFieldCollision(t *testing.T) {
	_, err := Load([]byte(`
collections:
  landing_pages:
    name: Landing pages
    seo: true
    fields:
      seo_title:
        type: text
`))
	if err == nil || !strings.Contains(err.Error(), "collides with seo preset") {
		t.Fatalf("Load error = %v, want collision error", err)
	}
}

package richtext_test

import (
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/richtext"
)

func TestRenderHTML_WithMediaURLResolver(t *testing.T) {
	doc := map[string]any{
		"type": "doc",
		"content": []any{
			map[string]any{
				"type":  "image",
				"attrs": map[string]any{"media": "m1", "alt": "A & B"},
			},
		},
	}
	def, err := richtext.RenderHTML(doc)
	if err != nil {
		t.Fatal(err)
	}
	if def != `<figure><img src="/media/m1/large.webp" alt="A &amp; B"></figure>` {
		t.Errorf("default output changed: %s", def)
	}
	custom, err := richtext.RenderHTML(doc, richtext.WithMediaURL(func(id string) string { return "https://cdn.example/img/" + id + ".webp" }))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(custom, `src="https://cdn.example/img/m1.webp"`) {
		t.Errorf("custom media URL not used: %s", custom)
	}
}

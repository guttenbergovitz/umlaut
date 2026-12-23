package admin

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestRichText_FormRoundTrip(t *testing.T) {
	doc := map[string]any{
		"type": "doc",
		"content": []any{
			map[string]any{
				"type":    "paragraph",
				"content": []any{map[string]any{"type": "text", "text": "Hello"}},
			},
		},
	}
	raw := rawValue(schema.RichText, doc)
	if raw == "" {
		t.Fatal("rawValue returned empty string for richtext document")
	}
	got, ok := typedValue(schema.RichText, raw).(map[string]any)
	if !ok || got["type"] != "doc" {
		t.Fatalf("typedValue(raw) = %#v, want doc map", got)
	}
	// Invalid JSON stays a string so schema validation reports an error on the field.
	if bad, ok := typedValue(schema.RichText, "{not-json").(string); !ok || bad != "{not-json" {
		t.Fatalf("typedValue(invalid) = %#v, want original string", bad)
	}
}

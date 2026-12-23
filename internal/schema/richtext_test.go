package schema

import (
	"testing"
)

func TestSchema_RichTextFieldValidatesDocuments(t *testing.T) {
	raw := []byte(`
collections:
  pages:
    name: Pages
    fields:
      title:
        type: text
        required: true
      body:
        type: richtext
        required: true
`)
	model, err := Load(raw)
	if err != nil {
		t.Fatalf("Load error = %v", err)
	}

	valid := map[string]any{
		"title": "Hello",
		"body": map[string]any{
			"type": "doc",
			"content": []any{
				map[string]any{
					"type":    "paragraph",
					"content": []any{map[string]any{"type": "text", "text": "Welcome"}},
				},
			},
		},
	}
	if errs := model.Collections["pages"].Validate(valid); len(errs) != 0 {
		t.Fatalf("Validate(valid) = %v, want none", errs)
	}

	invalid := map[string]any{
		"title": "Hello",
		"body": map[string]any{
			"type": "doc",
			"content": []any{
				map[string]any{"type": "script"},
			},
		},
	}
	if errs := model.Collections["pages"].Validate(invalid); len(errs) == 0 {
		t.Fatal("Validate(invalid) succeeded, want field error")
	}
}

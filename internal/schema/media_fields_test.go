package schema

import "testing"

func TestSchema_ImageAndFileFieldRules(t *testing.T) {
	ok, err := Load([]byte(`
collections:
  articles:
    fields:
      cover: {type: image}
      gallery: {type: image, multiple: true}
      download: {type: file}
`))
	if err != nil {
		t.Fatalf("Load valid media fields error = %v", err)
	}
	c := ok.Collections["articles"]
	if errs := c.Validate(map[string]any{"cover": "m1", "gallery": []any{"m1", "m2"}, "download": "m3"}); len(errs) != 0 {
		t.Fatalf("Validate valid = %v, want none", errs)
	}

	bad := map[string]string{
		"to on image":        "collections:\n  a:\n    fields:\n      x: {type: image, to: other}\n",
		"repeatable on file": "collections:\n  a:\n    fields:\n      x: {type: file, repeatable: true}\n",
		"filter on image":    "collections:\n  a:\n    fields:\n      x: {type: image, filter: {kind: photo}}\n",
	}
	for name, src := range bad {
		if _, err := Load([]byte(src)); err == nil {
			t.Errorf("%s: expected Load error", name)
		}
	}
}

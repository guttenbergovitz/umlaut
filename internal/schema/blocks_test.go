package schema

import "testing"

func blocksModel(t *testing.T) *Model {
	t.Helper()
	m, err := Load([]byte(`collections:
  pages:
    fields:
      title: {type: text, required: true}
      body:
        type: blocks
        repeatable: true
        max_items: 5
        blocks:
          text:
            fields:
              copy: {type: textarea, required: true}
          image:
            fields:
              src: {type: text, required: true}
              caption: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestBlocks_EachEntryFollowsItsBlockType(t *testing.T) {
	c := blocksModel(t).Collections["pages"]
	ok := map[string]any{"title": "x", "body": []any{
		map[string]any{"type": "text", "copy": "hello"},
		map[string]any{"type": "image", "src": "/a.png"},
	}}
	if errs := c.Validate(ok); len(errs) != 0 {
		t.Fatalf("valid blocks = %v", errs)
	}
}

func TestBlocks_RefusesWhatTheBlockDoesNotAllow(t *testing.T) {
	c := blocksModel(t).Collections["pages"]
	cases := map[string]map[string]any{
		"no type":                {"title": "x", "body": []any{map[string]any{"copy": "a"}}},
		"unknown type":           {"title": "x", "body": []any{map[string]any{"type": "video"}}},
		"field of another block": {"title": "x", "body": []any{map[string]any{"type": "text", "copy": "a", "src": "/a.png"}}},
		"required field missing": {"title": "x", "body": []any{map[string]any{"type": "image", "caption": "c"}}},
		"over max_items": {"title": "x", "body": []any{
			map[string]any{"type": "text", "copy": "1"}, map[string]any{"type": "text", "copy": "2"},
			map[string]any{"type": "text", "copy": "3"}, map[string]any{"type": "text", "copy": "4"},
			map[string]any{"type": "text", "copy": "5"}, map[string]any{"type": "text", "copy": "6"},
		}},
	}
	for name, data := range cases {
		if errs := c.Validate(data); len(errs) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestBlocks_AllowRichTextInsideBlockVariant(t *testing.T) {
	m, err := Load([]byte(`collections:
  pages:
    fields:
      title: {type: text, required: true}
      sections:
        type: blocks
        repeatable: true
        blocks:
          prose:
            fields:
              body: {type: richtext, required: true}
`))
	if err != nil {
		t.Fatalf("Load error = %v", err)
	}
	c := m.Collections["pages"]
	ok := map[string]any{
		"title": "Landing",
		"sections": []any{
			map[string]any{
				"type": "prose",
				"body": map[string]any{
					"type": "doc",
					"content": []any{
						map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Hi"}}},
					},
				},
			},
		},
	}
	if errs := c.Validate(ok); len(errs) != 0 {
		t.Fatalf("valid richtext block = %v", errs)
	}
	bad := map[string]any{
		"title": "Landing",
		"sections": []any{
			map[string]any{
				"type": "prose",
				"body": map[string]any{"type": "doc", "content": []any{map[string]any{"type": "script"}}},
			},
		},
	}
	if errs := c.Validate(bad); len(errs) == 0 {
		t.Fatal("invalid richtext inside block was accepted")
	}
}

func TestBlocks_LoadRules(t *testing.T) {
	bad := map[string]string{
		"blocks not repeatable": "collections:\n  a:\n    fields:\n      b: {type: blocks, blocks: {t: {fields: {n: {type: text}}}}}\n",
		"no blocks":             "collections:\n  a:\n    fields:\n      b: {type: blocks, repeatable: true}\n",
		"block without fields":  "collections:\n  a:\n    fields:\n      b: {type: blocks, repeatable: true, blocks: {t: {}}}\n",
		"field named type":      "collections:\n  a:\n    fields:\n      b: {type: blocks, repeatable: true, blocks: {t: {fields: {type: {type: text}}}}}\n",
		"nested blocks":         "collections:\n  a:\n    fields:\n      b: {type: blocks, repeatable: true, blocks: {t: {fields: {c: {type: blocks, repeatable: true, blocks: {u: {fields: {n: {type: text}}}}}}}}}\n",
	}
	for name, src := range bad {
		if _, err := Load([]byte(src)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

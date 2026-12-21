package schema

import "testing"

func groupModel(t *testing.T) *Model {
	t.Helper()
	m, err := Load([]byte(`collections:
  pages:
    fields:
      title: {type: text, required: true}
      blocks:
        type: group
        repeatable: true
        max_items: 2
        fields:
          heading: {type: text, required: true}
          rank: {type: number}
`))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestGroup_ListOfEntriesWithTheirFields(t *testing.T) {
	c := groupModel(t).Collections["pages"]
	ok := map[string]any{"title": "x", "blocks": []any{
		map[string]any{"heading": "A", "rank": 1.0},
		map[string]any{"heading": "B"},
	}}
	if errs := c.Validate(ok); len(errs) != 0 {
		t.Fatalf("valid entries = %v", errs)
	}
}

func TestGroup_RefusesBadEntries(t *testing.T) {
	c := groupModel(t).Collections["pages"]
	cases := map[string]map[string]any{
		"entry is not an object":  {"title": "x", "blocks": []any{"text"}},
		"unknown key in an entry": {"title": "x", "blocks": []any{map[string]any{"heading": "A", "extra": 1.0}}},
		"required key missing":    {"title": "x", "blocks": []any{map[string]any{"rank": 1.0}}},
		"wrong type inside entry": {"title": "x", "blocks": []any{map[string]any{"heading": "A", "rank": "high"}}},
		"over max_items":          {"title": "x", "blocks": []any{map[string]any{"heading": "a"}, map[string]any{"heading": "b"}, map[string]any{"heading": "c"}}},
	}
	for name, data := range cases {
		if errs := c.Validate(data); len(errs) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestGroup_LoadRules(t *testing.T) {
	bad := map[string]string{
		"group without fields":    "collections:\n  a:\n    fields:\n      g: {type: group, repeatable: true}\n",
		"group not repeatable":    "collections:\n  a:\n    fields:\n      g: {type: group, fields: {n: {type: text}}}\n",
		"nested group":            "collections:\n  a:\n    fields:\n      g: {type: group, repeatable: true, fields: {h: {type: group, repeatable: true, fields: {n: {type: text}}}}}\n",
		"relation inside group":   "collections:\n  a:\n    fields:\n      g: {type: group, repeatable: true, fields: {r: {type: relation, to: a}}}\n",
		"slug inside group":       "collections:\n  a:\n    fields:\n      g: {type: group, repeatable: true, fields: {s: {type: slug}}}\n",
		"repeatable inside group": "collections:\n  a:\n    fields:\n      g: {type: group, repeatable: true, fields: {n: {type: text, repeatable: true}}}\n",
	}
	for name, src := range bad {
		if _, err := Load([]byte(src)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

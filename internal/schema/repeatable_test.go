package schema

import "testing"

func repeatModel(t *testing.T) *Model {
	t.Helper()
	m, err := Load([]byte(`collections:
  articles:
    fields:
      title: {type: text, required: true}
      tags: {type: text, repeatable: true, max_items: 3}
      scores: {type: number, repeatable: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRepeatable_ListOfValuesOfTheFieldType(t *testing.T) {
	c := repeatModel(t).Collections["articles"]
	if errs := c.Validate(map[string]any{"title": "x", "tags": []any{"a", "b"}, "scores": []any{1.0, 2.5}}); len(errs) != 0 {
		t.Fatalf("valid lists = %v", errs)
	}
	if errs := c.Validate(map[string]any{"title": "x", "tags": []any{}}); len(errs) != 0 {
		t.Fatalf("empty list = %v, want accepted", errs)
	}
}

func TestRepeatable_RefusesWhatTheFieldCannotHold(t *testing.T) {
	c := repeatModel(t).Collections["articles"]
	cases := map[string]map[string]any{
		"not a list":         {"title": "x", "tags": "a"},
		"item of wrong type": {"title": "x", "scores": []any{1.0, "two"}},
		"over max_items":     {"title": "x", "tags": []any{"a", "b", "c", "d"}},
	}
	for name, data := range cases {
		if errs := c.Validate(data); len(errs) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRepeatable_LoadRules(t *testing.T) {
	bad := map[string]string{
		"max_items without repeatable": "collections:\n  a:\n    fields:\n      t: {type: text, max_items: 2}\n",
		"repeatable relation":          "collections:\n  a:\n    fields:\n      t: {type: relation, to: a, repeatable: true}\n",
		"repeatable slug":              "collections:\n  a:\n    fields:\n      s: {type: slug, repeatable: true}\n",
		"negative max_items":           "collections:\n  a:\n    fields:\n      t: {type: text, repeatable: true, max_items: -1}\n",
	}
	for name, src := range bad {
		if _, err := Load([]byte(src)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

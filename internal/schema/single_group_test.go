package schema

import (
	"strings"
	"testing"
)

const singleGroupModel = `collections:
  pages:
    fields:
      title: {type: text}
      meta:
        type: group
        tab: Meta
        fields:
          heading: {type: text, required: true}
          rank: {type: number}
`

func TestSingleGroup_HoldsOneObject(t *testing.T) {
	m, err := Load([]byte(singleGroupModel))
	if err != nil {
		t.Fatal(err)
	}
	c := m.Collections["pages"]
	if errs := c.Validate(map[string]any{"title": "x"}); len(errs) != 0 {
		t.Fatalf("an absent optional group = %v", errs)
	}
	errs := c.Validate(map[string]any{"meta": map[string]any{"rank": 1.0}})
	want := FieldError{Field: "meta", Message: "field heading is required", Entry: 1, Sub: "heading"}
	if len(errs) != 1 || errs[0] != want {
		t.Fatalf("errors = %+v, want %+v", errs, want)
	}
	if errs := c.Validate(map[string]any{"meta": []any{}}); len(errs) == 0 {
		t.Error("a list was accepted for a single group")
	}
}

func TestSingleGroup_TabIsForTopLevelFieldsBesideNoSidebar(t *testing.T) {
	for name, model := range map[string]string{
		"sub-field": strings.Replace(singleGroupModel, "rank: {type: number}", "rank: {type: number, tab: X}", 1),
		"sidebar":   strings.Replace(singleGroupModel, "title: {type: text}", "title: {type: text, tab: X, placement: sidebar}", 1),
	} {
		if _, err := Load([]byte(model)); err == nil {
			t.Errorf("%s: a tab was accepted", name)
		}
	}
}

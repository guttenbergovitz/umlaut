package schema

import (
	"slices"
	"testing"
)

func selectModel(field string) []byte {
	return []byte("collections:\n  a:\n    fields:\n      f: " + field + "\n")
}

func TestChoices_PlainAndLabelledOptions(t *testing.T) {
	model, err := Load(selectModel("{type: select, multiple: true, max_items: 2, options: [draft, {value: in_review, label: In review}, done]}"))
	if err != nil {
		t.Fatal(err)
	}
	f := model.Collections["a"].Fields["f"]
	if !slices.Equal(f.Options.Values(), []string{"draft", "in_review", "done"}) {
		t.Errorf("values = %v", f.Options.Values())
	}
	if f.Options.Label("in_review") != "In review" || f.Options.Label("draft") != "draft" || f.Options.Label("gone") != "gone" {
		t.Errorf("labels = %v", f.Options)
	}
	if msg := checkValue(f, []any{"draft", "in_review"}); msg != "" {
		t.Errorf("two of two: %s", msg)
	}
	if checkValue(f, []any{"draft", "in_review", "done"}) == "" {
		t.Error("three accepted over a limit of two")
	}
	if checkValue(f, []any{"In review"}) == "" {
		t.Error("a label accepted as a value")
	}
}

func TestChoices_RefusesBadOptions(t *testing.T) {
	for _, field := range []string{
		"{type: select, options: [{label: x}]}", "{type: select, options: [{value: x, labl: y}]}",
		"{type: select, options: [x, x]}", "{type: select, options: [x], max_items: 1}",
		"{type: select, options: [[x]]}",
	} {
		if _, err := Load(selectModel(field)); err == nil {
			t.Errorf("%s: accepted", field)
		}
	}
}

package content_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func labelled(t *testing.T, label string) schema.Collection {
	t.Helper()
	src := "collections:\n  items:\n    " + label + "fields:\n      title: {type: text}\n      name: {type: text}\n      code: {type: text}\n      year: {type: number}\n      state: {type: select, options: [draft, live]}\n"
	m, err := schema.Load([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return m.Collections["items"]
}

func TestLabel_PatternAndFieldName(t *testing.T) {
	rec := content.Record{ID: "r1", Data: map[string]any{"title": "Ignored", "code": "A-1", "year": 2026.0, "state": "live"}}
	if got := content.RecordLabel(labelled(t, "label: \"{code} ({year}) {state}\"\n    "), rec); got != "A-1 (2026) live" {
		t.Fatalf("pattern label = %q", got)
	}
	if got := content.RecordLabel(labelled(t, "label: code\n    "), rec); got != "A-1" {
		t.Fatalf("field label = %q", got)
	}
}

func TestLabel_FallsBackToTitleNameThenID(t *testing.T) {
	c := labelled(t, "")
	if got := content.RecordLabel(c, content.Record{ID: "r1", Data: map[string]any{"title": "  Hello  "}}); got != "Hello" {
		t.Fatalf("title = %q", got)
	}
	if got := content.RecordLabel(c, content.Record{ID: "r2", Data: map[string]any{"name": "Ana"}}); got != "Ana" {
		t.Fatalf("name = %q", got)
	}
	if got := content.RecordLabel(c, content.Record{ID: "r3", Data: map[string]any{}}); got != "r3" {
		t.Fatalf("id = %q", got)
	}
}

func TestLabel_EmptyPatternResultFallsBack(t *testing.T) {
	c := labelled(t, "label: \"{code}\"\n    ")
	if got := content.RecordLabel(c, content.Record{ID: "r9", Data: map[string]any{"title": "T"}}); got != "T" {
		t.Fatalf("blank code = %q, want title fallback", got)
	}
}

func TestLabel_LoadRules(t *testing.T) {
	bad := map[string]string{
		"unknown field":       "collections:\n  a:\n    label: nope\n    fields:\n      t: {type: text}\n",
		"boolean field":       "collections:\n  a:\n    label: b\n    fields:\n      b: {type: boolean}\n",
		"unknown in pattern":  "collections:\n  a:\n    label: \"{nope}\"\n    fields:\n      t: {type: text}\n",
		"unclosed brace":      "collections:\n  a:\n    label: \"{t\"\n    fields:\n      t: {type: text}\n",
		"relation in pattern": "collections:\n  a:\n    label: \"{r}\"\n    fields:\n      r: {type: relation, to: a}\n",
	}
	for name, src := range bad {
		if _, err := schema.Load([]byte(src)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

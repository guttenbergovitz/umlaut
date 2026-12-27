package admin

import (
	"net/url"
	"reflect"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestEntries_KeepReferences(t *testing.T) {
	f := schema.Field{Type: schema.Blocks, Repeatable: true, Blocks: map[string]schema.Field{"hero": {Fields: map[string]schema.Field{
		"picture": {Type: schema.Image},
		"people":  {Type: schema.Relation, To: "authors", Multiple: true},
	}}}}
	entries := parseEntries(url.Values{
		"sections.0.type": {"hero"}, "sections.0.picture": {"m1"}, "sections.0.people": {"a1", "a2"},
	}, "sections", f)
	data := entriesData(f, entries)
	want := []any{map[string]any{"type": "hero", "picture": "m1", "people": []any{"a1", "a2"}}}
	if !reflect.DeepEqual(data, want) {
		t.Fatalf("data = %v, want %v", data, want)
	}
	if again := entriesData(f, entriesFrom(f, data)); !reflect.DeepEqual(again, want) {
		t.Fatalf("round trip = %v", again)
	}
}

// The picker script names a chosen record from this block; without it a section shows an ID.
func TestLabels_NameChoicesInsideSections(t *testing.T) {
	picker := func(id, label string) *relationView {
		return &relationView{Picks: []pick{{ID: id, Label: label, Selected: true}, {ID: "other", Label: "Not chosen"}}}
	}
	v := editorView{
		Relations:  []relationView{*picker("a1", "Top")},
		Structured: []structuredView{{Entries: []entryView{{Fields: []editorField{{Relation: picker("m1", "Red dot")}, {}}}}}},
	}
	if got, want := v.labelsJSON(), `{"a1":"Top","m1":"Red dot"}`; got != want {
		t.Fatalf("labels = %s, want %s", got, want)
	}
}

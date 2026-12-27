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

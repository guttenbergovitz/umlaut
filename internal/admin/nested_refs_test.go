package admin

import (
	"context"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestEntries_KeepReferences(t *testing.T) {
	f := schema.Field{Type: schema.Blocks, Repeatable: true, Blocks: map[string]schema.Field{"hero": {Fields: map[string]schema.Field{
		"picture": {Type: schema.Image},
		"people":  {Type: schema.Relation, To: schema.Names{"authors"}, Multiple: true},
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

// A list of chosen records is edited in order: one row per record, posted in the order shown.
func TestRelationInput_ListsChoicesInTheirOrder(t *testing.T) {
	picks := []pick{{ID: "a", Label: "Ann", Selected: true}, {ID: "b", Label: "Bob", Selected: true}, {ID: "c", Label: "Cy"}}
	r := relationView{Name: "people", Caption: "People", Multiple: true, Target: "authors", Picks: []pick{picks[1], picks[0]}}
	var out strings.Builder
	if err := relationInput(r, "/op").Render(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	rows, _, _ := strings.Cut(out.String(), "<template>")
	b, a := strings.Index(rows, `name="people" value="b"`), strings.Index(rows, `name="people" value="a"`)
	if b < 0 || a < b || strings.Contains(rows, `value="c"`) || strings.Contains(out.String(), "<select") {
		t.Fatalf("rows out of order: %s", rows)
	}
	for _, want := range []string{"data-collection-action=\"add\"", "data-collection-action=\"up\"", "data-reference-picker"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
}

// A hidden sub-field is not shown, but its value has to survive a save: it travels as hidden input.
func TestEntries_HiddenSubFieldsKeepTheirValue(t *testing.T) {
	f := schema.Field{Type: schema.Blocks, Repeatable: true, Blocks: map[string]schema.Field{"b": {
		Order: []string{"code", "shown", "people"},
		Fields: map[string]schema.Field{
			"code":   {Type: schema.Text, Hidden: true},
			"shown":  {Type: schema.Text},
			"people": {Type: schema.Relation, To: schema.Names{"authors"}, Multiple: true, Hidden: true},
		},
	}}}
	coll := schema.Collection{Fields: map[string]schema.Field{"sections": f}}
	stored := map[string]any{"sections": []any{map[string]any{"type": "b", "code": "internal-7", "shown": "Hi", "people": []any{"a1", "a2"}}}}
	v := editorView{}
	v.setStructured(coll, nil, storedEntries(coll, nil, stored), nil, "/op")
	var out strings.Builder
	if err := structuredInput(v.Structured[0], "/op").Render(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	page := out.String()
	for _, want := range []string{`type="hidden" name="sections.0.code" value="internal-7"`, `type="hidden" name="sections.0.people" value="a1"`, `type="hidden" name="sections.0.people" value="a2"`, "1. b: Hi"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, `>code<`) || strings.Contains(page, `data-field="sections.0.people"`) {
		t.Errorf("a hidden field is shown: %s", page)
	}
}

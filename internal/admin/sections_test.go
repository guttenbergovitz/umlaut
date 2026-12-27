package admin

import (
	"reflect"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// Fields written one after another with the same section share one box; others stand alone.
func TestEditorSections_GroupNeighbouringFields(t *testing.T) {
	model, err := schema.Load([]byte(`
collections:
  events:
    fields:
      title: {type: text}
      place: {type: text, section: Venue}
      city: {type: text, section: Venue}
      notes: {type: textarea}
      room: {type: text, section: Venue}
`))
	if err != nil {
		t.Fatal(err)
	}
	coll := model.Collections["events"]
	var v editorView
	v.arrange(coll)
	want := []editorSegment{
		{Names: []string{"title"}},
		{Section: "Venue", Names: []string{"place", "city"}},
		{Names: []string{"notes"}},
		{Section: "Venue", Names: []string{"room"}},
	}
	if got := v.segments(v.Main); !reflect.DeepEqual(got, want) {
		t.Errorf("segments = %+v, want %+v", got, want)
	}
}

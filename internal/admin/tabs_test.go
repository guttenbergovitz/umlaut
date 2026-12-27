package admin

import (
	"context"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func tabbedCollection() schema.Collection {
	return schema.Collection{
		Order: []string{"title", "meta"},
		Fields: map[string]schema.Field{
			"title": {Type: schema.Text},
			"meta": {Type: schema.Group, Tab: "Meta", Order: []string{"heading", "off"}, Fields: map[string]schema.Field{
				"heading": {Type: schema.Text, Required: true}, "off": {Type: schema.Boolean},
			}},
		},
	}
}

func TestTabs_SingleGroupInItsTabWithItsErrors(t *testing.T) {
	coll := tabbedCollection()
	v := editorView{Fields: []editorField{{Name: "title"}}}
	v.arrange(coll)
	verr := &content.ValidationError{Errors: []schema.FieldError{{Field: "meta", Message: "field heading is required", Entry: 1, Sub: "heading"}}}
	v.setStructured(coll, nil, map[string][]entry{"meta": {{Values: map[string]string{}}}}, verr, "/op")
	var out strings.Builder
	if err := editorFields(v).Render(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	page := out.String()
	for _, want := range []string{"data-tabs data-editor-tabs", ">Content</button>", "Meta (1 error)", `name="meta.0.heading"`, "heading (required): is required"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if !strings.Contains(page, `aria-controls="tab-panel-1" aria-selected="true"`) {
		t.Error("the refused tab is not the open one")
	}
	if strings.Contains(page, "<details class=\"entry\"") || strings.Contains(page, "remove:meta") {
		t.Errorf("a single group has section controls: %s", page)
	}
}

func TestTabs_NoneWithoutATabInTheModel(t *testing.T) {
	v := editorView{Fields: []editorField{{Name: "title"}}}
	v.arrange(schema.Collection{Fields: map[string]schema.Field{"title": {Type: schema.Text}}})
	if got := v.tabs(); got != nil {
		t.Errorf("tabs = %v", got)
	}
}

func TestEntriesData_AnEmptySingleGroupIsNotStored(t *testing.T) {
	f := tabbedCollection().Fields["meta"]
	if got := entriesData(f, parseEntries(url.Values{"meta.0.__present": {"1"}}, "meta", f)); got != nil {
		t.Errorf("empty group = %#v, want nothing", got)
	}
	got := entriesData(f, parseEntries(url.Values{"meta.0.__present": {"1"}, "meta.0.off": {"on"}}, "meta", f))
	if !reflect.DeepEqual(got, map[string]any{"off": true}) {
		t.Errorf("group = %#v", got)
	}
}

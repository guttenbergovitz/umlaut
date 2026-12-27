package admin

import (
	"context"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestEditor_SectionsShowLabelsInTheWrittenOrder(t *testing.T) {
	model, err := schema.Load([]byte(`
collections:
  pages:
    fields:
      sections:
        type: blocks
        label: Page sections
        repeatable: true
        blocks:
          zed:
            label: Opening
            fields:
              heading: {type: text, label: Main heading, help: Keep it short.}
              button: {type: url, label: Button link}
          alpha:
            fields:
              words: {type: textarea}
`))
	if err != nil {
		t.Fatal(err)
	}
	coll := model.Collections["pages"]
	v := newEditorView(coll, nil, "New", "/admin/pages/new", "token", map[string]string{}, nil)
	v.setStructured(coll, nil, map[string][]entry{"sections": {{Type: "zed", Values: map[string]string{}}}}, nil, "/op")
	var out strings.Builder
	if err = structuredInput(v.Structured[0], "/op").Render(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	page := out.String()
	last := -1
	for _, want := range []string{"Page sections", `value="zed"`, ">Opening<", `value="alpha"`, ">alpha<", "Main heading", "Keep it short.", "Button link"} {
		at := strings.Index(page, want)
		if at < last || at < 0 {
			t.Fatalf("%q missing or out of order in %s", want, page)
		}
		last = at
	}
}

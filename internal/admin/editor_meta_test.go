package admin

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestEditorView_AppliesFieldMetadata(t *testing.T) {
	model, err := schema.Load([]byte(`
collections:
  articles:
    fields:
      title:
        type: text
        label: Headline
        help: Keep it short.
      secret_note:
        type: text
        hidden: true
`))
	if err != nil {
		t.Fatal(err)
	}
	coll := model.Collections["articles"]

	v := newEditorView(coll, nil, "Edit", "/admin/articles/1", "csrf", nil, nil)
	if len(v.Fields) != 1 {
		t.Fatalf("visible fields = %d, want 1 (hidden field omitted)", len(v.Fields))
	}
	if v.Fields[0].Caption != "Headline" || v.Fields[0].Help != "Keep it short." {
		t.Fatalf("field view = %+v", v.Fields[0])
	}
	if ed := editableFields(coll, nil); ed["secret_note"].Type != "" {
		t.Fatal("hidden field must not be editable via form save")
	}
}

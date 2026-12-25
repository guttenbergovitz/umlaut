package content_test

import (
	"context"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestTaxonomy_TermsHaveOwnFieldsAndAreNamedByTheirPath(t *testing.T) {
	// parent is not written: hierarchical adds it.
	model, err := schema.Load([]byte(`
collections:
  categories:
    taxonomy: true
    hierarchical: true
    label: name
    fields:
      name: {type: text, required: true}
      intro: {type: textarea}
`))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc := content.NewService(model, content.NewMemoryRepository())
	add := func(name, parent string) string {
		data := map[string]any{"name": name, "intro": "about " + name}
		if parent != "" {
			data["parent"] = parent
		}
		rec, cerr := svc.Create(ctx, "categories", data)
		if cerr != nil {
			t.Fatal(cerr)
		}
		return rec.ID
	}
	sport := add("Sport", "")
	tech := add("Tech", "")
	add("News", tech)
	add("News", sport)

	opts, err := svc.Options(ctx, "categories", content.OptionQuery{Pattern: schema.ImplicitPattern})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, o := range opts {
		got = append(got, o.Label)
	}
	want := []string{"Sport", "Sport › News", "Tech", "Tech › News"}
	if len(got) != len(want) {
		t.Fatalf("options = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("options = %q, want %q", got, want)
		}
	}
	public, err := svc.Options(ctx, "categories", content.OptionQuery{Pattern: schema.ImplicitPattern, PublicOnly: true})
	if err != nil || len(public) != 0 {
		t.Errorf("drafts offered to the public: %v %v", public, err)
	}
}

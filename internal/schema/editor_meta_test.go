package schema

import "testing"

func TestSchema_FieldEditorMetadata(t *testing.T) {
	model, err := Load([]byte(`
collections:
  articles:
    fields:
      title:
        type: text
        required: true
        label: Headline
        help: Shown in search results and cards.
      internal_code:
        type: text
        hidden: true
`))
	if err != nil {
		t.Fatalf("Load error = %v", err)
	}
	title := model.Collections["articles"].Fields["title"]
	if title.DisplayLabel("title") != "Headline" || title.Help != "Shown in search results and cards." || title.Hidden {
		t.Fatalf("title metadata = %+v", title)
	}
	code := model.Collections["articles"].Fields["internal_code"]
	if code.DisplayLabel("internal_code") != "internal_code" || !code.Hidden {
		t.Fatalf("internal_code metadata = %+v", code)
	}
}

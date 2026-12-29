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

func TestSchema_ReadOnlyIsForVisibleTopLevelFields(t *testing.T) {
	load := func(field string) (*Model, error) {
		return Load([]byte("collections:\n  articles:\n    fields:\n      title: {type: text}\n      code: " + field + "\n"))
	}
	model, err := load("{type: text, read_only: true}")
	if err != nil {
		t.Fatal(err)
	}
	if !model.Collections["articles"].Fields["code"].ReadOnly {
		t.Error("read_only was not read")
	}
	for name, field := range map[string]string{
		"hidden":   "{type: text, read_only: true, hidden: true}",
		"in group": "{type: group, fields: {a: {type: text, read_only: true}}}",
		"in block": "{type: blocks, repeatable: true, blocks: {b: {fields: {a: {type: text, read_only: true}}}}}",
	} {
		if _, err := load(field); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

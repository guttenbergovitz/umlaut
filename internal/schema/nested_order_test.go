package schema_test

import (
	"slices"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestLoad_KeepsTheWrittenOrderAtEveryDepth(t *testing.T) {
	model, err := schema.Load([]byte(`
collections:
  pages:
    fields:
      title: {type: text}
      faq:
        type: group
        repeatable: true
        fields:
          question: {type: text}
          answer: {type: textarea}
      sections:
        type: blocks
        repeatable: true
        blocks:
          text:
            label: Text
            fields:
              heading: {type: text}
              body: {type: textarea}
          quote:
            fields:
              words: {type: textarea}
              author: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}
	pages := model.Collections["pages"]
	sections := pages.Fields["sections"]
	for what, c := range map[string]struct{ got, want []string }{
		"collection": {pages.FieldNames(), []string{"title", "faq", "sections"}},
		"group":      {pages.Fields["faq"].FieldNames(), []string{"question", "answer"}},
		"blocks":     {sections.BlockNames(), []string{"text", "quote"}},
		"block":      {sections.Blocks["quote"].FieldNames(), []string{"words", "author"}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s = %v, want %v", what, c.got, c.want)
		}
	}
}

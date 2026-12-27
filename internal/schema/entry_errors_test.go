package schema_test

import (
	"reflect"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestValidate_NamesEveryFailingFieldOfASection(t *testing.T) {
	c := schema.Collection{Fields: map[string]schema.Field{"sections": {Type: schema.Blocks, Repeatable: true, Blocks: map[string]schema.Field{
		"quote": {Order: []string{"words", "page"}, Fields: map[string]schema.Field{
			"words": {Type: schema.Textarea, Required: true},
			"page":  {Type: schema.Integer},
		}},
	}}}}
	got := c.Validate(map[string]any{"sections": []any{
		map[string]any{"type": "quote", "words": "fine"},
		map[string]any{"type": "quote", "page": 1.5},
	}})
	want := []schema.FieldError{
		{Field: "sections", Entry: 2, Sub: "words", Message: "item 2 field words is required"},
		{Field: "sections", Entry: 2, Sub: "page", Message: "item 2 field page expected a whole number"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("errors = %+v", got)
	}
}

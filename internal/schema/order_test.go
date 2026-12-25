package schema_test

import (
	"slices"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestFieldOrderAndPlacement(t *testing.T) {
	m, err := schema.Load([]byte("collections:\n  a:\n    seo: true\n    fields:\n      title: {type: text}\n      body: {type: textarea}\n      author: {type: text, placement: sidebar}\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"title", "body", "author", "seo_canonical", "seo_description", "seo_noindex", "seo_title"}
	if got := m.Collections["a"].FieldNames(); !slices.Equal(got, want) {
		t.Errorf("FieldNames = %v, want %v", got, want)
	}
	if _, err := schema.Load([]byte("collections:\n  a:\n    fields:\n      t: {type: text, placement: top}\n")); err == nil {
		t.Error("an unknown placement loaded")
	}
}

package schema

import "testing"

func TestLoad_MultipleRelationNeedsAKnownTarget(t *testing.T) {
	if _, err := Load([]byte("collections:\n  tags:\n    fields:\n      n: {type: text}\n  a:\n    fields:\n      t: {type: relation, to: tags, multiple: true}\n")); err != nil {
		t.Fatalf("valid multiple relation = %v", err)
	}
	if _, err := Load([]byte("collections:\n  a:\n    fields:\n      t: {type: relation, to: nope, multiple: true}\n")); err == nil {
		t.Fatal("unknown target accepted")
	}
}

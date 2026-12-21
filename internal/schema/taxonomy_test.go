package schema

import "testing"

func TestLoad_HierarchicalTaxonomyNeedsAParentToItself(t *testing.T) {
	ok := "collections:\n  topics:\n    taxonomy: true\n    hierarchical: true\n    fields:\n      name: {type: text}\n      parent: {type: relation, to: topics}\n"
	if _, err := Load([]byte(ok)); err != nil {
		t.Fatalf("valid hierarchical taxonomy = %v", err)
	}
	bad := map[string]string{
		"hierarchical without taxonomy": "collections:\n  topics:\n    hierarchical: true\n    fields:\n      parent: {type: relation, to: topics}\n",
		"no parent field":               "collections:\n  topics:\n    taxonomy: true\n    hierarchical: true\n    fields:\n      name: {type: text}\n",
		"parent to elsewhere":           "collections:\n  topics:\n    taxonomy: true\n    hierarchical: true\n    fields:\n      parent: {type: relation, to: other}\n  other:\n    fields:\n      n: {type: text}\n",
		"parent multiple":               "collections:\n  topics:\n    taxonomy: true\n    hierarchical: true\n    fields:\n      parent: {type: relation, to: topics, multiple: true}\n",
	}
	for name, src := range bad {
		if _, err := Load([]byte(src)); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}

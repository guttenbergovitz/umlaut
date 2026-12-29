package schema

import "testing"

func TestLoad_HierarchicalTaxonomyAddsItsParent(t *testing.T) {
	m, err := Load([]byte("collections:\n  topics:\n    taxonomy: true\n    hierarchical: true\n    fields:\n      name: {type: text}\n"))
	if err != nil {
		t.Fatal(err)
	}
	c := m.Collections["topics"]
	if p := c.Fields["parent"]; p.Type != Relation || p.Target() != "topics" || p.Multiple {
		t.Fatalf("parent = %+v", p)
	}
	if names := c.FieldNames(); len(names) != 2 || names[1] != "parent" {
		t.Fatalf("field order = %v", names)
	}
}

func TestLoad_HierarchicalTaxonomyParentMustPointToItself(t *testing.T) {
	ok := "collections:\n  topics:\n    taxonomy: true\n    hierarchical: true\n    fields:\n      name: {type: text}\n      parent: {type: relation, to: topics}\n"
	if _, err := Load([]byte(ok)); err != nil {
		t.Fatalf("valid hierarchical taxonomy = %v", err)
	}
	bad := map[string]string{
		"hierarchical without taxonomy": "collections:\n  topics:\n    hierarchical: true\n    fields:\n      parent: {type: relation, to: topics}\n",
		"parent to elsewhere":           "collections:\n  topics:\n    taxonomy: true\n    hierarchical: true\n    fields:\n      parent: {type: relation, to: other}\n  other:\n    fields:\n      n: {type: text}\n",
		"parent multiple":               "collections:\n  topics:\n    taxonomy: true\n    hierarchical: true\n    fields:\n      parent: {type: relation, to: topics, multiple: true}\n",
	}
	for name, src := range bad {
		if _, err := Load([]byte(src)); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}

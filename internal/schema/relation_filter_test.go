package schema

import (
	"strings"
	"testing"
)

const filterModel = `
collections:
  authors:
    fields:
      name: {type: text, required: true}
      active: {type: boolean}
      tier: {type: number}
      role: {type: select, options: [writer, editor]}
      body: {type: textarea}
  articles:
    fields:
      title: {type: text}
      author:
        type: relation
        to: authors
        filter: %s
`

func loadFilter(t *testing.T, filter string) (*Model, error) {
	t.Helper()
	return Load([]byte(strings.Replace(filterModel, "%s", filter, 1)))
}

func TestRelationFilter_AcceptsEqualityOnTargetFields(t *testing.T) {
	m, err := loadFilter(t, "{active: true, tier: 2, role: writer}")
	if err != nil {
		t.Fatalf("valid filter refused: %v", err)
	}
	f := m.Collections["articles"].Fields["author"]
	if f.Filter["tier"] != float64(2) {
		t.Errorf("tier = %#v, want float64 2 so it compares with stored numbers", f.Filter["tier"])
	}
}

func TestRelationFilter_RefusesWhatCannotBeFiltered(t *testing.T) {
	cases := map[string]string{
		"unknown field":      "{nickname: x}",
		"wrong value type":   "{active: yes}",
		"unknown option":     "{role: admin}",
		"non-numeric number": "{tier: lots}",
	}
	for name, filter := range cases {
		if _, err := loadFilter(t, filter); err == nil {
			t.Errorf("%s: %s was accepted", name, filter)
		}
	}
}

func TestRelationFilter_OnlyRelationsCanFilter(t *testing.T) {
	bad := `
collections:
  authors:
    fields:
      name: {type: text, filter: {x: y}}
`
	if _, err := Load([]byte(bad)); err == nil {
		t.Error("a filter on a text field was accepted")
	}
}

func TestMatchesFilter(t *testing.T) {
	data := map[string]any{"active": true, "tier": float64(2), "role": "writer"}
	if !MatchesFilter(data, map[string]any{"active": true, "tier": float64(2)}) {
		t.Error("matching record was refused")
	}
	if MatchesFilter(data, map[string]any{"active": false}) {
		t.Error("record with a different value matched")
	}
	if MatchesFilter(map[string]any{}, map[string]any{"active": true}) {
		t.Error("record without the field matched")
	}
}

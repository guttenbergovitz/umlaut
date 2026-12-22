package schema

import (
	"encoding/json"
	"testing"
)

const jsonSchemaModel = `collections:
  authors:
    fields:
      name: {type: text, required: true}
  articles:
    fields:
      title: {type: text, required: true, max_length: 160}
      summary: {type: textarea}
      rank: {type: number}
      featured: {type: boolean}
      status: {type: select, options: [draft, live]}
      published_on: {type: date}
      updated_at: {type: datetime}
      slug: {type: slug}
      author: {type: relation, to: authors}
      related: {type: relation, to: articles, multiple: true}
      tags:
        type: text
        repeatable: true
        max_items: 3
      seo:
        type: group
        repeatable: true
        fields:
          description: {type: textarea, required: true}
          noindex: {type: boolean}
      body:
        type: blocks
        repeatable: true
        max_items: 5
        blocks:
          text:
            fields:
              copy: {type: textarea, required: true}
          image:
            fields:
              src: {type: text, required: true}
              caption: {type: text}
      internal_note: {type: textarea}
`

// jsonSchemaOf returns the JSON Schema of one collection as plain JSON values, the form a client
// receives, so tests compare the same shape the API serves.
func jsonSchemaOf(t *testing.T, hidden ...string) map[string]any {
	t.Helper()
	m, err := Load([]byte(jsonSchemaModel))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(JSONSchema(m.Collections["articles"], hidden))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func prop(t *testing.T, s map[string]any, name string) map[string]any {
	t.Helper()
	p, ok := s["properties"].(map[string]any)[name].(map[string]any)
	if !ok {
		t.Fatalf("property %s missing from schema", name)
	}
	return p
}

func TestJSONSchema_DeclaresDraft202012AndClosesTheObject(t *testing.T) {
	s := jsonSchemaOf(t)
	if got := s["$schema"]; got != "https://json-schema.org/draft/2020-12/schema" {
		t.Errorf("$schema = %v, want draft 2020-12", got)
	}
	if got := s["type"]; got != "object" {
		t.Errorf("type = %v, want object", got)
	}
	if got := s["additionalProperties"]; got != false {
		t.Errorf("additionalProperties = %v, want false: unknown fields are refused", got)
	}
}

func TestJSONSchema_ScalarFieldsMapToJSONTypes(t *testing.T) {
	s := jsonSchemaOf(t)
	cases := []struct {
		field string
		want  map[string]any
	}{
		{"title", map[string]any{"type": "string", "maxLength": float64(160)}},
		{"summary", map[string]any{"type": "string"}},
		{"rank", map[string]any{"type": "number"}},
		{"featured", map[string]any{"type": "boolean"}},
		{"status", map[string]any{"type": "string", "enum": []any{"draft", "live"}}},
		{"published_on", map[string]any{"type": "string", "format": "date"}},
		{"updated_at", map[string]any{"type": "string", "format": "date-time"}},
		{"slug", map[string]any{"type": "string"}},
	}
	for _, c := range cases {
		if got := prop(t, s, c.field); !sameJSON(got, c.want) {
			t.Errorf("%s = %v, want %v", c.field, got, c.want)
		}
	}
}

func sameJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func TestJSONSchema_RequiredFieldsAreListed(t *testing.T) {
	s := jsonSchemaOf(t)
	if !sameJSON(s["required"], []any{"title"}) {
		t.Errorf("required = %v, want exactly [title] (the only required top-level field in the model)", s["required"])
	}
}

func TestJSONSchema_RelationIsAnIDAndMultipleIsAUniqueList(t *testing.T) {
	s := jsonSchemaOf(t)
	one := prop(t, s, "author")
	if one["type"] != "string" {
		t.Errorf("single relation type = %v, want string (the record ID)", one["type"])
	}
	many := prop(t, s, "related")
	if many["type"] != "array" || many["uniqueItems"] != true {
		t.Errorf("multiple relation = %v, want a unique array", many)
	}
	if items, _ := many["items"].(map[string]any); items["type"] != "string" {
		t.Errorf("multiple relation items = %v, want string IDs", items)
	}
}

func TestJSONSchema_RepeatableScalarIsAnArrayWithMaxItems(t *testing.T) {
	tags := prop(t, jsonSchemaOf(t), "tags")
	if tags["type"] != "array" || tags["maxItems"] != float64(3) {
		t.Errorf("tags = %v, want array with maxItems 3", tags)
	}
	if items, _ := tags["items"].(map[string]any); items["type"] != "string" {
		t.Errorf("tags items = %v, want string", items)
	}
}

func TestJSONSchema_GroupIsAListOfClosedObjects(t *testing.T) {
	seo := prop(t, jsonSchemaOf(t), "seo")
	item, _ := seo["items"].(map[string]any)
	if seo["type"] != "array" || item["type"] != "object" || item["additionalProperties"] != false {
		t.Fatalf("group = %v, want an array of closed objects", seo)
	}
	if req, _ := item["required"].([]any); len(req) != 1 || req[0] != "description" {
		t.Errorf("group required = %v, want description", req)
	}
	if _, ok := item["properties"].(map[string]any)["noindex"]; !ok {
		t.Error("group lost its nested field noindex")
	}
}

func TestJSONSchema_BlocksAreTypedAlternativesWithMaxItems(t *testing.T) {
	body := prop(t, jsonSchemaOf(t), "body")
	if body["type"] != "array" || body["maxItems"] != float64(5) {
		t.Fatalf("blocks = %v, want array with maxItems 5", body)
	}
	items, _ := body["items"].(map[string]any)
	alts, _ := items["oneOf"].([]any)
	if len(alts) != 2 {
		t.Fatalf("blocks items = %v, want one alternative per block type", items)
	}
	seen := map[string]bool{}
	for _, a := range alts {
		alt := a.(map[string]any)
		typ := alt["properties"].(map[string]any)["type"].(map[string]any)["const"].(string)
		seen[typ] = true
		if req, _ := alt["required"].([]any); !containsAny(req, "type") {
			t.Errorf("alternative %s does not require its type", typ)
		}
	}
	if !seen["text"] || !seen["image"] {
		t.Errorf("alternatives = %v, want text and image", seen)
	}
}

func containsAny(list []any, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func TestJSONSchema_HiddenFieldsAreOmitted(t *testing.T) {
	s := jsonSchemaOf(t, "internal_note")
	if _, ok := s["properties"].(map[string]any)["internal_note"]; ok {
		t.Error("a field hidden from the caller appears in the schema")
	}
	if _, ok := s["properties"].(map[string]any)["title"]; !ok {
		t.Error("a visible field was dropped with the hidden one")
	}
}

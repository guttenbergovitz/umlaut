package schema_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestNewFieldTypes(t *testing.T) {
	m, err := schema.Load([]byte(`collections:
  a:
    label: mail
    fields:
      count: {type: integer}
      mail: {type: email, max_length: 40}
      link: {type: url}
      tags: {type: select, multiple: true, required: true, options: [x, y]}
    access_patterns:
      - {name: by_count, sort: count}
`))
	if err != nil {
		t.Fatal(err)
	}
	ok := map[string]any{"count": float64(3), "mail": "a@example.org", "link": "https://example.org/p?q=1", "tags": []any{"x", "y"}}
	c := m.Collections["a"]
	if errs := c.Validate(ok); len(errs) != 0 {
		t.Fatalf("valid record refused: %v", errs)
	}
	for field, values := range map[string][]any{
		"count": {1.5, "3", 1e300},
		"mail":  {"nobody", "Ada <a@example.org>", "a@example.org, b@example.org", strings.Repeat("a", 40) + "@example.org"},
		"link":  {"javascript:alert(1)", "data:text/html,x", "/relative", "example.org", "https://"},
		"tags":  {"x", []any{"z"}, []any{"x", "x"}, []any{}, []any{1.0}},
	} {
		for _, v := range values {
			rec := map[string]any{}
			for k, val := range ok {
				rec[k] = val
			}
			rec[field] = v
			if errs := c.Validate(rec); len(errs) != 1 || errs[0].Field != field {
				t.Errorf("%s = %#v: errors %v", field, v, errs)
			}
		}
	}
	out, err := json.Marshal(schema.JSONSchema(c, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"type":"integer"`, `"format":"email"`, `"format":"uri"`, `"uniqueItems":true`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("JSON schema lacks %s: %s", want, out)
		}
	}
	for _, bad := range []string{
		"tags: {type: text, multiple: true}",
		"tags: {type: select, multiple: true, options: [x]}\n    access_patterns:\n      - {name: p, equal: [tags]}",
	} {
		if _, err := schema.Load([]byte("collections:\n  a:\n    fields:\n      " + bad + "\n")); err == nil {
			t.Errorf("loaded: %s", bad)
		}
	}
}

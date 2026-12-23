package schema_test

import (
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// loadWith loads a model whose articles collection has the given access pattern and list block.
func loadWith(t *testing.T, extra string) (*schema.Model, error) {
	t.Helper()
	return schema.Load([]byte(`collections:
  articles:
    fields:
      title: {type: text}
      category: {type: relation, to: categories}
      published_at: {type: datetime}
      body: {type: textarea}
` + extra + `  categories:
    fields:
      name: {type: text}
`))
}

func TestAccessPatterns_ValidDeclarationLoads(t *testing.T) {
	m, err := loadWith(t, `    access_patterns:
      - name: latest
        sort: published_at
        direction: desc
      - name: by_title
        equal: [title]
    list:
      page_size: 10
      max_page_size: 50
      show: [title, published_at]
`)
	if err != nil {
		t.Fatalf("valid patterns refused: %v", err)
	}
	c := m.Collections["articles"]
	if p, ok := c.Pattern("latest"); !ok || p.Sort != "published_at" {
		t.Fatalf("declared pattern not found: %+v %v", p, ok)
	}
	if p, ok := c.Pattern(schema.ImplicitPattern); !ok || p.Name != "all" {
		t.Fatal("implicit pattern missing")
	}
	if _, ok := c.Pattern("nope"); ok {
		t.Fatal("undeclared pattern found")
	}
}

func TestAccessPatterns_RefusesBadDeclarations(t *testing.T) {
	cases := map[string]string{
		"unknown equal field":  "    access_patterns:\n      - {name: a, equal: [nothere]}\n",
		"textarea equal":       "    access_patterns:\n      - {name: a, equal: [body]}\n",
		"relation sort":        "    access_patterns:\n      - {name: a, sort: category}\n",
		"implicit name":        "    access_patterns:\n      - {name: all, equal: [title]}\n",
		"empty pattern":        "    access_patterns:\n      - {name: a}\n",
		"bad direction":        "    access_patterns:\n      - {name: a, sort: title, direction: up}\n",
		"bad name":             "    access_patterns:\n      - {name: Latest, sort: title}\n",
		"duplicate name":       "    access_patterns:\n      - {name: a, sort: title}\n      - {name: a, equal: [title]}\n",
		"too many patterns":    "    access_patterns:\n      - {name: a, sort: title}\n      - {name: b, sort: title}\n      - {name: c, sort: title}\n      - {name: d, sort: title}\n",
		"page size over max":   "    list:\n      page_size: 60\n      max_page_size: 50\n",
		"max over the ceiling": "    list:\n      max_page_size: 500\n",
		"show unknown field":   "    list:\n      show: [nothere]\n",
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := loadWith(t, extra); err == nil {
				t.Fatalf("%s accepted", name)
			}
		})
	}
}

func TestAccessPatterns_SingletonCannotDeclareAny(t *testing.T) {
	_, err := schema.Load([]byte(`collections:
  home:
    singleton: true
    fields:
      title: {type: text}
    access_patterns:
      - {name: a, sort: title}
`))
	if err == nil || !strings.Contains(err.Error(), "singleton") {
		t.Fatalf("singleton with a pattern = %v, want refusal", err)
	}
}

func TestEffectiveList_AppliesDefaults(t *testing.T) {
	m, err := loadWith(t, "")
	if err != nil {
		t.Fatal(err)
	}
	l := m.Collections["articles"].EffectiveList()
	if l.PageSize != schema.DefaultPageSize || l.MaxPageSize != schema.MaxPageSize {
		t.Fatalf("defaults = %+v, want %d and %d", l, schema.DefaultPageSize, schema.MaxPageSize)
	}
}

// The example in the content model guide must load as written.
func TestAccessPatterns_GuideExampleLoads(t *testing.T) {
	_, err := schema.Load([]byte(`collections:
  articles:
    fields:
      status: {type: select, options: [draft, live]}
      published_at: {type: datetime}
    access_patterns:
      - {name: by_status, equal: [status]}
      - {name: latest, sort: published_at, direction: desc}
    list:
      page_size: 20
      max_page_size: 100
      show: [status, published_at]
`))
	if err != nil {
		t.Fatalf("guide example refused: %v", err)
	}
}

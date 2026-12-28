package snapshot

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func contractSchemas(t *testing.T) map[string]*jsonschema.Schema {
	t.Helper()
	c := jsonschema.NewCompiler()
	names := []string{"manifest.schema.json", "index.schema.json", "record.schema.json"}
	docs := map[string]string{}
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join("..", "..", "contracts", "snapshot", name))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("parse schema %s: %v", name, err)
		}
		resURL := "https://umlaut.dev/contracts/snapshot/" + name
		if err := c.AddResource(resURL, doc); err != nil {
			t.Fatalf("add resource %s: %v", name, err)
		}
		docs[name] = resURL
	}
	out := map[string]*jsonschema.Schema{}
	for name, url := range docs {
		sch, err := c.Compile(url)
		if err != nil {
			t.Fatalf("compile schema %s: %v", name, err)
		}
		out[name] = sch
	}
	return out
}

func decodeAny(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode JSON: %v\n%s", err, raw)
	}
	return v
}

func TestContract_GoldenExamplesValidateAndMatchPublisher(t *testing.T) {
	schs := contractSchemas(t)
	pairs := []struct{ example, schema string }{
		{"manifest.example.json", "manifest.schema.json"},
		{"index.example.json", "index.schema.json"},
		{"record.example.json", "record.schema.json"},
		{"locale-record.example.json", "record.schema.json"},
	}
	for _, p := range pairs {
		raw, err := os.ReadFile(filepath.Join("..", "..", "contracts", "snapshot", p.example))
		if err != nil {
			t.Fatal(err)
		}
		if err := schs[p.schema].Validate(decodeAny(t, raw)); err != nil {
			t.Fatalf("golden %s fails %s: %v", p.example, p.schema, err)
		}
	}

	model, err := schema.Load([]byte(`
locales: {default: en, supported: [en, pl]}
collections:
  pages:
    label: title
    localisation: {mode: fields, public_fallback: none}
    fields:
      title: {type: text, localized: true}
      body: {type: richtext, localized: true}
      cover: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}
	goldenRecord := readJSONFile(t, filepath.Join("..", "..", "contracts", "snapshot", "record.example.json"))
	goldenLocale := readJSONFile(t, filepath.Join("..", "..", "contracts", "snapshot", "locale-record.example.json"))

	enData := goldenRecord["data"].(map[string]any)
	plData := goldenLocale["data"].(map[string]any)
	plOverlay := map[string]any{"title": plData["title"], "body": plData["body"]}

	rid := goldenRecord["id"].(string)
	rec := content.Record{
		ID:        rid,
		Type:      "pages",
		Published: true,
		Data:      enData,
		Translations: map[string]map[string]any{
			"pl": plOverlay,
		},
	}
	dir := t.TempDir()
	pub := New(DirSink{Dir: dir}, WithModel(model))
	pub.now = func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }
	if err := pub.Sync(context.Background(), "pages", []content.Record{rec}); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	actual := map[string][]byte{
		"manifest.example.json":      readFile(t, filepath.Join(dir, "manifest.json")),
		"index.example.json":         readFile(t, filepath.Join(dir, "pages", "index.json")),
		"record.example.json":        readFile(t, filepath.Join(dir, "pages", rid+".json")),
		"locale-record.example.json": readFile(t, filepath.Join(dir, "pages", "pl", rid+".json")),
	}
	schemaFor := map[string]string{
		"manifest.example.json":      "manifest.schema.json",
		"index.example.json":         "index.schema.json",
		"record.example.json":        "record.schema.json",
		"locale-record.example.json": "record.schema.json",
	}

	if os.Getenv("UMLAUT_UPDATE_SNAPSHOT_GOLDEN") == "1" {
		for name, body := range actual {
			v := decodeAny(t, body)
			pretty, err := json.MarshalIndent(v, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			pretty = append(pretty, '\n')
			if err := os.WriteFile(filepath.Join("..", "..", "contracts", "snapshot", name), pretty, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}

	for name, body := range actual {
		if err := schs[schemaFor[name]].Validate(decodeAny(t, body)); err != nil {
			t.Errorf("publisher output for %s fails schema %s: %v", name, schemaFor[name], err)
			continue
		}
		want := readFile(t, filepath.Join("..", "..", "contracts", "snapshot", name))
		if !reflect.DeepEqual(decodeAny(t, want), decodeAny(t, body)) {
			t.Errorf("publisher output for %s differs from contract golden.\ngot:  %s\nwant: %s\n(Regenerate goldens only for an accepted contract change with UMLAUT_UPDATE_SNAPSHOT_GOLDEN=1)", name, body, want)
		}
	}
}

func TestSnapshot_HTMLMapCoversFieldPathsAndOmitsWhenNoRichText(t *testing.T) {
	model, err := schema.Load([]byte(`
collections:
  pages:
    fields:
      title: {type: text}
      body: {type: richtext}
      teaser:
        type: group
        fields:
          note: {type: richtext}
      items:
        type: group
        repeatable: true
        fields:
          txt: {type: richtext}
      sections:
        type: blocks
        repeatable: true
        blocks:
          story:
            fields:
              body: {type: richtext}
`))
	if err != nil {
		t.Fatal(err)
	}
	doc := func(s string) map[string]any {
		return map[string]any{"type": "doc", "content": []any{map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": s}}}}}
	}
	withRich := content.Record{
		ID: "r1", Type: "pages", Published: true,
		Data: map[string]any{
			"title":    "T",
			"body":     doc("Top"),
			"teaser":   map[string]any{"note": doc("Teaser")},
			"items":    []any{map[string]any{"txt": doc("Item zero")}, map[string]any{"txt": doc("Item one")}},
			"sections": []any{map[string]any{"type": "story", "body": doc("Block zero")}},
		},
	}
	plain := content.Record{ID: "r2", Type: "pages", Published: true, Data: map[string]any{"title": "Only text"}}

	dir := t.TempDir()
	pub := New(DirSink{Dir: dir}, WithModel(model))
	if err := pub.Sync(context.Background(), "pages", []content.Record{withRich, plain}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	got := readJSONFile(t, filepath.Join(dir, "pages", "r1.json"))
	htmlMap, ok := got["html"].(map[string]any)
	if !ok {
		t.Fatalf("snapshot record has no html map: %s", readFile(t, filepath.Join(dir, "pages", "r1.json")))
	}
	wantKeys := map[string]string{
		"body":            "<p>Top</p>",
		"teaser.note":     "<p>Teaser</p>",
		"items.0.txt":     "<p>Item zero</p>",
		"items.1.txt":     "<p>Item one</p>",
		"sections.0.body": "<p>Block zero</p>",
	}
	if !reflect.DeepEqual(htmlMap, wantKeysAsAny(wantKeys)) {
		t.Errorf("html map = %v, want %v", htmlMap, wantKeys)
	}
	gotData := got["data"].(map[string]any)
	if !reflect.DeepEqual(gotData, withRich.Data) {
		t.Errorf("data changed by adding html map: %v", gotData)
	}

	plainJSON := readJSONFile(t, filepath.Join(dir, "pages", "r2.json"))
	if _, exists := plainJSON["html"]; exists {
		t.Errorf("record without rich-text values should omit html, got %v", plainJSON)
	}
}

func wantKeysAsAny(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(readFile(t, path), &m); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return m
}

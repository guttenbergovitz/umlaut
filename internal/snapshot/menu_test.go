package snapshot

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// A menu reaches the public copy as stored: record IDs, no titles or addresses (ADR 0077).
func TestContract_MenuExample(t *testing.T) {
	model, err := schema.Load([]byte(`
locales: {default: en, supported: [en, pl]}
collections:
  pages: {fields: {title: {type: text}}}
  main_menu: {singleton: true, fields: {items: {type: menu, to: [pages]}}}
`))
	if err != nil {
		t.Fatal(err)
	}
	coll := model.Collections["main_menu"]
	data := map[string]any{"items": []any{
		map[string]any{
			"label":  map[string]any{"en": "Offer", "pl": "Oferta"},
			"record": map[string]any{"type": "pages", "id": "01a1b2c3d4e5f60718293a4b5c6d7e8f"},
			"children": []any{
				map[string]any{"label": "Contact", "url": "/contact"},
				map[string]any{"record": map[string]any{"type": "pages", "id": "02b2c3d4e5f60718293a4b5c6d7e8f90"}},
			},
		},
		map[string]any{"label": "Company"},
	}}
	if errs := coll.Validate(data); len(errs) > 0 {
		t.Fatal(errs)
	}

	// The JSON Schema given to API clients accepts the same menu and refuses a fourth level.
	raw, err := json.Marshal(schema.JSONSchema(coll, nil))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err = c.AddResource("menu.json", doc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("menu.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = sch.Validate(data); err != nil {
		t.Errorf("the JSON Schema refuses the menu: %v", err)
	}
	deep := map[string]any{"label": "4"}
	for _, label := range []string{"3", "2", "1"} {
		deep = map[string]any{"label": label, "children": []any{deep}}
	}
	for name, item := range map[string]any{
		"fourth level": deep,
		"two links":    map[string]any{"label": "x", "url": "/x", "record": map[string]any{"type": "pages", "id": "1"}},
		"no label":     map[string]any{"url": "/x"},
	} {
		if sch.Validate(map[string]any{"items": []any{item}}) == nil {
			t.Errorf("the JSON Schema accepts %s", name)
		}
	}

	dir := t.TempDir()
	rec := content.Record{ID: "03c3d4e5f60718293a4b5c6d7e8f90a1", Type: "main_menu", Published: true, Data: data, Live: data}
	if err = New(DirSink{Dir: dir}, WithModel(model)).Sync(context.Background(), "main_menu", []content.Record{rec}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = json.Indent(&out, readFile(t, filepath.Join(dir, "main_menu", rec.ID+".json")), "", "  "); err != nil {
		t.Fatal(err)
	}
	out.WriteByte('\n')
	golden := filepath.Join("..", "..", "contracts", "snapshot", "menu.example.json")
	if os.Getenv("UMLAUT_UPDATE_SNAPSHOT_GOLDEN") == "1" {
		if err = os.WriteFile(golden, out.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if want := readFile(t, golden); !bytes.Equal(out.Bytes(), want) {
		t.Errorf("published menu =\n%s\nwant\n%s", out.Bytes(), want)
	}
	if err = contractSchemas(t)["record.schema.json"].Validate(decodeAny(t, out.Bytes())); err != nil {
		t.Error(err)
	}
}

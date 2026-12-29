package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/richtext"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func markedBlock(t *testing.T, doc, marker, lang string) string {
	t.Helper()
	startTag := "<!-- example: " + marker + " -->\n```" + lang + "\n"
	i := strings.Index(doc, startTag)
	if i < 0 {
		t.Fatalf("example block %q not found in guide", marker)
	}
	rest := doc[i+len(startTag):]
	end := strings.Index(rest, "\n```")
	if end < 0 {
		t.Fatalf("example block %q not closed", marker)
	}
	return rest[:end]
}

func TestSiteGuideJSONExamples_PassRealValidators(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "site", "content", "developer-guide", "building-a-site.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)

	modelYAML := markedBlock(t, doc, "model", "yaml")
	model, err := schema.Load([]byte(modelYAML))
	if err != nil {
		t.Fatalf("guide YAML model fails schema.Load: %v", err)
	}

	recJSON := markedBlock(t, doc, "snapshot-record", "json")
	var rec map[string]any
	if err = json.Unmarshal([]byte(recJSON), &rec); err != nil {
		t.Fatalf("guide snapshot example is not valid JSON: %v", err)
	}
	if rec["type"] != "pages" {
		t.Fatalf("expected type pages, got %v", rec["type"])
	}
	data, ok := rec["data"].(map[string]any)
	if !ok {
		t.Fatal("snapshot example data is not an object")
	}
	coll := model.Collections["pages"]
	for k := range data {
		if _, exists := coll.Fields[k]; !exists {
			t.Errorf("guide snapshot data names unknown field %q", k)
		}
	}
	if problems := coll.Validate(data); len(problems) > 0 {
		t.Fatalf("guide snapshot data fails field validation: %+v", problems)
	}

	htmlOut, err := richtext.RenderHTML(data["body"])
	if err != nil {
		t.Fatalf("guide rich-text example fails richtext validation: %v", err)
	}
	for _, want := range []string{"<h2>", "<strong>reviewed</strong>", "<table", "rich-embed"} {
		if !strings.Contains(htmlOut, want) {
			t.Errorf("RenderHTML output missing %s: %s", want, htmlOut)
		}
	}
}

// The guide's menu function runs against the menu the contract gives as its example.
func TestSiteGuideMenuExample_RunsOnTheContractExample(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "site", "content", "developer-guide", "building-a-site.md"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = os.WriteFile(filepath.Join(dir, "menu.mjs"), []byte(markedBlock(t, string(raw), "menu-js", "js")), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `import { readFileSync } from "node:fs";
import { menuLinks } from "./menu.mjs";
const { items } = JSON.parse(readFileSync(process.argv[2])).data;
const offer = items[0].record.id, below = items[0].children[1].record.id;
const run = (locale, published) => JSON.stringify(menuLinks(items, { locale, defaultLocale: "en",
  find: (type, id) => published[id] && { id, type, data: published[id] }, href: (r) => "/" + r.data.slug }));
console.log(run("pl", { [offer]: { title: "x", slug: "offer" }, [below]: { title: "Team", slug: "team" } }));
console.log(run("en", {}));
console.log(run("en", {}) === JSON.stringify(menuLinks(items, { locale: "de", defaultLocale: "en", find: () => undefined })));
`
	if err = os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), node, filepath.Join(dir, "run.mjs"), filepath.Join(root, "contracts", "snapshot", "menu.example.json")).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	want := `[{"label":"Oferta","href":"/offer","children":[{"label":"Contact","href":"/contact","children":[]},{"label":"Team","href":"/team","children":[]}]},{"label":"Company","children":[]}]
[{"label":"Offer","children":[{"label":"Contact","href":"/contact","children":[]}]},{"label":"Company","children":[]}]
true
`
	if string(out) != want {
		t.Errorf("links =\n%s\nwant\n%s", out, want)
	}
}

// The guide's function for shared content fills in a public record and leaves out a block without one.
func TestSiteGuideSharedExample_FillsInPublicRecords(t *testing.T) {
	root := repoRoot(t)
	guide := func(name string) string {
		raw, err := os.ReadFile(filepath.Join(root, "site", "content", "developer-guide", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	model, err := schema.Load([]byte(markedBlock(t, guide("content-model.md"), "shared-model", "yaml")))
	if err != nil {
		t.Fatalf("guide model: %v", err)
	}
	sections := []any{
		map[string]any{"type": "cta", "title": "Own"},
		map[string]any{"type": "shared_cta", "item": "a"},
		map[string]any{"type": "shared_cta", "item": "b"},
	}
	if problems := model.Collections["pages"].Validate(map[string]any{"title": "Home", "sections": sections}); len(problems) > 0 {
		t.Fatalf("guide model refuses the page: %+v", problems)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	script := markedBlock(t, guide("building-a-site.md"), "shared-js", "js") + `
const find = (type, id) => ({ "ctas/a": { id, data: { title: "Shared" } } })[type + "/" + id];
console.log(JSON.stringify(withShared(JSON.parse(process.argv[2]), { shared_cta: { item: "ctas" } }, find)));
console.log(JSON.stringify(withShared(undefined, {}, find)));
`
	if err = os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := json.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), node, filepath.Join(dir, "run.mjs"), string(in)).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	want := `[{"title":"Own","type":"cta"},{"item":{"id":"a","data":{"title":"Shared"}},"type":"shared_cta"}]
[]
`
	if string(out) != want {
		t.Errorf("sections =\n%s\nwant\n%s", out, want)
	}
}

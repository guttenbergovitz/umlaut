package main

import (
	"encoding/json"
	"os"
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

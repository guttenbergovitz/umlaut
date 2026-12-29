package webhook_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

func TestLoad_ExampleFileMatchesJSONSchemaAndLoads(t *testing.T) {
	schRaw, err := os.ReadFile("../../contracts/webhooks.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	schDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schRaw))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err = c.AddResource("https://umlaut.dev/contracts/webhooks.schema.json", schDoc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("https://umlaut.dev/contracts/webhooks.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	example, err := os.ReadFile(filepath.Join("..", "..", "contracts", "webhooks.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var asMap map[string]any
	if err = yaml.Unmarshal(example, &asMap); err != nil {
		t.Fatal(err)
	}
	asJSON, err := json.Marshal(asMap)
	if err != nil {
		t.Fatal(err)
	}
	val, err := jsonschema.UnmarshalJSON(bytes.NewReader(asJSON))
	if err != nil {
		t.Fatal(err)
	}
	if err = sch.Validate(val); err != nil {
		t.Fatalf("example violates webhooks.schema.json: %v", err)
	}
	set, err := webhook.Load(example, func(string) string { return "from-env-secret" })
	if err != nil {
		t.Fatalf("Load example: %v", err)
	}
	pub := content.PublicChange{Event: content.ChangePublished, Type: "pages", ID: "1"}
	targets := set.TargetsFor(pub)
	if len(targets) != 2 {
		t.Fatalf("TargetsFor(pages published) = %+v, want both webhooks", targets)
	}
	gotNames := map[string]bool{}
	for _, t := range targets {
		gotNames[t.Name] = true
	}
	if !gotNames["astro-rebuild"] {
		t.Fatalf("astro-rebuild missing: %+v", targets)
	}
	// authors matches only the unfiltered local-cache-purge; astro-rebuild's types filter excludes it.
	authors := set.TargetsFor(content.PublicChange{Event: content.ChangePublished, Type: "authors", ID: "1"})
	if len(authors) != 1 || authors[0].Name != "local-cache-purge" {
		t.Fatalf("types filter ignored: %+v", authors)
	}
	// secret_env was resolved from the provided getenv.
	t0, ok := set.Get("astro-rebuild")
	if !ok || t0.Secret != "from-env-secret" {
		t.Fatalf("secret_env not resolved: %+v", t0)
	}
}

func TestLoad_RejectsUnsafeOrMalformedEntries(t *testing.T) {
	cases := map[string]string{
		"no secret":         `{"webhooks":[{"name":"a","url":"https://example.com/h"}]}`,
		"both secrets":      `{"webhooks":[{"name":"a","url":"https://example.com/h","secret":"s","secret_env":"ENV"}]}`,
		"empty secret_env":  `{"webhooks":[{"name":"a","url":"https://example.com/h","secret_env":"MISSING_ENV"}]}`,
		"http non loopback": `{"webhooks":[{"name":"a","url":"http://example.com/h","secret":"s"}]}`,
		"duplicate names":   `{"webhooks":[{"name":"a","url":"https://a.example.com","secret":"s"},{"name":"a","url":"https://b.example.com","secret":"s"}]}`,
		"bad event":         `{"webhooks":[{"name":"a","url":"https://a.example.com","secret":"s","events":["record.updated"]}]}`,
		"unknown field":     `{"webhooks":[{"name":"a","url":"https://a.example.com","secret":"s","replay":true}]}`,
		"userinfo in url":   `{"webhooks":[{"name":"a","url":"https://user:pass@a.example.com","secret":"s"}]}`,
	}
	for name, doc := range cases {
		if _, err := webhook.Load([]byte(doc), func(string) string { return "" }); err == nil {
			t.Errorf("%s: Load succeeded, want error", name)
		}
	}
	// Loopback http is allowed for development.
	ok, err := webhook.Load([]byte(`{"webhooks":[{"name":"dev","url":"http://localhost:8080/hook","secret":"s"}]}`), nil)
	if err != nil {
		t.Fatalf("loopback http refused: %v", err)
	}
	if len(ok.TargetsFor(content.PublicChange{Event: content.ChangeRemoved, Type: "anything"})) != 1 {
		t.Fatal("default filters should match all events and types")
	}
}

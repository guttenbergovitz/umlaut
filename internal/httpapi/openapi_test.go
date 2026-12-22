package httpapi

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// servedRoutes is every route the handler registers, read from the same table the router uses,
// so the contract check cannot drift from the router (ADR 0002).
func servedRoutes() []struct{ method, path string } {
	h := &handler{}
	var out []struct{ method, path string }
	for _, r := range h.routes() {
		method, path, _ := strings.Cut(r.Pattern, " ")
		out = append(out, struct{ method, path string }{strings.ToLower(method), path})
	}
	return out
}

func TestOpenAPIContract_DocumentsEveryServedRoute(t *testing.T) {
	raw, err := os.ReadFile("../../contracts/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		OpenAPI string                          `yaml:"openapi"`
		Paths   map[string]map[string]yaml.Node `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("openapi.yaml does not parse: %v", err)
	}
	if doc.OpenAPI == "" {
		t.Fatal("openapi.yaml has no openapi version field")
	}
	for _, r := range servedRoutes() {
		ops, ok := doc.Paths[r.path]
		if !ok {
			t.Errorf("path %s is served but not documented", r.path)
			continue
		}
		op, ok := ops[r.method]
		if !ok {
			t.Errorf("%s %s is served but not documented", r.method, r.path)
			continue
		}
		var body struct {
			Responses map[string]yaml.Node `yaml:"responses"`
		}
		if err := op.Decode(&body); err != nil || len(body.Responses) == 0 {
			t.Errorf("%s %s documents no responses", r.method, r.path)
		}
	}
}

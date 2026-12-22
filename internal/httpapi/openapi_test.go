package httpapi

import (
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

// The routes the handler serves. The test fails when one is missing from the
// OpenAPI contract, so the contract cannot fall behind the code (ADR 0002).
var servedRoutes = []struct{ method, path string }{
	{"get", "/api/v1/{type}"},
	{"post", "/api/v1/{type}"},
	{"get", "/api/v1/{type}/{id}"},
	{"put", "/api/v1/{type}/{id}"},
	{"post", "/api/v1/{type}/{id}/publish"},
	{"post", "/api/v1/{type}/{id}/unpublish"},
	{"post", "/api/v1/{type}/{id}/discard"},
	{"get", "/api/v1/{type}/{id}/revisions"},
	{"post", "/api/v1/{type}/{id}/revisions/{seq}/restore"},
	{"post", "/api/v1/auth/token"},
	{"post", "/api/v1/admin/session"},
	{"get", "/api/v1/admin/session"},
	{"delete", "/api/v1/admin/session"},
	{"get", "/api/v1/audit"},
	{"get", "/api/v1/{type}/singleton"},
	{"get", "/api/v1/{type}/options"},
	{"delete", "/api/v1/{type}/{id}"},
	{"get", "/api/v1/users/{id}/tokens"},
	{"delete", "/api/v1/tokens/{id}"},
	{"post", "/api/v1/users"},
	{"get", "/api/v1/users"},
	{"put", "/api/v1/users/{id}/role"},
	{"put", "/api/v1/users/{id}/status"},
	{"post", "/api/v1/roles"},
	{"get", "/api/v1/roles"},
	{"delete", "/api/v1/roles/{role}"},
	{"get", "/api/v1/roles/{role}/types/{type}"},
	{"put", "/api/v1/roles/{role}/types/{type}/grants/{action}"},
	{"put", "/api/v1/roles/{role}/types/{type}/fields/{field}"},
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
	for _, r := range servedRoutes {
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

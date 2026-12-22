package httpapi

import "testing"

func TestSchemaRoute_ServesTheDraftSchemaOfAType(t *testing.T) {
	h, _, _ := newAccessServer(t)
	rec := do(t, h, "GET", "/api/v1/articles/schema", "", "")
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if body["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Errorf("$schema = %v, want draft 2020-12", body["$schema"])
	}
	props, _ := body["properties"].(map[string]any)
	if _, ok := props["title"]; !ok {
		t.Errorf("the schema of articles has no title property: %v", props)
	}
}

func TestSchemaRoute_UnknownTypeIsNotFound(t *testing.T) {
	h, _, _ := newAccessServer(t)
	if rec := do(t, h, "GET", "/api/v1/no-such-type/schema", "", ""); rec.Code != 404 {
		t.Errorf("status = %d, want 404 for an unknown type", rec.Code)
	}
}

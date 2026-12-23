package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServe_HealthzReturnsOK(t *testing.T) {
	_, handler, cleanup, err := buildServer(
		[]string{"--schema", "../../contracts/content-types.example.yaml"},
		func(string) string { return "" },
	)
	if err != nil {
		t.Fatalf("buildServer error = %v", err)
	}
	t.Cleanup(cleanup)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["status"] != "ok" || body["version"] == "" {
		t.Fatalf("body = %v, want status=ok and non-empty version", body)
	}
}

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func noEnv(string) string { return "" }

func TestBuildServer_UsesTheModelFileAndTheAdminToken(t *testing.T) {
	env := func(key string) string {
		if key == "UMLAUT_ADMIN_TOKEN" {
			return "secret"
		}
		return ""
	}
	addr, h, cleanup, err := buildServer([]string{"--schema", "../../contracts/content-types.example.yaml"}, env)
	if err != nil {
		t.Fatalf("buildServer returned error: %v", err)
	}
	defer cleanup()
	if addr != "127.0.0.1:3000" {
		t.Fatalf("default address = %q, want 127.0.0.1:3000", addr)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/v1/articles", strings.NewReader(`{"title":"Hi"}`))
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST with the token = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
}

func TestBuildServer_RequiresTheSchemaFlag(t *testing.T) {
	if _, _, _, err := buildServer(nil, noEnv); err == nil || !strings.Contains(err.Error(), "--schema") {
		t.Fatalf("buildServer(no schema) error = %v, want an error naming --schema", err)
	}
}

func TestBuildServer_RefusesAnInvalidModel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(path, []byte("collections: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := buildServer([]string{"--schema", path}, noEnv); err == nil {
		t.Fatal("buildServer(invalid model) returned nil error, want an error")
	}
}

func TestBuildServer_WithDBKeepsRecordsAcrossRestarts(t *testing.T) {
	env := func(key string) string {
		if key == "UMLAUT_ADMIN_TOKEN" {
			return "secret"
		}
		return ""
	}
	db := filepath.Join(t.TempDir(), "umlaut.db")
	args := []string{"--schema", "../../contracts/content-types.example.yaml", "--db", db}

	_, h, cleanup, err := buildServer(args, env)
	if err != nil {
		t.Fatalf("first buildServer returned error: %v", err)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/v1/articles", strings.NewReader(`{"title":"Kept"}`))
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	cleanup()

	_, h2, cleanup2, err := buildServer(args, env)
	if err != nil {
		t.Fatalf("second buildServer returned error: %v", err)
	}
	defer cleanup2()
	list := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/articles", nil)
	list.Header.Set("Authorization", "Bearer secret")
	out := httptest.NewRecorder()
	h2.ServeHTTP(out, list)
	if !strings.Contains(out.Body.String(), "Kept") {
		t.Fatalf("record not found after restart; list = %s", out.Body.String())
	}
}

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

// strongToken is an administrator token of the minimum accepted length.
const strongToken = "0123456789abcdef0123456789abcdef"

func TestBuildServer_UsesTheModelFileAndTheAdminToken(t *testing.T) {
	env := func(key string) string {
		if key == "UMLAUT_ADMIN_TOKEN" {
			return strongToken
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
	req.Header.Set("Authorization", "Bearer "+strongToken)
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
			return strongToken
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
	req.Header.Set("Authorization", "Bearer "+strongToken)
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
	list := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/articles?pattern=all", nil)
	list.Header.Set("Authorization", "Bearer "+strongToken)
	out := httptest.NewRecorder()
	h2.ServeHTTP(out, list)
	if !strings.Contains(out.Body.String(), "Kept") {
		t.Fatalf("record not found after restart; list = %s", out.Body.String())
	}
}

func TestBuildServer_MountsTheAdminBesideTheAPI(t *testing.T) {
	addr, h, cleanup, err := buildServer([]string{"--schema", "../../contracts/content-types.example.yaml"}, noEnv)
	if err != nil {
		t.Fatalf("buildServer: %v", err)
	}
	defer cleanup()
	_ = addr

	page := httptest.NewRecorder()
	h.ServeHTTP(page, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/login", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `action="/admin/login"`) {
		t.Fatalf("GET /admin/login = %d, want the sign-in page", page.Code)
	}

	api := httptest.NewRecorder()
	h.ServeHTTP(api, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/articles?pattern=all", nil))
	if api.Code == http.StatusNotFound {
		t.Fatalf("GET /api/v1/articles = 404; the API is not reachable beside the admin")
	}
}

func TestBuildServer_RefusesAShortAdminToken(t *testing.T) {
	env := func(key string) string {
		if key == "UMLAUT_ADMIN_TOKEN" {
			return "secret"
		}
		return ""
	}
	_, _, _, err := buildServer([]string{"--schema", "../../contracts/content-types.example.yaml"}, env)
	if err == nil || !strings.Contains(err.Error(), "UMLAUT_ADMIN_TOKEN") {
		t.Fatalf("buildServer with a short token error = %v, want a refusal naming UMLAUT_ADMIN_TOKEN", err)
	}
}

func TestCheckAdminToken_LengthRule(t *testing.T) {
	cases := []struct {
		token string
		ok    bool
	}{
		{"", true}, // unset: writes are disabled
		{strings.Repeat("x", 31), false},
		{strings.Repeat("x", 32), true},
	}
	for _, c := range cases {
		if err := checkAdminToken(c.token); (err == nil) != c.ok {
			t.Errorf("checkAdminToken(%d chars) error = %v, want ok=%v", len(c.token), err, c.ok)
		}
	}
}

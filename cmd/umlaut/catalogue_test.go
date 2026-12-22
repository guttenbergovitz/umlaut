package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCatalogue_OnlyWhenEnabled(t *testing.T) {
	args := []string{"--schema", "../../contracts/content-types.example.yaml"}
	_, off, cleanup, err := buildServer(args, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	off404 := httptest.NewRecorder()
	off.ServeHTTP(off404, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/dev/catalogue", nil))
	if off404.Code != http.StatusNotFound {
		t.Errorf("catalogue without UMLAUT_CATALOGUE = %d, want 404", off404.Code)
	}
	_, on, cleanupOn, err := buildServer(args, func(k string) string {
		if k == "UMLAUT_CATALOGUE" {
			return "1"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanupOn()
	rec := httptest.NewRecorder()
	on.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/dev/catalogue?theme=dark", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("catalogue with UMLAUT_CATALOGUE = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, `data-theme="dark"`) {
		t.Error("the dark theme is not set on the page")
	}
	bad := httptest.NewRecorder()
	on.ServeHTTP(bad, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/dev/catalogue?theme=neon", nil))
	if bad.Code != http.StatusBadRequest {
		t.Errorf("unknown theme = %d, want 400", bad.Code)
	}
}

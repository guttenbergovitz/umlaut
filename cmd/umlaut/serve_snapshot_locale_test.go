package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServe_PublishWritesPerLocaleSnapshot(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "model.yaml")
	if err := os.WriteFile(model, []byte(`
locales:
  default: en
  supported: [en, pl]
collections:
  articles:
    localisation:
      mode: fields
      public_fallback: default
    fields:
      title: {type: text, localized: true}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	const token = "0123456789abcdef0123456789abcdef"
	public := filepath.Join(dir, "public")
	a, err := buildApp([]string{"--schema", model, "--snapshot-dir", public}, func(k string) string {
		return map[string]string{"UMLAUT_ADMIN_TOKEN": token, "UMLAUT_MEDIA_PATH": filepath.Join(dir, "media")}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.cleanup)

	post := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		a.handler.ServeHTTP(rec, req)
		return rec
	}
	created := post("/api/v1/articles", `{"title":"Hello"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d: %s", created.Code, created.Body)
	}
	_, rest, _ := strings.Cut(created.Body.String(), `"id":"`)
	id, _, _ := strings.Cut(rest, `"`)
	if rec := post("/api/v1/articles/"+id+"/publish", ""); rec.Code != http.StatusOK {
		t.Fatalf("publish = %d: %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(public, "articles", "pl", id+".json")); err != nil {
		t.Fatalf("no Polish snapshot object: %v", err)
	}
}

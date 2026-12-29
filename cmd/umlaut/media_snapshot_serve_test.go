package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildApp_PublishedMediaAssetsAndVariantsWrittenToPublicSnapshot(t *testing.T) {
	dir := t.TempDir()
	schemaPath := filepath.Join(dir, "model.yaml")
	modelYAML := `collections:
  pages:
    label: title
    fields:
      title: {type: text, required: true}
      cover: {type: image}
`
	if err := os.WriteFile(schemaPath, []byte(modelYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	snapDir := filepath.Join(dir, "snap")
	env := func(key string) string {
		switch key {
		case "UMLAUT_ADMIN_TOKEN":
			return strongToken
		case "UMLAUT_MEDIA_PATH":
			return filepath.Join(dir, "media")
		case "UMLAUT_SNAPSHOT_PUBLIC_URL":
			return "https://cdn.example.test"
		}
		return ""
	}
	a, err := buildApp([]string{"--schema", schemaPath, "--snapshot-dir", snapDir}, env)
	if err != nil {
		t.Fatalf("buildApp: %v", err)
	}
	defer a.cleanup()

	var buf bytes.Buffer
	if err = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 200, 100))); err != nil {
		t.Fatal(err)
	}
	up, err := a.media.Upload(context.Background(), "", "Cover image", "cover.png", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}

	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+strongToken)
		rec := httptest.NewRecorder()
		a.handler.ServeHTTP(rec, req)
		return rec
	}
	if r := call(http.MethodPost, "/api/v1/media/"+up.ID+"/publish", ""); r.Code != http.StatusOK {
		t.Fatalf("publish media = %d %s", r.Code, r.Body.String())
	}
	created := call(http.MethodPost, "/api/v1/pages", `{"title":"Landing","cover":"`+up.ID+`"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create page = %d %s", created.Code, created.Body.String())
	}
	var pg map[string]any
	_ = json.Unmarshal(created.Body.Bytes(), &pg)
	pageID := pg["id"].(string)
	if r := call(http.MethodPost, "/api/v1/pages/"+pageID+"/publish", ""); r.Code != http.StatusOK {
		t.Fatalf("publish page = %d %s", r.Code, r.Body.String())
	}

	raw, err := os.ReadFile(filepath.Join(snapDir, "pages", pageID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"/media/`) {
		t.Fatalf("page snapshot still uses editor /media URLs: %s", raw)
	}
	var obj struct {
		Assets map[string]struct {
			URL      string `json:"url"`
			Variants map[string]struct {
				URL string `json:"url"`
			} `json:"variants"`
		} `json:"assets"`
	}
	if err = json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	asset, ok := obj.Assets[up.ID]
	if !ok || !strings.HasPrefix(asset.URL, "https://cdn.example.test/media/") {
		t.Fatalf("assets[%s] missing or not on CDN base: %s", up.ID, raw)
	}
	// Verify variant files exist on the public snapshot sink under media/<id>/<version>/...
	entries, err := filepath.Glob(filepath.Join(snapDir, "media", up.ID, "*", "*.webp"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("expected preset .webp files under snapshot media/<id>/<ver>/, got %v err=%v", entries, err)
	}
	origs, err := filepath.Glob(filepath.Join(snapDir, "media", up.ID, "*", "original.png"))
	if err != nil || len(origs) != 1 {
		t.Fatalf("expected original.png in public snapshot media dir: %v err=%v", origs, err)
	}
}

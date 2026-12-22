package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func serveFrom(t *testing.T, env func(string) string, path string) *httptest.ResponseRecorder {
	t.Helper()
	app, err := buildApp([]string{"--schema", "../../contracts/content-types.example.yaml"}, env)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.cleanup)
	rec, err := app.media.Upload(context.Background(), "u1", "Logo", "logo.png", pngOf(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.media.Publish(context.Background(), rec.ID); err != nil {
		t.Fatal(err)
	}
	got := httptest.NewRecorder()
	app.handler.ServeHTTP(got, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/media/"+rec.ID+path, nil))
	return got
}

// Without UMLAUT_MEDIA_PRESETS the three reference presets are served.
func TestServe_DefaultPresetsAreServed(t *testing.T) {
	env := func(k string) string {
		if k == "UMLAUT_MEDIA_PATH" {
			return t.TempDir()
		}
		return ""
	}
	if got := serveFrom(t, env, "/thumb.webp"); got.Code != http.StatusOK {
		t.Fatalf("thumb.webp with defaults = %d, want 200", got.Code)
	}
}

// UMLAUT_MEDIA_PRESETS replaces the defaults.
func TestServe_MediaPresetsFileReplacesTheDefaults(t *testing.T) {
	dir := t.TempDir()
	presets := filepath.Join(dir, "presets.yaml")
	if err := os.WriteFile(presets, []byte("presets:\n  hero:\n    width: 64\n    height: 64\n    fit: cover\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(k string) string {
		switch k {
		case "UMLAUT_MEDIA_PATH":
			return filepath.Join(dir, "media")
		case "UMLAUT_MEDIA_PRESETS":
			return presets
		}
		return ""
	}
	if got := serveFrom(t, env, "/hero.webp"); got.Code != http.StatusOK {
		t.Fatalf("hero.webp = %d, want 200", got.Code)
	}
	if got := serveFrom(t, env, "/thumb.webp"); got.Code != http.StatusNotFound {
		t.Fatalf("thumb.webp after the file replaced the defaults = %d, want 404", got.Code)
	}
}

// A bad preset file stops the server at startup.
func TestServe_InvalidPresetFileStopsStart(t *testing.T) {
	dir := t.TempDir()
	presets := filepath.Join(dir, "presets.yaml")
	if err := os.WriteFile(presets, []byte("presets:\n  hero: {width: 10, height: 10, fit: stretch}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(k string) string {
		switch k {
		case "UMLAUT_MEDIA_PATH":
			return filepath.Join(dir, "media")
		case "UMLAUT_MEDIA_PRESETS":
			return presets
		}
		return ""
	}
	if _, err := buildApp([]string{"--schema", "../../contracts/content-types.example.yaml"}, env); err == nil {
		t.Fatal("server started with an invalid preset file")
	}
}

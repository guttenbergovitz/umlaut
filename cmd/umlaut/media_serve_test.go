package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/media"
)

func pngOf(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Uploads go to UMLAUT_MEDIA_PATH, and a published original is served on /media/ by the same server.
func TestServe_PublishedOriginalIsServedFromTheMediaPath(t *testing.T) {
	env := func(k string) string {
		if k == "UMLAUT_MEDIA_PATH" {
			return t.TempDir()
		}
		return ""
	}
	app, err := buildApp([]string{"--schema", "../../contracts/content-types.example.yaml"}, env)
	if err != nil {
		t.Fatal(err)
	}
	defer app.cleanup()
	data := pngOf(t)
	rec, err := app.media.Upload(context.Background(), "u1", "Logo", "logo.png", data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.media.Publish(context.Background(), rec.ID); err != nil {
		t.Fatal(err)
	}
	got := httptest.NewRecorder()
	app.handler.ServeHTTP(got, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/media/"+rec.ID+"/original.png", nil))
	if got.Code != http.StatusOK || !bytes.Equal(got.Body.Bytes(), data) {
		t.Fatalf("original through the server = %d, bytes equal = %v", got.Code, bytes.Equal(got.Body.Bytes(), data))
	}
}

// UMLAUT_MEDIA_MAX_BYTES sets the upload limit.
func TestServe_MediaLimitComesFromTheEnvironment(t *testing.T) {
	env := func(k string) string {
		switch k {
		case "UMLAUT_MEDIA_PATH":
			return t.TempDir()
		case "UMLAUT_MEDIA_MAX_BYTES":
			return "10"
		}
		return ""
	}
	app, err := buildApp([]string{"--schema", "../../contracts/content-types.example.yaml"}, env)
	if err != nil {
		t.Fatal(err)
	}
	defer app.cleanup()
	if _, err := app.media.Upload(context.Background(), "u1", "Logo", "logo.png", pngOf(t)); !errors.Is(err, media.ErrTooLarge) {
		t.Errorf("upload over the limit = %v, want ErrTooLarge", err)
	}
}

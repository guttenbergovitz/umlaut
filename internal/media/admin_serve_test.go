package media_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A draft's files are shown to editors only, and never with a public cache policy (ADR 0029).
func TestServeAdmin_DraftOriginalIsPrivateAndPublicStaysNotFound(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	data := pngBytes(t, 2, 2)
	draft, err := e.content.CreateMedia(ctx, "u1", map[string]any{"title": "Draft", "filename": "d.png", "mime": "image/png"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.files.Put(draft.ID+".png", data); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	e.svc.ServeAdmin(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil), draft.ID, "original.png")
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), data) {
		t.Fatalf("admin original of a draft = %d, want 200 with the file", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", got)
	}
	if pub := serve(e, "/media/"+draft.ID+"/original.png"); pub.Code != http.StatusNotFound {
		t.Errorf("public original of a draft = %d, want 404", pub.Code)
	}
}

// Editors see the presets of a draft too, with the same private policy.
func TestServeAdmin_DraftDerivativeIsPrivate(t *testing.T) {
	e := newDerivEnv(t, 2, nil)
	ctx := context.Background()
	draft, err := e.content.CreateMedia(ctx, "u1", map[string]any{"title": "Draft", "filename": "d.png", "mime": "image/png"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.files.Put(draft.ID+".png", smallPNG(t)); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	e.svc.ServeAdmin(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil), draft.ID, "thumb.webp")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/webp" {
		t.Fatalf("admin thumb of a draft = %d %q, want 200 WebP", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", rec.Header().Get("Cache-Control"))
	}
}

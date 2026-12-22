package media_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

type env struct {
	svc     *media.Service
	content *content.Service
	files   media.Store
	dir     string
}

func newEnv(t *testing.T, store media.Store) env {
	t.Helper()
	m, err := schema.Load([]byte("collections:\n  articles:\n    fields:\n      title: {type: text}\n"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if store == nil {
		store = media.DiskStore{Dir: filepath.Join(dir, "originals")}
	}
	cs := content.NewService(m, content.NewMemoryRepository())
	return env{svc: media.New(cs, store, 1<<20), content: cs, files: store, dir: dir}
}

// publish makes an uploaded draft public, as an editor does; public routes serve published records only.
func publish(t *testing.T, e env, id string) {
	t.Helper()
	if _, err := e.content.Publish(context.Background(), "media", id); err != nil {
		t.Fatal(err)
	}
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUpload_StoresTheOriginalUnchangedAsADraft(t *testing.T) {
	e := newEnv(t, nil)
	data := pngBytes(t, 2, 3)
	rec, err := e.svc.Upload(context.Background(), "u1", "Logo", "logo.png", data)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Published || rec.Data["mime"] != "image/png" || rec.Data["width"] != 2.0 || rec.Data["height"] != 3.0 {
		t.Errorf("record = %+v, want a draft PNG of 2x3", rec)
	}
	stored, err := os.ReadFile(filepath.Join(e.dir, "originals", rec.ID+".png"))
	if err != nil {
		t.Fatalf("original not stored: %v", err)
	}
	if !bytes.Equal(stored, data) {
		t.Error("the stored original differs from the upload")
	}
}

func TestUpload_TheExtensionComesFromTheContentNotTheName(t *testing.T) {
	e := newEnv(t, nil)
	rec, err := e.svc.Upload(context.Background(), "u1", "Sneaky", "virus.exe", pngBytes(t, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "originals", rec.ID+".png")); err != nil {
		t.Errorf("stored under the name's extension, not the content's: %v", err)
	}
	if rec.Data["filename"] != "virus.exe" {
		t.Errorf("the name the editor gave is lost: %v", rec.Data["filename"])
	}
}

func TestUpload_AcceptsSVGAndPDFWithoutDimensions(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	svg, err := e.svc.Upload(ctx, "u1", "Icon", "icon.svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`))
	if err != nil || svg.Data["mime"] != "image/svg+xml" {
		t.Errorf("svg = %+v, %v", svg.Data, err)
	}
	pdf, err := e.svc.Upload(ctx, "u1", "Brochure", "b.pdf", []byte("%PDF-1.7\n"))
	if err != nil || pdf.Data["mime"] != "application/pdf" || pdf.Data["width"] != 0.0 {
		t.Errorf("pdf = %+v, %v", pdf.Data, err)
	}
}

func TestUpload_RefusesWhatItCannotRecogniseAndOversize(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	if _, err := e.svc.Upload(ctx, "u1", "Text", "a.txt", []byte("hello")); !errors.Is(err, media.ErrUnsupportedType) {
		t.Errorf("text = %v, want ErrUnsupportedType", err)
	}
	big := make([]byte, (1<<20)+1)
	if _, err := e.svc.Upload(ctx, "u1", "Big", "big.png", big); !errors.Is(err, media.ErrTooLarge) {
		t.Errorf("oversize = %v, want ErrTooLarge", err)
	}
}

// failingStore fails every write, to test that a record is not left behind without its file.
type failingStore struct{ media.DiskStore }

func (failingStore) Put(string, []byte) error { return errors.New("disk full") }

func TestUpload_FailedWriteLeavesNoRecord(t *testing.T) {
	e := newEnv(t, failingStore{})
	_, err := e.svc.Upload(context.Background(), "u1", "Logo", "logo.png", pngBytes(t, 1, 1))
	if err == nil {
		t.Fatal("upload with a failing store succeeded")
	}
	counts, err := e.content.Count(context.Background(), "media", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if counts.Total != 0 {
		t.Errorf("%d media records left without a file", counts.Total)
	}
}

func TestServe_PublishedOriginalWithSafeHeaders(t *testing.T) {
	e := newEnv(t, nil)
	data := pngBytes(t, 2, 2)
	rec, err := e.svc.Upload(context.Background(), "u1", "Logo", "logo.png", data)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, e, rec.ID)
	got := serve(e, "/media/"+rec.ID+"/original.png")
	if got.Code != http.StatusOK || !bytes.Equal(got.Body.Bytes(), data) {
		t.Fatalf("original = %d, bytes equal = %v", got.Code, bytes.Equal(got.Body.Bytes(), data))
	}
	if got.Header().Get("Content-Type") != "image/png" || got.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers = %v, want image/png and nosniff", got.Header())
	}
}

func TestServe_DraftAndWrongExtensionAreNotFound(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	draft, err := e.content.CreateMedia(ctx, "u1", map[string]any{"title": "Draft", "filename": "d.png", "mime": "image/png"})
	if err != nil {
		t.Fatal(err)
	}
	if got := serve(e, "/media/"+draft.ID+"/original.png"); got.Code != http.StatusNotFound {
		t.Errorf("draft = %d, want 404", got.Code)
	}
	rec, err := e.svc.Upload(ctx, "u1", "Logo", "logo.png", pngBytes(t, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	if got := serve(e, "/media/"+rec.ID+"/original.jpg"); got.Code != http.StatusNotFound {
		t.Errorf("wrong extension = %d, want 404", got.Code)
	}
}

func TestServe_SVGIsSandboxed(t *testing.T) {
	e := newEnv(t, nil)
	rec, err := e.svc.Upload(context.Background(), "u1", "Icon", "icon.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	if err != nil {
		t.Fatal(err)
	}
	publish(t, e, rec.ID)
	got := serve(e, "/media/"+rec.ID+"/original.svg")
	if csp := got.Header().Get("Content-Security-Policy"); csp == "" || !bytes.Contains([]byte(csp), []byte("sandbox")) {
		t.Errorf("svg Content-Security-Policy = %q, want a sandbox", csp)
	}
}

func serve(e env, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.svc.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
	return rec
}

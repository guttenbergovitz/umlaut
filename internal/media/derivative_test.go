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
	"strings"
	"testing"

	"github.com/guttenbergovitz/gorklet/pkg/gorklet"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/media/derive"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func smallPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for x := range 4 {
		img.Set(x, 0, color.RGBA{R: 200, A: 255})
	}
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type derivEnv struct {
	svc      *media.Service
	content  *content.Service
	deriver  *derive.Deriver
	files    media.Store
	cacheDir string
}

// newDerivEnv builds the media service with a deriver over the real gorklet transform, unless
// transform is set (tests substitute one to control timing).
func newDerivEnv(t *testing.T, maxConcurrent int, transform derive.TransformFunc) derivEnv {
	t.Helper()
	m, err := schema.Load([]byte("collections:\n  articles:\n    fields:\n      title: {type: text}\n"))
	if err != nil {
		t.Fatal(err)
	}
	cs := content.NewService(m, content.NewMemoryRepository())
	cache := filepath.Join(t.TempDir(), "cache")
	d, err := derive.New(derive.Config{CacheDir: cache, Presets: media.DefaultPresets(), MaxConcurrent: maxConcurrent, Transform: transform})
	if err != nil {
		t.Fatal(err)
	}
	files := media.DiskStore{Dir: t.TempDir()}
	svc := media.New(cs, files, 1<<20, media.WithDeriver(d))
	return derivEnv{svc: svc, content: cs, deriver: d, files: files, cacheDir: cache}
}

func getWith(e derivEnv, path string, hdr map[string]string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	e.svc.Handler().ServeHTTP(rec, req)
	return rec
}

func uploadPNG(t *testing.T, e derivEnv) string {
	t.Helper()
	rec, err := e.svc.Upload(context.Background(), "u1", "Logo", "logo.png", smallPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	// Uploads are drafts; the public variants under test need a published record.
	if _, err := e.content.Publish(context.Background(), schema.MediaType, rec.ID); err != nil {
		t.Fatal(err)
	}
	return rec.ID
}

func TestDerivative_ServesThePresetAsWebPWithCachingAndETag(t *testing.T) {
	e := newDerivEnv(t, 2, nil)
	id := uploadPNG(t, e)
	got := getWith(e, "/media/"+id+"/thumb.webp", nil)
	if got.Code != http.StatusOK {
		t.Fatalf("thumb.webp = %d, want 200; body %q", got.Code, got.Body.String())
	}
	if got.Header().Get("Content-Type") != "image/webp" || !bytes.HasPrefix(got.Body.Bytes(), []byte("RIFF")) {
		t.Errorf("content type %q, body is not WebP", got.Header().Get("Content-Type"))
	}
	if !strings.Contains(got.Header().Get("Cache-Control"), "max-age=3600") {
		t.Errorf("Cache-Control = %q, want an hour", got.Header().Get("Cache-Control"))
	}
	etag := got.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag on a derivative")
	}
	if again := getWith(e, "/media/"+id+"/thumb.webp", map[string]string{"If-None-Match": etag}); again.Code != http.StatusNotModified {
		t.Errorf("revalidation = %d, want 304", again.Code)
	}
}

func TestDerivative_JPEGAndPNGOutputs(t *testing.T) {
	e := newDerivEnv(t, 2, nil)
	id := uploadPNG(t, e)
	jpg := getWith(e, "/media/"+id+"/thumb.jpg", nil)
	if jpg.Code != http.StatusOK || jpg.Header().Get("Content-Type") != "image/jpeg" || !bytes.HasPrefix(jpg.Body.Bytes(), []byte{0xFF, 0xD8, 0xFF}) {
		t.Errorf("thumb.jpg = %d %q, want a JPEG", jpg.Code, jpg.Header().Get("Content-Type"))
	}
	pg := getWith(e, "/media/"+id+"/thumb.png", nil)
	if pg.Code != http.StatusOK || pg.Header().Get("Content-Type") != "image/png" || !bytes.HasPrefix(pg.Body.Bytes(), []byte("\x89PNG")) {
		t.Errorf("thumb.png = %d %q, want a PNG", pg.Code, pg.Header().Get("Content-Type"))
	}
}

func TestDerivative_RefusesWhatHasNoVariant(t *testing.T) {
	e := newDerivEnv(t, 2, nil)
	ctx := context.Background()
	id := uploadPNG(t, e)
	draft, err := e.content.CreateMedia(ctx, "u1", map[string]any{"title": "Draft", "filename": "d.png", "mime": "image/png"})
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := e.svc.Upload(ctx, "u1", "Brochure", "b.pdf", []byte("%PDF-1.7\n"))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"unknown preset":  "/media/" + id + "/nope.webp",
		"unknown format":  "/media/" + id + "/thumb.gif",
		"avif not served": "/media/" + id + "/thumb.avif",
		"unpublished":     "/media/" + draft.ID + "/thumb.webp",
		"non-raster":      "/media/" + pdf.ID + "/thumb.webp",
	}
	for name, path := range cases {
		if got := getWith(e, path, nil); got.Code != http.StatusNotFound {
			t.Errorf("%s (%s) = %d, want 404", name, path, got.Code)
		}
	}
}

func TestDerivative_WhenEverySlotIsBusyAnswers503WithRetryAfter(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	blocking := func(src []byte, query string, lim gorklet.Limits) (gorklet.Result, error) {
		entered <- struct{}{}
		<-release
		return gorklet.Result{Bytes: src, Format: "webp"}, nil
	}
	e := newDerivEnv(t, 1, blocking)
	id := uploadPNG(t, e)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = getWith(e, "/media/"+id+"/thumb.webp", nil)
	}()
	<-entered
	busy := getWith(e, "/media/"+id+"/card.webp", nil)
	close(release)
	<-done
	if busy.Code != http.StatusServiceUnavailable || busy.Header().Get("Retry-After") != "1" {
		t.Fatalf("busy = %d, Retry-After %q; want 503 with Retry-After 1", busy.Code, busy.Header().Get("Retry-After"))
	}
}

func TestPurge_RemovesTheRecordsVariants(t *testing.T) {
	e := newDerivEnv(t, 2, nil)
	id := uploadPNG(t, e)
	if got := getWith(e, "/media/"+id+"/thumb.webp", nil); got.Code != http.StatusOK {
		t.Fatalf("setup variant = %d", got.Code)
	}
	dir := filepath.Join(e.cacheDir, id)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("no cache directory after a variant: %v", err)
	}
	if err := e.svc.Purge(id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("variants still cached after purge: %v", err)
	}
}

// The record's crop reaches the transform: the served variant has the cropped size.
func TestDerivative_ServesTheCroppedSizeFromTheRecordsCrop(t *testing.T) {
	passthrough := func(src []byte, _ string, _ gorklet.Limits) (gorklet.Result, error) {
		return gorklet.Result{Bytes: src, Format: "png"}, nil
	}
	e := newDerivEnv(t, 2, passthrough)
	id := uploadPNG(t, e)
	if _, err := e.content.Update(context.Background(), schema.MediaType, id, map[string]any{
		"title": "Logo", "crop_x": 0.5, "crop_y": 0.0, "crop_w": 0.5, "crop_h": 1.0,
	}); err != nil {
		t.Fatal(err)
	}
	// The public variant follows the live version: the crop reaches it when the media is published (ADR 0050).
	if _, err := e.content.Publish(context.Background(), schema.MediaType, id); err != nil {
		t.Fatal(err)
	}
	got := getWith(e, "/media/"+id+"/thumb.png", nil)
	if got.Code != http.StatusOK {
		t.Fatalf("thumb.png = %d", got.Code)
	}
	img, _, err := image.Decode(bytes.NewReader(got.Body.Bytes()))
	if err != nil {
		t.Fatalf("variant is not an image: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 2 || b.Dy() != 4 {
		t.Errorf("variant is %dx%d, want the 2x4 crop of a 4x4 image", b.Dx(), b.Dy())
	}
}

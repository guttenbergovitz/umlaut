package admin_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/media"
)

func pngFile(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// newMediaEnv is newEnv with the media upload enabled, over a temporary directory for originals.
func newMediaEnv(t *testing.T) env {
	t.Helper()
	e := newEnv(t)
	m := media.New(e.svc, media.DiskStore{Dir: t.TempDir()}, 1<<20)
	e.h = admin.New(e.ids, e.svc, nil, admin.WithMedia(m))
	return e
}

// upload posts a multipart form the way the browser does.
func upload(t *testing.T, e env, cookie *http.Cookie, fields map[string]string, filename string, file []byte) *httptest.ResponseRecorder {
	t.Helper()
	return uploadAs(t, e, cookie, "", fields, filename, file)
}

// uploadJSON posts the form the way the media drawer does.
func uploadJSON(t *testing.T, e env, cookie *http.Cookie, fields map[string]string, filename string, file []byte) *httptest.ResponseRecorder {
	t.Helper()
	return uploadAs(t, e, cookie, "application/json", fields, filename, file)
}

func uploadAs(t *testing.T, e env, cookie *http.Cookie, accept string, fields map[string]string, filename string, file []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if filename != "" {
		fw, err := mw.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin/media/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func mediaCount(t *testing.T, e env) int {
	t.Helper()
	c, err := e.svc.Count(context.Background(), "media", false, "")
	if err != nil {
		t.Fatal(err)
	}
	return c.Total
}

func TestUploadPage_RendersAMultipartFormWithCSRF(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	rec := e.do(t, "GET", "/admin/media/upload", nil, cookie)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `enctype="multipart/form-data"`) || !strings.Contains(body, `name="file"`) {
		t.Fatalf("upload page = %d, want 200 with a multipart file field", rec.Code)
	}
	if !csrfField.MatchString(body) {
		t.Fatal("upload form has no csrf_token")
	}
}

func TestUpload_StoresADraftAndRedirectsToIt(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	csrf := csrfOf(t, e, cookie)
	rec := upload(t, e, cookie, map[string]string{"csrf_token": csrf, "title": "Logo"}, "logo.png", pngFile(t))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d, want 303; body %q", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "/admin/media/") {
		t.Fatalf("redirect = %q, want the new record's page", loc)
	}
	id := strings.TrimPrefix(loc, "/admin/media/")
	got, err := e.svc.Get(context.Background(), "media", id, false)
	if err != nil {
		t.Fatalf("draft record missing: %v", err)
	}
	if got.Published {
		t.Error("uploaded record is published, want a draft")
	}
	if got.Data["mime"] != "image/png" {
		t.Errorf("mime = %v, want image/png", got.Data["mime"])
	}
}

func TestUpload_WithoutCSRFIsForbiddenAndStoresNothing(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	rec := upload(t, e, cookie, map[string]string{"title": "Logo"}, "logo.png", pngFile(t))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("upload without csrf = %d, want 403", rec.Code)
	}
	if n := mediaCount(t, e); n != 0 {
		t.Errorf("%d records stored after a refused upload", n)
	}
}

func TestUpload_RefusedTypeShowsTheReasonAndStoresNothing(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	csrf := csrfOf(t, e, cookie)
	rec := upload(t, e, cookie, map[string]string{"csrf_token": csrf, "title": "Notes"}, "notes.png", []byte("plain text, not an image"))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "not accepted") {
		t.Fatalf("text as image = %d, want 422 saying it is not accepted", rec.Code)
	}
	if n := mediaCount(t, e); n != 0 {
		t.Errorf("%d records stored for a refused file", n)
	}
}

func TestUpload_MissingTitleIsAValidationError(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	csrf := csrfOf(t, e, cookie)
	rec := upload(t, e, cookie, map[string]string{"csrf_token": csrf}, "logo.png", pngFile(t))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("no title = %d, want 422", rec.Code)
	}
	if n := mediaCount(t, e); n != 0 {
		t.Errorf("%d records stored without a title", n)
	}
}

func TestUpload_WithoutCreateRightIsForbidden(t *testing.T) {
	e := newMediaEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "reader", "Reader", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetGrant(ctx, e.root, "reader", "media", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "rd1", password, "reader"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "rd1")
	csrf := csrfOf(t, e, cookie)
	rec := upload(t, e, cookie, map[string]string{"csrf_token": csrf, "title": "Logo"}, "logo.png", pngFile(t))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("upload without create right = %d, want 403", rec.Code)
	}
	if n := mediaCount(t, e); n != 0 {
		t.Errorf("%d records stored without the right", n)
	}
}

func TestUpload_NotConfiguredIsNotFound(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	if rec := e.do(t, "GET", "/admin/media/upload", nil, cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("upload page without media = %d, want 404", rec.Code)
	}
}

// csrfOf reads the CSRF token from a page the signed-in user can see.
func csrfOf(t *testing.T, e env, cookie *http.Cookie) string {
	t.Helper()
	m := csrfField.FindStringSubmatch(e.do(t, "GET", "/admin/media/upload", nil, cookie).Body.String())
	if m == nil {
		t.Fatal("no csrf token on the upload page")
	}
	return m[1]
}

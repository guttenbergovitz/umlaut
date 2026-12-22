package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/media/derive"
)

// Deleting a media record removes its cached derivatives (ADR 0027).
func TestDeleteMedia_PurgesItsDerivatives(t *testing.T) {
	e := newEnv(t)
	cache := filepath.Join(t.TempDir(), "cache")
	d, err := derive.New(derive.Config{CacheDir: cache, Presets: media.DefaultPresets(), MaxConcurrent: 1})
	if err != nil {
		t.Fatal(err)
	}
	m := media.New(e.svc, media.DiskStore{Dir: t.TempDir()}, 1<<20, media.WithDeriver(d))
	e.h = admin.New(e.ids, e.svc, nil, admin.WithMedia(m))
	cookie := signIn(t, e, "root")
	csrf := csrfOf(t, e, cookie)
	up := upload(t, e, cookie, map[string]string{"csrf_token": csrf, "title": "Logo"}, "logo.png", pngFile(t))
	id := strings.TrimPrefix(up.Header().Get("Location"), "/admin/media/")
	if _, err := e.svc.Publish(context.Background(), "media", id); err != nil {
		t.Fatal(err)
	}

	variant := httptest.NewRecorder()
	m.Handler().ServeHTTP(variant, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/media/"+id+"/thumb.webp", nil))
	if variant.Code != http.StatusOK {
		t.Fatalf("setup variant = %d", variant.Code)
	}
	if _, err := os.Stat(filepath.Join(cache, id)); err != nil {
		t.Fatalf("no cached variant before delete: %v", err)
	}

	got := e.do(t, "POST", "/admin/media/"+id+"/delete", url.Values{"csrf_token": {csrfOf(t, e, cookie)}}, cookie)
	if got.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d, want 303", got.Code)
	}
	if _, err := os.Stat(filepath.Join(cache, id)); !os.IsNotExist(err) {
		t.Errorf("cached variants survived the delete: %v", err)
	}
}

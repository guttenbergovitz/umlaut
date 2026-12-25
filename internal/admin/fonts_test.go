package admin_test

import (
	"io/fs"
	"net/http"
	"regexp"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/ui"
)

// Every font the stylesheet names must be served, or the panel falls back to system fonts.
func TestAssets_ServeTheFontsTheStylesheetNames(t *testing.T) {
	e := newEnv(t)
	css, err := fs.ReadFile(ui.Assets(), "admin.css")
	if err != nil {
		t.Fatal(err)
	}
	fonts := regexp.MustCompile(`/admin/assets/fonts/[a-z0-9-]+\.woff2`).FindAllString(string(css), -1)
	if len(fonts) == 0 {
		t.Fatal("the stylesheet names no fonts")
	}
	for _, path := range fonts {
		if got := e.do(t, "GET", path, nil, nil); got.Code != http.StatusOK {
			t.Errorf("GET %s = %d", path, got.Code)
		}
	}
}

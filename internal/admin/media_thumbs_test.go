package admin_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// The picker's list tells each media item where its thumbnail is; a PDF has none (ADR 0029).
func TestPickerOptions_MediaCarryAThumbnail(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	id := uploadedID(t, e, cookie)
	got := e.do(t, "GET", "/admin/media/options", nil, cookie)
	if got.Code != http.StatusOK {
		t.Fatalf("options = %d", got.Code)
	}
	var items []map[string]string
	if err := json.Unmarshal(got.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0]["id"] != id || items[0]["thumbnail"] != "/admin/media/"+id+"/original" {
		t.Fatalf("options = %v, want the image with its original as thumbnail (no thumb preset here)", items)
	}
}

// The bare original name works for the editor's preview, which does not know the extension.
func TestMediaFile_BareOriginalServesTheStoredFormat(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	id := uploadedID(t, e, cookie)
	got := e.do(t, "GET", "/admin/media/"+id+"/original", nil, cookie)
	if got.Code != http.StatusOK || got.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("bare original = %d %q, want 200 image/png", got.Code, got.Header().Get("Content-Type"))
	}
}

// The media library shows cards by default and a table with ?view=table.
func TestRecords_MediaIsAGridUnlessAskedForATable(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	uploadedID(t, e, cookie)
	grid := e.do(t, "GET", "/admin/media", nil, cookie).Body.String()
	if !strings.Contains(grid, "ui-media-grid") || !strings.Contains(grid, "ui-media-card") {
		t.Errorf("default media list is not a card grid")
	}
	table := e.do(t, "GET", "/admin/media?view=table", nil, cookie).Body.String()
	if strings.Contains(table, "ui-media-grid") {
		t.Errorf("?view=table still shows the grid")
	}
}

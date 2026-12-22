package media_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/media"
)

// A published PDF is served at the URL PublicPath gives, with its own type (umlaut-2cy).
func TestServe_PublishedPDFIsServedAtItsPublicPath(t *testing.T) {
	e := newEnv(t, nil)
	data := []byte("%PDF-1.4\n%%EOF\n")
	rec, err := e.svc.Upload(context.Background(), "u1", "Brochure", "brochure.pdf", data)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, e, rec.ID)
	path := media.PublicPath(rec.ID, "application/pdf")
	got := serve(e, path)
	if got.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", path, got.Code)
	}
	if ct := got.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("Content-Type = %q, want application/pdf", ct)
	}
	if got.Body.String() != string(data) {
		t.Fatal("served bytes differ from the upload")
	}
}

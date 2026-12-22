package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// The options route takes filter[field]=value, parsed as list filters are (ADR 0024). A value the
// field cannot hold is a problem with that field, not an empty list.
func TestOptions_BadFilterValueIsAProblem(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, http.MethodGet, "/api/v1/articles/options?filter[nonexistent]=x", "", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "application/problem+json") {
		t.Errorf("Content-Type = %q, want application/problem+json", rec.Header().Get("Content-Type"))
	}
}

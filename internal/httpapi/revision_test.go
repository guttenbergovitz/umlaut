package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// doMatch is do with an If-Match header.
func doMatch(t *testing.T, h http.Handler, method, path, body, bearer, ifMatch string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Records carry their draft revision as an ETag, and writes may pin to it with If-Match: a stale
// pin is refused with 412 and changes nothing (ADR 0040, umlaut-j5p).
func TestIfMatch_PinsWritesToTheDraftRevision(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed-im", "editor")

	created := do(t, h, "POST", "/api/v1/articles", `{"title":"A"}`, editor)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d", created.Code)
	}
	if got := created.Header().Get("ETag"); got != `"1"` {
		t.Fatalf("create ETag = %q, want %q", got, `"1"`)
	}
	id := decode(t, created)["id"].(string)
	path := "/api/v1/articles/" + id

	if got := do(t, h, "GET", path, "", editor).Header().Get("ETag"); got != `"1"` {
		t.Fatalf("read ETag = %q, want %q", got, `"1"`)
	}

	upd := doMatch(t, h, "PUT", path, `{"title":"B"}`, editor, `"1"`)
	if upd.Code != http.StatusOK || upd.Header().Get("ETag") != `"2"` {
		t.Fatalf("update at the current revision = %d ETag %q, want 200 and \"2\"", upd.Code, upd.Header().Get("ETag"))
	}
	if stale := doMatch(t, h, "PUT", path, `{"title":"C"}`, editor, `"1"`); stale.Code != http.StatusPreconditionFailed {
		t.Fatalf("update at a stale revision = %d, want 412", stale.Code)
	}
	if stale := doMatch(t, h, "POST", path+"/publish", "", editor, `"1"`); stale.Code != http.StatusPreconditionFailed {
		t.Fatalf("publish at a stale revision = %d, want 412", stale.Code)
	}
	if got := decode(t, do(t, h, "GET", path, "", editor))["data"].(map[string]any)["title"]; got != "B" {
		t.Fatalf("title after a refused write = %v, want B", got)
	}
	if ok := doMatch(t, h, "POST", path+"/publish", "", editor, `"2"`); ok.Code != http.StatusOK {
		t.Fatalf("publish at the current revision = %d, want 200", ok.Code)
	}
}

// A malformed If-Match is a bad request, and a write with no If-Match behaves as before.
func TestIfMatch_MalformedIsBadRequestAndAbsentIsUnchanged(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed-im2", "editor")
	created := do(t, h, "POST", "/api/v1/articles", `{"title":"A"}`, editor)
	path := "/api/v1/articles/" + decode(t, created)["id"].(string)

	if bad := doMatch(t, h, "PUT", path, `{"title":"B"}`, editor, "soon"); bad.Code != http.StatusBadRequest {
		t.Fatalf("malformed If-Match = %d, want 400", bad.Code)
	}
	if plain := do(t, h, "PUT", path, `{"title":"C"}`, editor); plain.Code != http.StatusOK {
		t.Fatalf("update without If-Match = %d, want 200", plain.Code)
	}
}

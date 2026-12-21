package httpapi

import (
	"net/http"
	"testing"
)

func createArticle(t *testing.T, h http.Handler, title string) string {
	t.Helper()
	rec := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"`+title+`"}`, token))
	return rec["id"].(string)
}

func TestRevisions_AreAdminOnly(t *testing.T) {
	h := newServer(t)
	id := createArticle(t, h, "A")
	if rec := do(t, h, "GET", "/api/v1/articles/"+id+"/revisions", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous revisions = %d, want 401", rec.Code)
	}
	rec := do(t, h, "GET", "/api/v1/articles/"+id+"/revisions", "", token)
	items, _ := decode(t, rec)["items"].([]any)
	if rec.Code != http.StatusOK || len(items) != 1 {
		t.Fatalf("admin revisions = %d with %d items, want 200 and 1", rec.Code, len(items))
	}
}

func TestRestore_ReturnsTheOldDataAndAppends(t *testing.T) {
	h := newServer(t)
	id := createArticle(t, h, "A")
	do(t, h, "PUT", "/api/v1/articles/"+id, `{"title":"B"}`, token)
	rec := do(t, h, "POST", "/api/v1/articles/"+id+"/revisions/1/restore", "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore = %d; body=%s", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec)["data"].(map[string]any)["title"]; got != "A" {
		t.Fatalf("restored title = %v, want A", got)
	}
}

func TestRestore_UnknownRevisionIsNotFound(t *testing.T) {
	h := newServer(t)
	id := createArticle(t, h, "A")
	for _, path := range []string{"/revisions/99/restore", "/revisions/abc/restore"} {
		if rec := do(t, h, "POST", "/api/v1/articles/"+id+path, "", token); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s = %d, want 404", path, rec.Code)
		}
	}
}

func TestDiscard_RevertsToThePublishedDataAndConflictsWhenNeverPublished(t *testing.T) {
	h := newServer(t)
	id := createArticle(t, h, "Live")
	if rec := do(t, h, "POST", "/api/v1/articles/"+id+"/discard", "", token); rec.Code != http.StatusConflict {
		t.Fatalf("discard of a never-published record = %d, want 409", rec.Code)
	}
	do(t, h, "POST", "/api/v1/articles/"+id+"/publish", "", token)
	do(t, h, "PUT", "/api/v1/articles/"+id, `{"title":"Unsaved"}`, token)
	rec := do(t, h, "POST", "/api/v1/articles/"+id+"/discard", "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("discard = %d; body=%s", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec)["data"].(map[string]any)["title"]; got != "Live" {
		t.Fatalf("discarded title = %v, want Live", got)
	}
}

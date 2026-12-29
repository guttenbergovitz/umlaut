package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestDelete_ReferencedAuthorIsRefusedWithTheBlocker(t *testing.T) {
	h, _, _ := newAccessServer(t)
	au := decode(t, do(t, h, "POST", "/api/v1/authors", `{"name":"Ana"}`, token))["id"].(string)
	art := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"x","author":"`+au+`"}`, token))["id"].(string)

	rec := do(t, h, "DELETE", "/api/v1/authors/"+au, "", token)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), art) {
		t.Fatalf("delete referenced = %d %s; want 409 naming %s", rec.Code, rec.Body.String(), art)
	}
	if rec := do(t, h, "DELETE", "/api/v1/articles/"+art, "", token); rec.Code != http.StatusNoContent {
		t.Fatalf("delete referencing = %d, want 204", rec.Code)
	}
	// A trashed record can be restored, so what it refers to stays until it is purged.
	if rec := do(t, h, "DELETE", "/api/v1/authors/"+au, "", token); rec.Code != http.StatusConflict {
		t.Fatalf("delete while the trash refers to it = %d, want 409", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/articles/"+art+"/purge", "", token); rec.Code != http.StatusNoContent {
		t.Fatalf("purge = %d, want 204", rec.Code)
	}
	if rec := do(t, h, "DELETE", "/api/v1/authors/"+au, "", token); rec.Code != http.StatusNoContent {
		t.Fatalf("delete after reference gone = %d, want 204", rec.Code)
	}
}

func TestDelete_EditorCannotDelete(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	ed, _ := tokenFor(t, ids, admin, "ed-del", "editor")
	au := decode(t, do(t, h, "POST", "/api/v1/authors", `{"name":"Bo"}`, token))["id"].(string)
	if rec := do(t, h, "DELETE", "/api/v1/authors/"+au, "", ed); rec.Code != http.StatusForbidden {
		t.Fatalf("editor delete = %d, want 403", rec.Code)
	}
}

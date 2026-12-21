package httpapi

import (
	"net/http"
	"testing"
)

func TestUpdate_WithoutTheAdminTokenIsUnauthorised(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, "PUT", "/api/v1/articles/00000001", `{"title":"x"}`, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestUpdate_ReplacesTheRecordForTheAdmin(t *testing.T) {
	h := newServer(t)
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Old"}`, token))
	id := created["id"].(string)
	rec := do(t, h, "PUT", "/api/v1/articles/"+id, `{"title":"New"}`, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec)["data"].(map[string]any)["title"]; got != "New" {
		t.Fatalf("title = %v, want New", got)
	}
}

func TestUpdate_InvalidDataIsRefused(t *testing.T) {
	h := newServer(t)
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Old"}`, token))
	rec := do(t, h, "PUT", "/api/v1/articles/"+created["id"].(string), `{"title":""}`, token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestUpdate_UnknownRecordIsNotFound(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, "PUT", "/api/v1/articles/missing", `{"title":"x"}`, token)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestUnpublish_HidesThePublishedRecord(t *testing.T) {
	h := newServer(t)
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Live"}`, token))
	id := created["id"].(string)
	do(t, h, "POST", "/api/v1/articles/"+id+"/publish", "", token)
	rec := do(t, h, "POST", "/api/v1/articles/"+id+"/unpublish", "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("unpublish status = %d, want 200", rec.Code)
	}
	if got := do(t, h, "GET", "/api/v1/articles/"+id, "", ""); got.Code != http.StatusNotFound {
		t.Fatalf("public read after unpublish = %d, want 404", got.Code)
	}
}

func TestUnpublish_WithoutTheAdminTokenIsUnauthorised(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, "POST", "/api/v1/articles/00000001/unpublish", "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

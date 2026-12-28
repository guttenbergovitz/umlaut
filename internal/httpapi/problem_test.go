package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// A missing token is answered with an RFC 9457 problem, typed under the urn:umlaut:problem
// namespace, and the older error member stays for the migration window (ADR 0023).
func TestProblem_UnauthorisedIsAProblemDocument(t *testing.T) {
	rec := do(t, newServer(t), "POST", "/api/v1/articles", `{}`, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content type = %q, want application/problem+json", ct)
	}
	body := decode(t, rec)
	if body["type"] != "urn:umlaut:problem:unauthorised" || body["title"] != "Unauthorised" {
		t.Errorf("type/title = %v / %v", body["type"], body["title"])
	}
	if body["status"] != float64(http.StatusUnauthorized) || body["detail"] == nil {
		t.Errorf("status/detail = %v / %v", body["status"], body["detail"])
	}
	if body["error"] != body["detail"] {
		t.Errorf("legacy error = %v, want the same text as detail", body["error"])
	}
}

// A validation failure names each field under errors, and keeps the status 400.
func TestProblem_ValidationListsEachField(t *testing.T) {
	rec := do(t, newServer(t), "POST", "/api/v1/articles", `{"title":""}`, token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (not 422 inside v1)", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") {
		t.Errorf("content type = %q", rec.Header().Get("Content-Type"))
	}
	body := decode(t, rec)
	if body["type"] != "urn:umlaut:problem:invalid-record" {
		t.Errorf("type = %v, want invalid-record", body["type"])
	}
	errs, ok := body["errors"].([]any)
	if !ok || len(errs) == 0 {
		t.Fatalf("errors = %v, want one entry per field", body["errors"])
	}
	first := errs[0].(map[string]any)
	if first["field"] == nil || first["message"] == nil {
		t.Errorf("error entry = %v, want field and message", first)
	}
}

// A failed If-Match check returns HTTP 412 with the precondition-failed URN and title, so clients
// matching on problem type do not mistake a concurrency conflict for a server crash (ADR 0023, ADR 0040).
func TestProblem_StaleIfMatchUsesPreconditionFailedType(t *testing.T) {
	h := newServer(t)
	created := do(t, h, "POST", "/api/v1/articles", `{"title":"A"}`, token)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d", created.Code)
	}
	id := decode(t, created)["id"].(string)
	path := "/api/v1/articles/" + id
	if rec := doMatch(t, h, "PUT", path, `{"title":"B"}`, token, `"1"`); rec.Code != http.StatusOK {
		t.Fatalf("current update = %d", rec.Code)
	}
	rec := doMatch(t, h, "PUT", path, `{"title":"C"}`, token, `"1"`)
	if rec.Code != http.StatusPreconditionFailed {
		t.Fatalf("status = %d, want 412", rec.Code)
	}
	body := decode(t, rec)
	if body["type"] != "urn:umlaut:problem:precondition-failed" || body["title"] != "Precondition failed" {
		t.Errorf("type/title = %v / %v, want precondition-failed / Precondition failed", body["type"], body["title"])
	}
	if body["status"] != float64(http.StatusPreconditionFailed) {
		t.Errorf("body status = %v, want 412", body["status"])
	}
}

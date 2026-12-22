package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// A hidden field must be left out of every response that carries a record, not only of reads.
// Each write answer is checked, so a new route that forgets the filter fails here (umlaut-5um).
func TestFields_HiddenFieldIsLeftOutOfEveryWriteResponse(t *testing.T) {
	ctx := context.Background()
	h, ids, admin := newAccessServer(t)
	if _, err := ids.CreateRole(ctx, admin, "reviewer", "Reviewer", ""); err != nil {
		t.Fatal(err)
	}
	for _, g := range []identity.Action{identity.ActionRead, identity.ActionUpdate, identity.ActionCreate, identity.ActionPublish} {
		if err := ids.SetGrant(ctx, admin, "reviewer", "articles", g, identity.ScopeAll); err != nil {
			t.Fatal(err)
		}
	}
	if err := ids.SetFieldRule(ctx, admin, "reviewer", "articles", "summary", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	editor, _ := tokenFor(t, ids, admin, "ed-r", "editor")
	reviewer, _ := tokenFor(t, ids, admin, "rv-r", "reviewer")

	check := func(name string, rec *httptest.ResponseRecorder, want int, mustHide bool) string {
		t.Helper()
		if rec.Code != want {
			t.Fatalf("%s = %d, want %d", name, rec.Code, want)
		}
		body := decode(t, rec)
		data, ok := body["data"].(map[string]any)
		if !ok {
			return ""
		}
		if _, leaked := data["summary"]; leaked && mustHide {
			t.Errorf("%s leaks the hidden summary field", name)
		}
		id, _ := body["id"].(string)
		return id
	}

	// The editor has no field rule, so the same response must still carry the summary.
	created := do(t, h, "POST", "/api/v1/articles", `{"title":"Draft","summary":"internal note"}`, editor)
	id := check("editor create", created, http.StatusCreated, false)
	if id == "" {
		t.Fatal("create returned no id")
	}
	if data := decode(t, created)["data"].(map[string]any); data["summary"] != "internal note" {
		t.Fatalf("editor create lost the summary it may see: %v", data["summary"])
	}
	check("reviewer create", do(t, h, "POST", "/api/v1/articles", `{"title":"Second"}`, reviewer), http.StatusCreated, true)
	check("reviewer update", do(t, h, "PUT", "/api/v1/articles/"+id, `{"title":"Renamed"}`, reviewer), http.StatusOK, true)
	check("reviewer publish", do(t, h, "POST", "/api/v1/articles/"+id+"/publish", "", reviewer), http.StatusOK, true)
	check("reviewer unpublish", do(t, h, "POST", "/api/v1/articles/"+id+"/unpublish", "", reviewer), http.StatusOK, true)
	check("reviewer discard", do(t, h, "POST", "/api/v1/articles/"+id+"/discard", "", reviewer), http.StatusOK, true)

	rev := do(t, h, "GET", "/api/v1/articles/"+id+"/revisions", "", reviewer)
	if rev.Code != http.StatusOK {
		t.Fatalf("reviewer revisions = %d", rev.Code)
	}
	for _, item := range decode(t, rev)["items"].([]any) {
		if _, leaked := item.(map[string]any)["data"].(map[string]any)["summary"]; leaked {
			t.Error("revision history leaks the hidden summary field")
		}
	}
}

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

const token = "test-admin-token"

func newServer(t *testing.T) http.Handler {
	t.Helper()
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	return NewHandler(svc, token)
}

func do(t *testing.T, h http.Handler, method, path, body, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("response is not JSON: %v; body=%s", err, rec.Body.String())
	}
	return out
}

func TestCreate_WithoutTheAdminTokenIsUnauthorised(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, "POST", "/api/v1/articles", `{"title":"Hi"}`, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestCreate_WithAWrongTokenIsUnauthorised(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, "POST", "/api/v1/articles", `{"title":"Hi"}`, "wrong")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestCreate_ReturnsTheNewDraft(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, "POST", "/api/v1/articles", `{"title":"Hello"}`, token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if body["published"] != false {
		t.Fatalf("published = %v, want false", body["published"])
	}
}

func TestCreate_ReportsEveryValidationProblem(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, "POST", "/api/v1/articles", `{"summary":"no title","colour":"red"}`, token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	body := decode(t, rec)
	fields, ok := body["fields"].([]any)
	if !ok || len(fields) != 2 {
		t.Fatalf("fields = %v, want two problems (title required, colour not defined)", body["fields"])
	}
}

func TestCreate_MalformedJSONIsBadRequest(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, "POST", "/api/v1/articles", `{"title":`, token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestCreate_UnknownTypeIsNotFound(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, "POST", "/api/v1/pages", `{"title":"Hi"}`, token)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestGet_PublicCallerCannotSeeADraft(t *testing.T) {
	h := newServer(t)
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Draft"}`, token))
	id := created["id"].(string)
	rec := do(t, h, "GET", "/api/v1/articles/"+id, "", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("public GET(draft) status = %d, want 404", rec.Code)
	}
}

func TestGet_AdminCallerSeesADraft(t *testing.T) {
	h := newServer(t)
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Draft"}`, token))
	id := created["id"].(string)
	rec := do(t, h, "GET", "/api/v1/articles/"+id, "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin GET(draft) status = %d, want 200", rec.Code)
	}
}

func TestPublish_MakesTheRecordVisibleToPublicReaders(t *testing.T) {
	h := newServer(t)
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Live"}`, token))
	id := created["id"].(string)
	if rec := do(t, h, "POST", "/api/v1/articles/"+id+"/publish", "", token); rec.Code != http.StatusOK {
		t.Fatalf("publish status = %d, want 200", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/v1/articles/"+id, "", ""); rec.Code != http.StatusOK {
		t.Fatalf("public GET after publish status = %d, want 200", rec.Code)
	}
}

func TestPublish_WithoutTheTokenIsUnauthorised(t *testing.T) {
	h := newServer(t)
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Live"}`, token))
	id := created["id"].(string)
	if rec := do(t, h, "POST", "/api/v1/articles/"+id+"/publish", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("publish without token status = %d, want 401", rec.Code)
	}
}

func TestList_PublicCallerSeesOnlyPublishedRecords(t *testing.T) {
	h := newServer(t)
	live := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Live"}`, token))
	do(t, h, "POST", "/api/v1/articles", `{"title":"Draft"}`, token)
	do(t, h, "POST", "/api/v1/articles/"+live["id"].(string)+"/publish", "", token)

	rec := do(t, h, "GET", "/api/v1/articles?pattern=all", "", "")
	items, _ := decode(t, rec)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("public list has %d items, want 1", len(items))
	}
	adminItems, _ := decode(t, do(t, h, "GET", "/api/v1/articles?pattern=all", "", token))["items"].([]any)
	if len(adminItems) != 2 {
		t.Fatalf("admin list has %d items, want 2", len(adminItems))
	}
}

func TestResponse_MatchesTheRecordContract(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, "POST", "/api/v1/articles", `{"title":"Hello","rating":4.5,"featured":true}`, token)
	got := decode(t, rec)

	raw, err := os.ReadFile("../../contracts/api/record.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if !sameShape(want, got) {
		var buf bytes.Buffer
		if err := json.Indent(&buf, rec.Body.Bytes(), "", "  "); err != nil {
			t.Fatalf("response is not JSON: %v", err)
		}
		t.Fatalf("response does not match contracts/api/record.example.json; got:\n%s", buf.String())
	}
}

// sameShape reports whether two decoded JSON values have the same keys, and the same
// JSON type at every position. The values themselves may differ.
func sameShape(want, got any) bool {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok || len(w) != len(g) {
			return false
		}
		for k, wv := range w {
			gv, ok := g[k]
			if !ok || !sameShape(wv, gv) {
				return false
			}
		}
		return true
	case []any:
		g, ok := got.([]any)
		return ok && (len(w) == 0 || len(g) == 0 || sameShape(w[0], g[0]))
	default:
		return reflect.TypeOf(want) == reflect.TypeOf(got)
	}
}

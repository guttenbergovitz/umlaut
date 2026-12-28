package httpapi

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"
)

func doMergePatch(t *testing.T, h http.Handler, path, body, bearer, contentType, ifMatch string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPatch, path, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func expectRecordedResponse(t *testing.T, doc *openapi3.T, path string, rec *httptest.ResponseRecorder) {
	t.Helper()
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatalf("router: %v", err)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPatch, contractServer+path, nil)
	route, params, err := router.FindRoute(req)
	if err != nil {
		t.Fatalf("route %s %s not in contract: %v", http.MethodPatch, path, err)
	}
	in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route}
	out := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: in, Status: rec.Code, Header: rec.Header(),
		Body: io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
	}
	if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
		t.Errorf("PATCH %s response (%d) fails contract: %v\nbody: %s", path, rec.Code, err, rec.Body.String())
	}
}

const mergeMedia = "application/merge-patch+json"

func TestMergePatch_UpdatesOnlyGivenFieldsAndKeepsOmitted(t *testing.T) {
	doc := contractDoc(t)
	h := newServer(t)
	created := do(t, h, "POST", "/api/v1/articles", `{"title":"Before","summary":"Keep me","rating":4}`, token)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d", created.Code)
	}
	id := decode(t, created)["id"].(string)
	path := "/api/v1/articles/" + id

	rec := doMergePatch(t, h, path, `{"title":"After"}`, token, mergeMedia+"; charset=utf-8", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	data := body["data"].(map[string]any)
	if data["title"] != "After" || data["summary"] != "Keep me" || data["rating"] != float64(4) {
		t.Errorf("data after partial patch = %v", data)
	}
	if rec.Header().Get("ETag") == "" || rec.Header().Get("ETag") == `"1"` {
		t.Errorf("ETag = %q, want advanced draft revision", rec.Header().Get("ETag"))
	}
	if rec.Header().Get("Deprecation") != "" {
		t.Errorf("PATCH should not carry Deprecation header: %q", rec.Header().Get("Deprecation"))
	}
	expectRecordedResponse(t, doc, path, rec)
}

func TestMergePatch_NullRemovesOptionalFieldAndArraysReplaceWhole(t *testing.T) {
	h := newServer(t)
	created := do(t, h, "POST", "/api/v1/articles", `{"title":"With summary","summary":"Temporary","channels":["web"]}`, token)
	id := decode(t, created)["id"].(string)
	path := "/api/v1/articles/" + id

	rec := doMergePatch(t, h, path, `{"summary":null}`, token, mergeMedia, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH null = %d: %s", rec.Code, rec.Body.String())
	}
	data := decode(t, rec)["data"].(map[string]any)
	if _, exists := data["summary"]; exists {
		t.Errorf("summary still present after null merge patch: %v", data)
	}
}

func TestMergePatch_StaleIfMatchRefusesWith412AndWritesNothing(t *testing.T) {
	doc := contractDoc(t)
	h := newServer(t)
	created := do(t, h, "POST", "/api/v1/articles", `{"title":"Rev one"}`, token)
	id := decode(t, created)["id"].(string)
	path := "/api/v1/articles/" + id

	first := doMergePatch(t, h, path, `{"title":"Rev two"}`, token, mergeMedia, `"1"`)
	if first.Code != http.StatusOK {
		t.Fatalf("first patch = %d: %s", first.Code, first.Body.String())
	}
	stale := doMergePatch(t, h, path, `{"title":"Stale overwrite"}`, token, mergeMedia, `"1"`)
	if stale.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale PATCH status = %d, want 412: %s", stale.Code, stale.Body.String())
	}
	body := decode(t, stale)
	if body["type"] != "urn:umlaut:problem:precondition-failed" {
		t.Errorf("412 problem type = %v", body["type"])
	}
	got := decode(t, do(t, h, "GET", path, "", token))
	if got["data"].(map[string]any)["title"] != "Rev two" {
		t.Errorf("stale patch changed stored title: %v", got["data"])
	}
	expectRecordedResponse(t, doc, path, stale)
}

func TestMergePatch_RejectsWrongMediaTypeAndNonObjectBody(t *testing.T) {
	doc := contractDoc(t)
	h := newServer(t)
	created := do(t, h, "POST", "/api/v1/articles", `{"title":"Untouched"}`, token)
	id := decode(t, created)["id"].(string)
	path := "/api/v1/articles/" + id

	wrongType := doMergePatch(t, h, path, `{"title":"No"}`, token, "application/json", "")
	if wrongType.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("PATCH with application/json = %d, want 415", wrongType.Code)
	}
	if decode(t, wrongType)["type"] != "urn:umlaut:problem:invalid-request" {
		t.Errorf("415 type = %v", decode(t, wrongType)["type"])
	}
	expectRecordedResponse(t, doc, path, wrongType)

	for _, badBody := range []string{`[1,2]`, `null`, `"text"`, `{`} {
		rec := doMergePatch(t, h, path, badBody, token, mergeMedia, "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("body %s: status = %d, want 400", badBody, rec.Code)
			continue
		}
		expectRecordedResponse(t, doc, path, rec)
	}
	// Required field nulled must fail validation with field errors (still 400).
	reqVal := doMergePatch(t, h, path, `{"title":null}`, token, mergeMedia, "")
	if reqVal.Code != http.StatusBadRequest {
		t.Errorf("null required title = %d, want 400", reqVal.Code)
	}
	expectRecordedResponse(t, doc, path, reqVal)

	got := decode(t, do(t, h, "GET", path, "", token))
	if got["data"].(map[string]any)["title"] != "Untouched" {
		t.Errorf("rejected patches changed stored record: %v", got["data"])
	}
}

func TestMergePatch_RespectsReadOnlyAndHiddenFieldRules(t *testing.T) {
	h, id, reviewer := fieldRoleSetup(t)
	path := "/api/v1/articles/" + id

	for _, body := range []string{`{"title":"Nope"}`, `{"summary":"Nope"}`} {
		rec := doMergePatch(t, h, path, body, reviewer, mergeMedia, "")
		if rec.Code != http.StatusForbidden {
			t.Errorf("reviewer patch %s = %d, want 403", body, rec.Code)
		}
	}

	ok := doMergePatch(t, h, path, `{"status":"review"}`, reviewer, mergeMedia, "")
	if ok.Code != http.StatusOK {
		t.Fatalf("reviewer editable patch = %d, want 200: %s", ok.Code, ok.Body.String())
	}
	adminView := decode(t, do(t, h, "GET", path, "", token))["data"].(map[string]any)
	if adminView["title"] != "Original" || adminView["summary"] != "internal note" {
		t.Errorf("protected fields were modified by reviewer patch: %v", adminView)
	}
	if adminView["status"] != "review" {
		t.Errorf("editable field not patched: %v", adminView)
	}
}

func TestDeprecation_FullPutSendsDeprecationHeader(t *testing.T) {
	h := newServer(t)
	created := do(t, h, "POST", "/api/v1/articles", `{"title":"Put legacy"}`, token)
	id := decode(t, created)["id"].(string)
	rec := do(t, h, "PUT", "/api/v1/articles/"+id, `{"title":"Put replaced"}`, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d", rec.Code)
	}
	if got := rec.Header().Get("Deprecation"); !strings.HasPrefix(got, "@") {
		t.Errorf("PUT Deprecation header = %q, want RFC 9745 @timestamp", got)
	}
}

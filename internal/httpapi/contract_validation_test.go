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

// contractServer is the server URL the contract declares; routes are matched with it.
const contractServer = "http://127.0.0.1:3000"

// contractDoc loads the OpenAPI 3.1 contract and checks that it is itself valid.
func contractDoc(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile("../../contracts/openapi.yaml")
	if err != nil {
		t.Fatalf("load contract: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("contract is invalid: %v", err)
	}
	return doc
}

// expectResponse sends one request and checks the response against the operation the contract
// describes for it: status, media type, and body schema (ADR 0021).
func expectResponse(t *testing.T, doc *openapi3.T, h http.Handler, method, path, body, bearer string) {
	t.Helper()
	rec := do(t, h, method, path, body, bearer)

	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatalf("build router from contract: %v", err)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, contractServer+path, nil)
	route, pathParams, err := router.FindRoute(req)
	if err != nil {
		t.Fatalf("%s %s is not in the contract: %v", method, path, err)
	}
	in := &openapi3filter.RequestValidationInput{Request: req, PathParams: pathParams, Route: route}
	out := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: in,
		Status:                 rec.Code,
		Header:                 rec.Header(),
		Body:                   io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
	}
	if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
		t.Errorf("%s %s answered %d %s, which the contract does not allow:\n%v\nbody: %s",
			method, path, rec.Code, rec.Header().Get("Content-Type"), err, rec.Body.String())
	}
}

func TestContract_ResponsesMatchTheDocument(t *testing.T) {
	doc := contractDoc(t)
	h := newServer(t)

	// A created record gives a real ID for the read route.
	created := do(t, h, "POST", "/api/v1/articles", `{"title":"Contract"}`, token)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d, want 201", created.Code)
	}
	id, _ := decode(t, created)["id"].(string)

	expectResponse(t, doc, h, "POST", "/api/v1/articles", `{"title":"Contract"}`, token)
	expectResponse(t, doc, h, "GET", "/api/v1/articles?pattern=all", "", "")
	expectResponse(t, doc, h, "GET", "/api/v1/articles/"+id, "", token)
	expectResponse(t, doc, h, "GET", "/api/v1/unknown-type", "", "")
}

func TestContract_ErrorsMatchTheDocument(t *testing.T) {
	doc := contractDoc(t)
	h := newServer(t)
	expectResponse(t, doc, h, "POST", "/api/v1/articles", `{}`, "")                 // 401
	expectResponse(t, doc, h, "POST", "/api/v1/articles", `{"summary":"x"}`, token) // 400, fields
	expectResponse(t, doc, h, "GET", "/api/v1/articles/missing-id", "", token)      // 404
}

// sampleValues fills the path parameters of a route with values that parse.
var sampleValues = map[string]string{
	"{type}": "articles", "{id}": "missing-id", "{seq}": "1", "{role}": "editor",
	"{action}": "read", "{field}": "title",
}

// Every route answers without a token, and each answer must be one the contract declares for
// that operation (status, media type and body). A route the contract does not describe, or an
// answer it does not allow, fails here.
//
// The full server (with identity) is used, so the routes that need it answer as they do in
// production. Each route is asked twice: without a token, and with the admin token.
func TestContract_EveryRouteAnswersAsDocumented(t *testing.T) {
	doc := contractDoc(t)
	h, _, _ := newAccessServer(t)
	for _, r := range (&handler{}).routes() {
		method, pattern, _ := strings.Cut(r.Pattern, " ")
		path := pattern
		for k, v := range sampleValues {
			path = strings.ReplaceAll(path, k, v)
		}
		body := ""
		if method == "POST" || method == "PUT" {
			body = "{}"
		}
		for _, bearer := range []string{"", token} {
			expectResponse(t, doc, h, method, path, body, bearer)
		}
	}
}

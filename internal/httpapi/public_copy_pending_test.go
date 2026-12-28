package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

type failingDeltaPublisher struct{ fail bool }

func (p *failingDeltaPublisher) Sync(_ context.Context, _ string, _ []content.Record) error {
	return nil
}

func (p *failingDeltaPublisher) ApplyDelta(_ context.Context, _ string, _ []content.DeltaChange) error {
	if p.fail {
		return errors.New("s3 unavailable")
	}
	return nil
}

func TestPublish_WhenPublicCopyFailsAnswers200WithPublicCopyPending(t *testing.T) {
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	pub := &failingDeltaPublisher{fail: true}
	svc.SetPublisher(pub)
	h := NewHandler(svc, token)
	doc := contractDoc(t)

	created := do(t, h, "POST", "/api/v1/articles", `{"title":"Public pending"}`, token)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d, body %s", created.Code, created.Body.String())
	}
	id, _ := decode(t, created)["id"].(string)
	path := "/api/v1/articles/" + id + "/publish"

	rec := do(t, h, "POST", path, "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("publish with failed public copy status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if body["published"] != true || body["public_copy_pending"] != true {
		t.Fatalf("body = %v, want published=true and public_copy_pending=true", body)
	}
	validatePublishResponse(t, doc, path, rec)

	pub.fail = false
	rec = do(t, h, "POST", path, "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("second publish = %d", rec.Code)
	}
	if got := decode(t, rec)["public_copy_pending"]; got != nil {
		t.Fatalf("public_copy_pending present after recovery: %v", got)
	}
}

func validatePublishResponse(t *testing.T, doc *openapi3.T, path string, rec *httptest.ResponseRecorder) {
	t.Helper()
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), "POST", contractServer+path, nil)
	route, pathParams, err := router.FindRoute(req)
	if err != nil {
		t.Fatalf("publish route not in contract: %v", err)
	}
	out := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, PathParams: pathParams, Route: route},
		Status:                 rec.Code,
		Header:                 rec.Header(),
		Body:                   io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
	}
	if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
		t.Fatalf("response violates OpenAPI contract: %v\nbody: %s", err, rec.Body.String())
	}
}

package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestScheduleAPI_PutGetDeleteAndVersionConflictMatchOpenAPI(t *testing.T) {
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	h := NewHandler(svc, token)
	doc := contractDoc(t)

	created := do(t, h, "POST", "/api/v1/articles", `{"title":"Scheduled via API"}`, token)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	id, _ := decode(t, created)["id"].(string)
	basePath := "/api/v1/articles/" + id + "/schedule"
	pubAt := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)

	// Initially GET has no schedule key.
	get1 := do(t, h, "GET", "/api/v1/articles/"+id, "", token)
	if v, exists := decode(t, get1)["schedule"]; exists {
		t.Fatalf("unscheduled record has schedule field: %v", v)
	}

	putBody := fmt.Sprintf(`{"publish_at":%q,"schedule_version":0}`, pubAt)
	putReq := httptest.NewRequestWithContext(t.Context(), "PUT", contractServer+basePath, bytes.NewBufferString(putBody))
	putReq.Header.Set("Content-Type", "application/json")
	putReq.Header.Set("Authorization", "Bearer "+token)
	putRec := httptest.NewRecorder()
	h.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT schedule = %d %s", putRec.Code, putRec.Body.String())
	}
	validateScheduleOp(t, doc, "PUT", basePath, putReq.Header, putRec)
	putBodyMap := decode(t, putRec)
	schObj, ok := putBodyMap["schedule"].(map[string]any)
	if !ok {
		t.Fatalf("response lacks schedule object: %v", putBodyMap)
	}
	if schObj["publish_at"] != pubAt || schObj["pinned_revision"] == nil || schObj["schedule_version"] == nil {
		t.Fatalf("unexpected schedule body: %+v", schObj)
	}
	ver := int64(schObj["schedule_version"].(float64))

	// Stale schedule_version answers 412 precondition-failed.
	staleBody := fmt.Sprintf(`{"publish_at":%q,"schedule_version":%d}`, pubAt, 0)
	staleReq := httptest.NewRequestWithContext(t.Context(), "PUT", contractServer+basePath, bytes.NewBufferString(staleBody))
	staleReq.Header.Set("Content-Type", "application/json")
	staleReq.Header.Set("Authorization", "Bearer "+token)
	staleRec := httptest.NewRecorder()
	h.ServeHTTP(staleRec, staleReq)
	if staleRec.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale PUT schedule = %d, want 412 (%s)", staleRec.Code, staleRec.Body.String())
	}
	validateScheduleOp(t, doc, "PUT", basePath, staleReq.Header, staleRec)
	if !stringsContains(staleRec.Body.String(), "precondition-failed") {
		t.Fatalf("412 problem type = %s", staleRec.Body.String())
	}

	// Delete with current schedule_version clears deadlines; response matches OpenAPI.
	delPath := fmt.Sprintf("%s?schedule_version=%d", basePath, ver)
	delReq := httptest.NewRequestWithContext(t.Context(), "DELETE", contractServer+delPath, nil)
	delReq.Header.Set("Authorization", "Bearer "+token)
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE schedule = %d %s", delRec.Code, delRec.Body.String())
	}
	validateScheduleOp(t, doc, "DELETE", delPath, delReq.Header, delRec)
	if v, exists := decode(t, delRec)["schedule"]; exists {
		t.Fatalf("cleared schedule still present in JSON: %v", v)
	}

	// Invalid schedule with neither deadline value answers 400 and matches OpenAPI.
	badBody := `{"publish_at":null}`
	badReq := httptest.NewRequestWithContext(t.Context(), "PUT", contractServer+basePath, bytes.NewBufferString(badBody))
	badReq.Header.Set("Content-Type", "application/json")
	badReq.Header.Set("Authorization", "Bearer "+token)
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("empty schedule PUT = %d, want 400", badRec.Code)
	}
	validateScheduleOp(t, doc, "PUT", basePath, badReq.Header, badRec)
}

func validateScheduleOp(t *testing.T, doc *openapi3.T, method, path string, hdr http.Header, rec *httptest.ResponseRecorder) {
	t.Helper()
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, contractServer+path, nil)
	for k, vs := range hdr {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	route, pathParams, err := router.FindRoute(req)
	if err != nil {
		t.Fatalf("%s %s route not found in contract: %v", method, path, err)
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

func stringsContains(s, sub string) bool {
	return bytes.Contains([]byte(s), []byte(sub))
}

package forms_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/guttenbergovitz/umlaut/internal/forms"
)

const origin = "https://site.example"

func exampleSet(t *testing.T) *forms.Set {
	t.Helper()
	raw, err := os.ReadFile("../../contracts/forms.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	set, err := forms.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// call sends one request and checks the answer against contracts/openapi.yaml.
func call(t *testing.T, h http.Handler, method, path, body string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if method == http.MethodOptions {
		return rec
	}
	doc, err := openapi3.NewLoader().LoadFromFile("../../contracts/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	probe := httptest.NewRequestWithContext(t.Context(), method, "http://127.0.0.1:3000"+path, nil)
	route, params, err := router.FindRoute(probe)
	if err != nil {
		t.Fatalf("%s %s is not in the contract: %v", method, path, err)
	}
	out := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: probe, PathParams: params, Route: route},
		Status:                 rec.Code, Header: rec.Header(),
	}
	out.SetBodyBytes(rec.Body.Bytes())
	if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
		t.Errorf("%s %s answer does not match the contract: %v", method, path, err)
	}
	return rec
}

const submit = "/api/v1/forms/contact/submissions"

func TestSubmission_IsValidatedAndStored(t *testing.T) {
	store := forms.NewMemoryStore()
	h := forms.Handler(exampleSet(t), store, forms.Options{Origins: []string{origin}})

	def := call(t, h, "GET", "/api/v1/forms/contact", "")
	if def.Code != 200 || !strings.Contains(def.Body.String(), `"honeypot":"_hp"`) || !strings.Contains(def.Body.String(), `"name":"name"`) {
		t.Fatalf("definition = %d %s", def.Code, def.Body)
	}
	bad := call(t, h, "POST", submit, `{"name":"  ","email":"nope","body":"hi","consent":false,"admin":true}`)
	for _, want := range []string{`"name"`, `"email"`, `"consent"`, `"admin"`} {
		if bad.Code != 400 || !strings.Contains(bad.Body.String(), `"field":`+want) {
			t.Errorf("bad submission = %d, no error for %s: %s", bad.Code, want, bad.Body)
		}
	}
	good := `{"name":"Ada","email":"ada@example.org","body":"Hello","consent":true,"_hp":""}`
	got := call(t, h, "POST", submit, good, "Origin", origin)
	if got.Code != 201 || !strings.Contains(got.Body.String(), "We will answer soon") || got.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("submission = %d %s %v", got.Code, got.Body, got.Header())
	}
	bot := call(t, h, "POST", submit, `{"name":"Bot","email":"b@example.org","body":"x","consent":true,"_hp":"gotcha"}`)
	list, err := store.List(context.Background(), "contact")
	if bot.Code != 201 || err != nil || len(list) != 1 || list[0].Data["name"] != "Ada" {
		t.Fatalf("stored = %v %v (bot answered %d)", list, err, bot.Code)
	}
}

func TestSubmission_IsRefusedFromElsewhere(t *testing.T) {
	h := forms.Handler(exampleSet(t), forms.NewMemoryStore(), forms.Options{Origins: []string{origin}})
	if got := call(t, h, "POST", submit, `{}`, "Origin", "https://evil.example"); got.Code != 403 {
		t.Errorf("foreign origin = %d", got.Code)
	}
	if got := call(t, h, "POST", submit, `name=x`, "Content-Type", "application/x-www-form-urlencoded"); got.Code != 415 {
		t.Errorf("plain form post = %d", got.Code)
	}
	if got := call(t, h, "POST", submit, `{"body":"`+strings.Repeat("a", 70<<10)+`"}`); got.Code != 413 {
		t.Errorf("huge body = %d", got.Code)
	}
	pre := call(t, h, "OPTIONS", submit, "", "Origin", origin)
	if pre.Code != 204 || pre.Header().Get("Access-Control-Allow-Headers") != "Content-Type" {
		t.Errorf("preflight = %d %v", pre.Code, pre.Header())
	}
	if got := call(t, h, "GET", "/api/v1/forms/none", ""); got.Code != 404 {
		t.Errorf("unknown form = %d", got.Code)
	}
}

func TestSubmission_IsRateLimitedAndOldOnesAreRemoved(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	store := forms.NewMemoryStore()
	h := forms.Handler(exampleSet(t), store, forms.Options{Now: func() time.Time { return now }})
	good := `{"name":"Ada","email":"ada@example.org","body":"Hello","consent":true}`
	if got := call(t, h, "POST", submit, good); got.Code != 201 {
		t.Fatalf("first = %d", got.Code)
	}
	now = now.AddDate(0, 0, 91)
	var last *httptest.ResponseRecorder
	for range 10 {
		last = call(t, h, "POST", submit, good)
	}
	if last.Code != 429 || last.Header().Get("Retry-After") == "" {
		t.Errorf("eleventh in the window = %d", last.Code)
	}
	list, _ := store.List(context.Background(), "contact")
	if len(list) != 9 {
		t.Errorf("kept %d, want the 9 new ones without the 91 day old one", len(list))
	}
}

func TestLoad_RefusesWhatAFormCannotHold(t *testing.T) {
	for name, src := range map[string]string{
		"no retention":   "forms:\n  a:\n    fields:\n      n: {type: text}\n",
		"no fields":      "forms:\n  a:\n    retention_days: 1\n",
		"relation":       "forms:\n  a:\n    retention_days: 1\n    fields:\n      n: {type: relation, to: a}\n",
		"rich text":      "forms:\n  a:\n    retention_days: 1\n    fields:\n      n: {type: richtext}\n",
		"unknown key":    "forms:\n  a:\n    retention_days: 1\n    send_to: x\n    fields:\n      n: {type: text}\n",
		"bad field name": "forms:\n  a:\n    retention_days: 1\n    fields:\n      _hp: {type: text}\n",
	} {
		if _, err := forms.Load([]byte(src)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

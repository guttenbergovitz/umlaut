package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOriginSecretMiddleware_RejectsDirectFunctionURLWithoutSecretAndStripsHeaderOnSuccess(t *testing.T) {
	const secret = "origin-verify-secret-123"
	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Header.Get("X-Umlaut-Origin-Secret") != "" {
			t.Error("origin secret header leaked past middleware to app handler")
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"remote": r.RemoteAddr, "tls": boolStr(r.TLS != nil)})
	})
	h := behindFunctionURLWithSecret(secret, inner)

	// 1. Missing header -> 403 and inner handler never runs.
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin/", nil)
	req.Header.Set("X-Amzn-Request-Context", `{"http":{"sourceIp":"203.0.113.7"}}`)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || called {
		t.Fatalf("missing origin secret: code=%d called=%v, want 403 and not called", rec.Code, called)
	}

	// 2. Wrong header -> 403.
	wrong := httptest.NewRecorder()
	reqWrong := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin/", nil)
	reqWrong.Header.Set("X-Umlaut-Origin-Secret", "wrong")
	h.ServeHTTP(wrong, reqWrong)
	if wrong.Code != http.StatusForbidden || called {
		t.Fatalf("wrong origin secret: code=%d called=%v, want 403", wrong.Code, called)
	}

	// 3. Correct header -> 200, request context IP honoured and TLS marked HTTPS.
	okRec := httptest.NewRecorder()
	reqOK := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin/", nil)
	reqOK.Header.Set("X-Umlaut-Origin-Secret", secret)
	reqOK.Header.Set("X-Amzn-Request-Context", `{"http":{"sourceIp":"203.0.113.7"}}`)
	h.ServeHTTP(okRec, reqOK)
	if okRec.Code != http.StatusOK || !called || !strings.Contains(okRec.Body.String(), `"remote":"203.0.113.7"`) || !strings.Contains(okRec.Body.String(), `"tls":"true"`) {
		t.Fatalf("valid origin secret: code=%d body=%s", okRec.Code, okRec.Body.String())
	}
}

func TestServeOnLambda_PublicFormsRequireOptInAndOrigins(t *testing.T) {
	dir := t.TempDir()
	formsPath := filepath.Join(dir, "forms.yaml")
	formsYAML := `forms:
  contact:
    retention_days: 30
    fields:
      name: {type: text}
`
	if err := os.WriteFile(formsPath, []byte(formsYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	baseEnv := func(key string) string {
		switch key {
		case "UMLAUT_ADMIN_TOKEN":
			return strongToken
		case "AWS_LAMBDA_FUNCTION_NAME":
			return "umlaut-test-function"
		case "UMLAUT_ORIGIN_SECRET":
			return "origin-secret-for-lambda-tests"
		}
		return ""
	}
	getForms := func(h http.Handler) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/forms/contact", nil)
		req.Header.Set("Authorization", "Bearer "+strongToken)
		req.Header.Set("X-Umlaut-Origin-Secret", "origin-secret-for-lambda-tests")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Without explicit opt-in or FormsOrigins, /api/v1/forms/... is not exposed on Lambda.
	_, h, cleanup, err := buildServer([]string{"--schema", "../../contracts/content-types.example.yaml", "--forms", formsPath}, baseEnv)
	if err != nil {
		t.Fatal(err)
	}
	if rec := getForms(h); rec.Code == http.StatusOK {
		t.Fatalf("public forms exposed on Lambda without opt-in: 200")
	}
	cleanup()

	// With opt-in and FormsOrigins, forms routes are mounted.
	envOn := func(k string) string {
		switch k {
		case "UMLAUT_PUBLIC_FORMS_ENABLED":
			return "true"
		case "UMLAUT_FORMS_ORIGINS":
			return "https://site.example.com"
		}
		return baseEnv(k)
	}
	_, h2, cleanup2, err := buildServer([]string{"--schema", "../../contracts/content-types.example.yaml", "--forms", formsPath}, envOn)
	if err != nil {
		t.Fatal(err)
	}
	if rec := getForms(h2); rec.Code != http.StatusOK {
		t.Fatalf("public forms not mounted on Lambda with opt-in + origins: got %d body=%s", rec.Code, rec.Body.String())
	}
	cleanup2()
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func TestNewMailer_SESRegionSelectsSESAndValidatesFrom(t *testing.T) {
	if _, err := newMailer(func(k string) string {
		if k == "UMLAUT_SES_REGION" {
			return "eu-central-1"
		}
		return ""
	}); err == nil {
		t.Fatal("SES region without UMLAUT_SMTP_FROM must fail")
	}
	m, err := newMailer(func(k string) string {
		switch k {
		case "UMLAUT_SES_REGION":
			return "eu-central-1"
		case "UMLAUT_SMTP_FROM":
			return "mailer@example.org"
		}
		return ""
	})
	if err != nil || m == nil {
		t.Fatalf("newMailer SES = (%v, %v)", m, err)
	}
	// With neither set returns nil.
	mNil, err := newMailer(func(string) string { return "" })
	if err != nil || mNil != nil {
		t.Fatalf("newMailer empty = (%v, %v), want nil, nil", mNil, err)
	}
}

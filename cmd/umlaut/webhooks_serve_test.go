package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

func TestBuildApp_DeliversSignedWebhookOnPublishOutsideCommitAndServesHistoryPage(t *testing.T) {
	var mu sync.Mutex
	var bodies [][]byte
	var sigs []string
	notifyCh := make(chan struct{}, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, b)
		sigs = append(sigs, r.Header.Get(webhook.SignatureHeader))
		mu.Unlock()
		notifyCh <- struct{}{}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	dir := t.TempDir()
	whPath := filepath.Join(dir, "webhooks.yaml")
	yamlDoc := "webhooks:\n  - name: rebuild\n    url: " + srv.URL + "\n    secret: wh-test-secret-123\n"
	if err := os.WriteFile(whPath, []byte(yamlDoc), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(key string) string {
		if key == "UMLAUT_ADMIN_TOKEN" {
			return strongToken
		}
		return ""
	}
	a, err := buildApp([]string{
		"--schema", "../../contracts/content-types.example.yaml",
		"--webhooks", whPath,
		"--snapshot-dir", filepath.Join(dir, "snap"),
	}, env)
	if err != nil {
		t.Fatalf("buildApp: %v", err)
	}
	defer a.cleanup()

	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
		ctype := "application/json"
		if method == http.MethodPatch {
			ctype = "application/merge-patch+json"
		}
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+strongToken)
		rec := httptest.NewRecorder()
		a.handler.ServeHTTP(rec, req)
		return rec
	}

	created := call(http.MethodPost, "/api/v1/articles", `{"title":"Notify me"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	var createdBody map[string]any
	_ = json.Unmarshal(created.Body.Bytes(), &createdBody)
	id := createdBody["id"].(string)

	// Draft update must not emit a webhook.
	updated := call(http.MethodPatch, "/api/v1/articles/"+id, `{"title":"Draft edit"}`)
	if updated.Code != http.StatusOK {
		t.Fatalf("update = %d %s", updated.Code, updated.Body.String())
	}
	select {
	case <-notifyCh:
		t.Fatal("draft update emitted a webhook")
	case <-time.After(200 * time.Millisecond):
	}

	pub := call(http.MethodPost, "/api/v1/articles/"+id+"/publish", "")
	if pub.Code != http.StatusOK {
		t.Fatalf("publish = %d %s", pub.Code, pub.Body.String())
	}
	select {
	case <-notifyCh:
	case <-time.After(5 * time.Second):
		t.Fatal("publish webhook did not arrive")
	}
	// Give any erroneous duplicate delivery a brief chance to surface.
	select {
	case <-notifyCh:
		t.Fatal("received a duplicate webhook for one publish")
	case <-time.After(100 * time.Millisecond):
	}

	mu.Lock()
	if len(bodies) != 1 || sigs[0] != webhook.Sign("wh-test-secret-123", bodies[0]) {
		t.Fatalf("got %d bodies or wrong signature", len(bodies))
	}
	var payload webhook.Payload
	if err := json.Unmarshal(bodies[0], &payload); err != nil {
		t.Fatal(err)
	}
	mu.Unlock()
	if payload.Event != "record.published" || payload.ID != id || payload.Type != "articles" {
		t.Fatalf("unexpected webhook payload: %+v", payload)
	}

	// The admin history page is mounted behind session auth.
	anon := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/webhooks", nil)
	a.handler.ServeHTTP(anon, req)
	if anon.Code == http.StatusOK || anon.Code == http.StatusNotFound {
		t.Fatalf("GET /admin/webhooks anonymous = %d, want auth redirect", anon.Code)
	}
}

func TestBuildApp_RefusesInvalidWebhooksConfig(t *testing.T) {
	dir := t.TempDir()
	whPath := filepath.Join(dir, "webhooks.yaml")
	_ = os.WriteFile(whPath, []byte("webhooks:\n  - name: bad\n    url: http://external.example.com/h\n    secret: s\n"), 0o600)
	env := func(key string) string {
		if key == "UMLAUT_ADMIN_TOKEN" {
			return strongToken
		}
		return ""
	}
	if _, err := buildApp([]string{"--schema", "../../contracts/content-types.example.yaml", "--webhooks", whPath}, env); err == nil {
		t.Fatal("buildApp accepted insecure non-loopback http webhook URL")
	}
}

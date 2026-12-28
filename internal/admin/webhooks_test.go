package admin_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

func TestWebhooksPage_ShowsRedactedHistoryToAdminsOnlyWithoutURLsOrSecrets(t *testing.T) {
	e := newEnv(t)
	if _, err := e.ids.CreateUser(context.Background(), e.root, "editor", password, "editor"); err != nil {
		t.Fatal(err)
	}
	hist := webhook.NewMemoryHistory()
	ctx := context.Background()
	_ = hist.RecordDelivery(ctx, webhook.Delivery{
		ID: webhook.NewDeliveryID(time.Now()), At: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC),
		Webhook: "astro-rebuild", Event: content.ChangePublished, Status: webhook.StatusDelivered, Attempts: 1,
	})
	_ = hist.RecordDelivery(ctx, webhook.Delivery{
		ID: webhook.NewDeliveryID(time.Now().Add(time.Second)), At: time.Date(2026, 12, 28, 12, 1, 0, 0, time.UTC),
		Webhook: "cache-purge", Event: content.ChangeRemoved, Status: webhook.StatusFailed, Attempts: 4,
		LastError: `receiver returned HTTP 503 [url]`,
	})
	e.h = admin.New(e.ids, e.svc, nil, admin.WithWebhooks(hist))

	rootCookie := signIn(t, e, "root")
	got := e.do(t, "GET", "/admin/webhooks", nil, rootCookie)
	if got.Code != http.StatusOK {
		t.Fatalf("GET /admin/webhooks = %d, want 200", got.Code)
	}
	body := got.Body.String()
	for _, want := range []string{"astro-rebuild", "cache-purge", content.ChangePublished, webhook.StatusFailed} {
		if !strings.Contains(body, want) {
			t.Errorf("webhooks page missing %q", want)
		}
	}
	if strings.Contains(body, "http://ci.example.com") || strings.Contains(body, "method=\"post\"") && strings.Contains(strings.ToLower(body), "replay") {
		t.Errorf("webhooks page must not contain target URLs or replay forms")
	}

	// Link appears in the administration navigation of an administrator.
	if !strings.Contains(e.do(t, "GET", "/admin/audit", nil, rootCookie).Body.String(), "/admin/webhooks") {
		t.Error("admin sidebar lacks link to /admin/webhooks")
	}

	editorCookie := signIn(t, e, "editor")
	if got := e.do(t, "GET", "/admin/webhooks", nil, editorCookie); got.Code != http.StatusForbidden {
		t.Fatalf("editor GET /admin/webhooks = %d, want 403", got.Code)
	}
	if strings.Contains(e.do(t, "GET", "/admin/audit", nil, editorCookie).Body.String(), "/admin/webhooks") {
		t.Error("non-admin sidebar links to /admin/webhooks")
	}
	if got := e.do(t, "GET", "/admin/webhooks", nil, nil); got.Code == http.StatusOK {
		t.Fatalf("anonymous GET /admin/webhooks = %d, want redirect to sign-in", got.Code)
	}
}

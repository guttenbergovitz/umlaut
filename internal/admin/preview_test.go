package admin_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
)

const previewTestSecret = "0123456789abcdef0123456789abcdef-preview"

func TestPreviewLink_ShownOnDraftsOnly(t *testing.T) {
	e := newEnv(t)
	e.h = admin.New(e.ids, e.svc, nil, admin.WithPreview([]byte(previewTestSecret)))
	cookie := signIn(t, e, "root")
	rec, err := e.svc.Create(context.Background(), "articles", map[string]any{"title": "Draft"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/articles/" + rec.ID

	page := e.do(t, "GET", path, nil, cookie)
	if page.Code != http.StatusOK {
		t.Fatalf("editor page = %d, want 200", page.Code)
	}
	want := `href="/api/v1/articles/` + rec.ID + `/preview?token=`
	if !strings.Contains(page.Body.String(), want) {
		t.Fatalf("draft editor has no preview link %q", want)
	}

	if _, err := e.svc.Publish(context.Background(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if live := e.do(t, "GET", path, nil, cookie); strings.Contains(live.Body.String(), "preview-link") {
		t.Fatal("published record still shows a preview link")
	}
}

func TestPreviewLink_OffWithoutASecret(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	rec, err := e.svc.Create(context.Background(), "articles", map[string]any{"title": "Draft"})
	if err != nil {
		t.Fatal(err)
	}
	if page := e.do(t, "GET", "/admin/articles/"+rec.ID, nil, cookie); strings.Contains(page.Body.String(), "preview-link") {
		t.Fatal("editor shows a preview link without a secret")
	}
}

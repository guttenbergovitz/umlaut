package admin_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/media"
)

func TestInlineMedia_UploadPickAndPublishTogether(t *testing.T) {
	e := newEnvModel(t, `collections:
  articles:
    label: title
    fields:
      title: {type: text}
      hero: {type: image}
`)
	m := media.New(e.svc, media.DiskStore{Dir: t.TempDir()}, 1<<20)
	e.h = admin.New(e.ids, e.svc, nil, admin.WithMedia(m))
	cookie := signIn(t, e, "root")
	ctx := context.Background()

	form := e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String()
	if !strings.Contains(form, "data-media-drawer-file") {
		t.Fatal("the editor page has no media drawer")
	}
	csrf := csrfFrom(t, form)

	// The drawer's upload asks for JSON.
	sent := func(name string, file []byte) (int, map[string]string) {
		t.Helper()
		rec := uploadJSON(t, e, cookie, map[string]string{"csrf_token": csrf}, name, file)
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("answer is not JSON: %d %s", rec.Code, rec.Body.String())
		}
		return rec.Code, body
	}
	if code, body := sent("notes.txt", []byte("plain text")); code != http.StatusUnprocessableEntity || body["error"] == "" {
		t.Fatalf("refused upload = %d %v", code, body)
	}
	code, up := sent("cat.png", pngFile(t))
	if code != http.StatusCreated || up["id"] == "" || !strings.HasSuffix(up["label"], "(draft)") {
		t.Fatalf("upload = %d %v", code, up)
	}

	options := func(q string) string {
		return e.do(t, "GET", "/admin/media/options?q="+url.QueryEscape(q), nil, cookie).Body.String()
	}
	if !strings.Contains(options("CAT"), up["id"]) || strings.Contains(options("dog"), up["id"]) {
		t.Fatalf("search by name does not filter: %s / %s", options("CAT"), options("dog"))
	}

	art, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Launch", "hero": up["id"]})
	if err != nil {
		t.Fatal(err)
	}
	page := e.do(t, "GET", "/admin/articles/"+art.ID, nil, cookie).Body.String()
	if !strings.Contains(page, `name="publish_media"`) || !strings.Contains(page, "cat.png") {
		t.Fatal("publishing does not offer the draft file")
	}
	post := url.Values{"csrf_token": {csrfFrom(t, page)}, "publish_media": {"1"}}
	if got := e.do(t, "POST", "/admin/articles/"+art.ID+"/publish", post, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("publish = %d %s", got.Code, got.Body.String())
	}
	file, err := e.svc.Get(ctx, "media", up["id"], false)
	if err != nil || !file.Published {
		t.Fatalf("file published = %v, err = %v", file.Published, err)
	}
}

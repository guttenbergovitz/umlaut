package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/preview"
)

func TestConsumerPreview_OpensTheSiteWithAFreshToken(t *testing.T) {
	e := newEnvModel(t, `locales:
  default: en
  supported: [en, pl]
collections:
  articles:
    label: title
    localisation: {mode: fields}
    preview_url: "https://site.example/p?t={token}&type={type}&id={id}&l={locale}"
    fields:
      title: {type: text, localized: true}
  pages:
    fields:
      title: {type: text}
`)
	secret := []byte(strings.Repeat("s", 32))
	e.h = admin.New(e.ids, e.svc, nil, admin.WithPreview(secret), admin.WithPreviewURL("https://fallback.example/?t={token}&id={id}"))
	cookie := signIn(t, e, "root")
	ctx := context.Background()
	art, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Draft"})
	if err != nil {
		t.Fatal(err)
	}
	link := "/admin/records/" + art.ID + "/site-preview"
	if body := e.do(t, "GET", "/admin/articles/"+art.ID, nil, cookie).Body.String(); !strings.Contains(body, `href="`+link+`"`) {
		t.Fatal("the editor does not link to the site preview")
	}

	follow := func(path string) *url.URL {
		t.Helper()
		rec := e.do(t, "GET", path, nil, cookie)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("GET %s = %d %v", path, rec.Code, rec.Header())
		}
		to, perr := url.Parse(rec.Header().Get("Location"))
		if perr != nil {
			t.Fatal(perr)
		}
		return to
	}
	to := follow(link + "?locale=pl")
	if to.Host != "site.example" || to.Query().Get("id") != art.ID || to.Query().Get("type") != "articles" || to.Query().Get("l") != "pl" {
		t.Fatalf("redirect = %s", to)
	}
	typ, id, err := preview.Verify(secret, to.Query().Get("t"), time.Now())
	if err != nil || typ != "articles" || id != art.ID {
		t.Fatalf("token = %s %s %v", typ, id, err)
	}
	// A locale the type is not translated into is not passed on to the site.
	if got := follow(link + "?locale=%26x%3D1").Query().Get("l"); got != "" {
		t.Fatalf("locale = %q, want none", got)
	}

	page, err := e.svc.Create(ctx, "pages", map[string]any{"title": "P"})
	if err != nil {
		t.Fatal(err)
	}
	if host := follow("/admin/records/" + page.ID + "/site-preview").Host; host != "fallback.example" {
		t.Fatalf("fallback host = %s", host)
	}
	if got := e.do(t, "GET", link, nil, nil); got.Code == http.StatusSeeOther && strings.Contains(got.Header().Get("Location"), "site.example") {
		t.Fatal("a visitor without a session got a preview token")
	}
}

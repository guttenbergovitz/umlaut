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

func TestPublish_SavesWhatIsOnScreenFirst(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	csrf := publishPage(t, e, cookie, id)
	page := e.do(t, "GET", "/admin/articles/"+id, nil, cookie).Body.String()
	if !strings.Contains(page, `name="then" value="publish"`) {
		t.Fatal("the publish button does not submit the record form")
	}
	for _, title := range []string{"Typed, not saved", "Edited after publishing"} {
		got := e.do(t, "POST", "/admin/articles/"+id, url.Values{"csrf_token": {csrf}, "title": {title}, "then": {"publish"}}, cookie)
		if got.Code != http.StatusSeeOther {
			t.Fatalf("save and publish = %d %s", got.Code, got.Body.String())
		}
		rec, err := e.svc.Get(context.Background(), "articles", id, false)
		if err != nil || !rec.Published || rec.Live["title"] != title {
			t.Fatalf("public = %v %v, want %q", rec.Live, err, title)
		}
	}
}

// A picture chosen since the page was rendered was never offered for publishing, so the record is
// saved and held back rather than published with a file the public cannot see.
func TestPublish_HoldsBackForANewDraftFile(t *testing.T) {
	e := newEnvModel(t, `collections:
  articles:
    label: title
    fields:
      title: {type: text}
      hero: {type: image}
`)
	e.h = admin.New(e.ids, e.svc, nil, admin.WithMedia(media.New(e.svc, media.DiskStore{Dir: t.TempDir()}, 1<<20)))
	cookie := signIn(t, e, "root")
	ctx := context.Background()
	csrfPage := e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String()
	up := uploadJSON(t, e, cookie, map[string]string{"csrf_token": csrfFrom(t, csrfPage)}, "pic.png", pngFile(t))
	var pic struct{ ID string }
	if err := json.Unmarshal(up.Body.Bytes(), &pic); err != nil || pic.ID == "" {
		t.Fatalf("upload = %d %s", up.Code, up.Body.String())
	}
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": "T"})
	if err != nil {
		t.Fatal(err)
	}
	csrf := publishPage(t, e, cookie, rec.ID)
	form := url.Values{"csrf_token": {csrf}, "title": {"T"}, "hero": {pic.ID}, "then": {"publish"}}
	got := e.do(t, "POST", "/admin/articles/"+rec.ID, form, cookie)
	if loc := got.Header().Get("Location"); got.Code != http.StatusSeeOther || !strings.Contains(loc, "held=media") {
		t.Fatalf("= %d %q, want held back", got.Code, loc)
	}
	saved, err := e.svc.Get(ctx, "articles", rec.ID, false)
	if err != nil || saved.Published || saved.Data["hero"] != pic.ID {
		t.Fatalf("saved = %+v %v", saved.Data, err)
	}
	form.Set("media_offered", pic.ID)
	form.Set("publish_media", "1")
	e.do(t, "POST", "/admin/articles/"+rec.ID, form, cookie)
	for typ, id := range map[string]string{"articles": rec.ID, "media": pic.ID} {
		if r, err := e.svc.Get(ctx, typ, id, false); err != nil || !r.Published {
			t.Errorf("%s not published: %v", typ, err)
		}
	}
}

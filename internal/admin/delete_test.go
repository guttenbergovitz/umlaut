package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestDelete_RemovesTheRecordAndGoesToTheList(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	csrf := publishPage(t, e, cookie, id)
	got := e.do(t, "POST", "/admin/articles/"+id+"/delete", url.Values{"csrf_token": {csrf}}, cookie)
	if got.Code != http.StatusSeeOther || got.Header().Get("Location") != "/admin/articles" {
		t.Fatalf("delete = %d to %q, want 303 to the list", got.Code, got.Header().Get("Location"))
	}
	if _, err := e.svc.Get(context.Background(), "articles", id, false); err == nil {
		t.Fatal("record still exists after delete")
	}
}

func TestDelete_BlockedByAReferenceShowsTheBlocker(t *testing.T) {
	ids := identitytest.Service(memory.New())
	root, err := ids.Bootstrap(context.Background(), "root", password)
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load([]byte(`collections:
  authors:
    fields:
      name: {type: text}
  articles:
    label: title
    fields:
      title: {type: text}
      author: {type: relation, to: authors}
`))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	e := env{h: admin.New(ids, svc, nil), ids: ids, svc: svc, root: root}
	author, err := svc.Create(context.Background(), "authors", map[string]any{"name": "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Create(context.Background(), "articles", map[string]any{"title": "Notes", "author": author.ID}); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/authors/"+author.ID, nil, cookie).Body.String())
	got := e.do(t, "POST", "/admin/authors/"+author.ID+"/delete", url.Values{"csrf_token": {csrf}}, cookie)
	if got.Code != http.StatusConflict {
		t.Fatalf("delete of referenced author = %d, want 409", got.Code)
	}
	if !strings.Contains(got.Body.String(), "articles") || !strings.Contains(got.Body.String(), "author") {
		t.Errorf("blocker does not name the referencing record and field: %s", got.Body.String())
	}
	if _, err = svc.Get(context.Background(), "authors", author.ID, false); err != nil {
		t.Fatal("referenced author was deleted anyway")
	}
}

func TestDelete_WithoutRightIsForbidden(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "keeper", "Keeper", ""); err != nil {
		t.Fatal(err)
	}
	for _, act := range []identity.Action{identity.ActionRead, identity.ActionUpdate} {
		if err := e.ids.SetGrant(ctx, e.root, "keeper", "articles", act, identity.ScopeAll); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "kp1", password, "keeper"); err != nil {
		t.Fatal(err)
	}
	id := draftID(t, e)
	cookie := signIn(t, e, "kp1")
	csrf := publishPage(t, e, cookie, id)
	if got := e.do(t, "POST", "/admin/articles/"+id+"/delete", url.Values{"csrf_token": {csrf}}, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("delete without right = %d, want 403", got.Code)
	}
}

func TestDiscard_ReturnsToThePublishedVersion(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Old"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = e.svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "New draft"}); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := publishPage(t, e, cookie, rec.ID)
	if got := e.do(t, "POST", "/admin/articles/"+rec.ID+"/discard", url.Values{"csrf_token": {csrf}}, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("discard = %d, want 303", got.Code)
	}
	got, err := e.svc.Get(ctx, "articles", rec.ID, false)
	if err != nil || got.Data["title"] != "Old" {
		t.Fatalf("after discard title = %v, err = %v, want Old", got.Data["title"], err)
	}
}

func TestDiscard_WithoutPublishedVersionIsConflict(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	csrf := publishPage(t, e, cookie, id)
	got := e.do(t, "POST", "/admin/articles/"+id+"/discard", url.Values{"csrf_token": {csrf}}, cookie)
	if got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "no published version") {
		t.Fatalf("discard of never-published record = %d, want 409 with the reason", got.Code)
	}
}

func TestDuplicate_PrefillsTheNewFormWithoutSlugs(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	body := e.do(t, "GET", "/admin/articles/new?from="+id, nil, cookie).Body.String()
	if !strings.Contains(body, `value="Launch"`) {
		t.Fatal("duplicate form is not prefilled with the record's title")
	}
	if !strings.Contains(body, `action="/admin/articles/new"`) {
		t.Fatal("duplicate form does not post to the new-record route")
	}
}

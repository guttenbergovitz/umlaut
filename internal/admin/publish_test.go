package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// draftID creates an unpublished article and returns its ID.
func draftID(t *testing.T, e env) string {
	t.Helper()
	rec, err := e.svc.Create(context.Background(), "articles", map[string]any{"title": "Launch"})
	if err != nil {
		t.Fatal(err)
	}
	return rec.ID
}

// publishPage returns the CSRF token of a record's form, for a post to its publish route.
func publishPage(t *testing.T, e env, cookie *http.Cookie, id string) string {
	t.Helper()
	rec := e.do(t, "GET", "/admin/articles/"+id, nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("record form = %d, want 200", rec.Code)
	}
	return csrfFrom(t, rec.Body.String())
}

func TestPublish_PublishesAndUnpublishes(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	csrf := publishPage(t, e, cookie, id)
	ctx := context.Background()

	if got := e.do(t, "POST", "/admin/articles/"+id+"/publish", url.Values{"csrf_token": {csrf}}, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("publish = %d, want 303: %s", got.Code, got.Body.String())
	}
	rec, err := e.svc.Get(ctx, "articles", id, false)
	if err != nil || !rec.Published {
		t.Fatalf("after publish: published = %v, err = %v", rec.Published, err)
	}

	if got := e.do(t, "POST", "/admin/articles/"+id+"/unpublish", url.Values{"csrf_token": {csrf}}, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("unpublish = %d, want 303", got.Code)
	}
	rec, err = e.svc.Get(ctx, "articles", id, false)
	if err != nil || rec.Published {
		t.Fatalf("after unpublish: published = %v, err = %v", rec.Published, err)
	}
}

func TestPublish_WithoutCSRFIsForbidden(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	if got := e.do(t, "POST", "/admin/articles/"+id+"/publish", url.Values{}, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("no csrf = %d, want 403", got.Code)
	}
}

func TestPublish_RoleWithoutPublishRightIsForbidden(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "drafter", "Drafter", ""); err != nil {
		t.Fatal(err)
	}
	for _, act := range []identity.Action{identity.ActionRead, identity.ActionUpdate} {
		if err := e.ids.SetGrant(ctx, e.root, "drafter", "articles", act, identity.ScopeAll); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "dr1", password, "drafter"); err != nil {
		t.Fatal(err)
	}
	id := draftID(t, e)
	cookie := signIn(t, e, "dr1")
	csrf := publishPage(t, e, cookie, id)
	if got := e.do(t, "POST", "/admin/articles/"+id+"/publish", url.Values{"csrf_token": {csrf}}, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("publish without right = %d, want 403", got.Code)
	}
}

func TestPublish_RecordFormOffersThePublishButton(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	body := e.do(t, "GET", "/admin/articles/"+id, nil, cookie).Body.String()
	if !strings.Contains(body, `action="/admin/articles/`+id+`/publish"`) {
		t.Fatal("draft form offers no publish action")
	}
	if !strings.Contains(body, "Draft") {
		t.Fatal("draft form shows no draft status")
	}
}

package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// csrfFrom reads the CSRF token from a page that holds a form.
func csrfFrom(t *testing.T, body string) string {
	t.Helper()
	m := csrfField.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("page has no csrf_token field")
	}
	return m[1]
}

// newRecordPage returns the CSRF token of the new-record form.
func newRecordPage(t *testing.T, e env, cookie *http.Cookie) string {
	t.Helper()
	rec := e.do(t, "GET", "/admin/articles/new", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("new form = %d, want 200", rec.Code)
	}
	return csrfFrom(t, rec.Body.String())
}

func TestEditor_NewFormShowsEditableScalarFields(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	body := e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String()
	for _, want := range []string{`name="title"`, `name="rank"`, `name="published_on"`, `type="date"`, `action="/admin/articles/new"`} {
		if !strings.Contains(body, want) {
			t.Errorf("new form lacks %q", want)
		}
	}
}

func TestEditor_CreateSavesOwnedRecordAndRedirects(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	csrf := newRecordPage(t, e, cookie)
	rec := e.do(t, "POST", "/admin/articles/new", url.Values{"csrf_token": {csrf}, "title": {"Hello"}, "rank": {"3"}}, cookie)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create = %d, want 303: %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "/admin/articles/") {
		t.Fatalf("redirect = %q, want the record page", loc)
	}
	id := strings.TrimPrefix(loc, "/admin/articles/")
	got, err := e.svc.Get(context.Background(), "articles", id, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Data["title"] != "Hello" || got.CreatedBy != e.root.ID {
		t.Fatalf("stored record = %+v, want title Hello owned by root", got)
	}
}

func TestEditor_InvalidReRendersWith422AndKeepsValues(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	csrf := newRecordPage(t, e, cookie)
	rec := e.do(t, "POST", "/admin/articles/new", url.Values{"csrf_token": {csrf}, "title": {"Kept"}, "rank": {"abc"}}, cookie)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid = %d, want 422", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`value="Kept"`, `value="abc"`, "expected number"} {
		if !strings.Contains(body, want) {
			t.Errorf("re-render lacks %q", want)
		}
	}
}

func TestEditor_CreateWithoutCSRFIsForbidden(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	rec := e.do(t, "POST", "/admin/articles/new", url.Values{"title": {"No token"}}, cookie)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("no csrf = %d, want 403", rec.Code)
	}
}

func TestEditor_UpdateKeepsHiddenAndReadOnlyFields(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "editor2", "Editor", ""); err != nil {
		t.Fatal(err)
	}
	for _, act := range []identity.Action{identity.ActionRead, identity.ActionUpdate} {
		if err := e.ids.SetGrant(ctx, e.root, "editor2", "articles", act, identity.ScopeAll); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.ids.SetFieldRule(ctx, e.root, "editor2", "articles", "secret", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "ed1", password, "editor2"); err != nil {
		t.Fatal(err)
	}
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Old", "secret": "keep me"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "ed1")
	page := e.do(t, "GET", "/admin/articles/"+rec.ID, nil, cookie)
	if page.Code != http.StatusOK {
		t.Fatalf("edit form = %d, want 200", page.Code)
	}
	if strings.Contains(page.Body.String(), "keep me") {
		t.Error("hidden field value shown in the form")
	}
	csrf := csrfFrom(t, page.Body.String())
	saved := e.do(t, "POST", "/admin/articles/"+rec.ID, url.Values{"csrf_token": {csrf}, "title": {"New"}}, cookie)
	if saved.Code != http.StatusSeeOther {
		t.Fatalf("update = %d, want 303: %s", saved.Code, saved.Body.String())
	}
	got, err := e.svc.Get(ctx, "articles", rec.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Data["title"] != "New" || got.Data["secret"] != "keep me" {
		t.Fatalf("after update data = %v, want title New and secret kept", got.Data)
	}
}

func TestEditor_OwnScopeCannotEditAnotherUsersRecord(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "owner", "Owner", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetGrant(ctx, e.root, "owner", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetGrant(ctx, e.root, "owner", "articles", identity.ActionUpdate, identity.ScopeOwn); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "own1", password, "owner"); err != nil {
		t.Fatal(err)
	}
	rec, err := e.svc.CreateOwned(ctx, "articles", map[string]any{"title": "Root's"}, e.root.ID)
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "own1")
	page := e.do(t, "GET", "/admin/articles/"+rec.ID, nil, cookie)
	if page.Code != http.StatusOK {
		t.Fatalf("other's record view = %d, want 200 (read scope is all)", page.Code)
	}
	if strings.Contains(page.Body.String(), "<span>Save</span>") {
		t.Error("record the viewer may not change offers a save button")
	}
	if !strings.Contains(page.Body.String(), "readonly") {
		t.Error("record the viewer may not change has editable fields")
	}
	csrf := csrfFrom(t, page.Body.String())
	if got := e.do(t, "POST", "/admin/articles/"+rec.ID, url.Values{"csrf_token": {csrf}, "title": {"Mine now"}}, cookie); got.Code != http.StatusNotFound {
		t.Fatalf("update of other's record = %d, want 404", got.Code)
	}
}

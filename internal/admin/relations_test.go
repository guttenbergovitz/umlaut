package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

const relationsModel = `collections:
  authors:
    label: name
    fields:
      name: {type: text, required: true}
  articles:
    fields:
      title: {type: text}
      author: {type: relation, to: authors}
      tags: {type: relation, to: authors, multiple: true}
`

func newRelationsEnv(t *testing.T) env {
	t.Helper()
	ids := identity.NewService(memory.New())
	root, err := ids.Bootstrap(context.Background(), "root", password)
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load([]byte(relationsModel))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	return env{h: admin.New(ids, svc, nil), ids: ids, svc: svc, root: root}
}

func makeAuthor(t *testing.T, e env, name string) string {
	t.Helper()
	rec, err := e.svc.Create(context.Background(), "authors", map[string]any{"name": name})
	if err != nil {
		t.Fatal(err)
	}
	return rec.ID
}

// optionOf returns the option element for an author ID, or "" when the page does not offer it.
func optionOf(body, id string) string {
	re := regexp.MustCompile(`<option value="` + regexp.QuoteMeta(id) + `"[^>]*>[^<]*</option>`)
	return re.FindString(body)
}

func TestRelation_PickerShowsLabelsAndSavesID(t *testing.T) {
	e := newRelationsEnv(t)
	ana := makeAuthor(t, e, "Ana")
	cookie := signIn(t, e, "root")
	page := e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String()
	if opt := optionOf(page, ana); !strings.Contains(opt, ">Ana<") {
		t.Fatalf("picker option for Ana = %q, want its label shown", opt)
	}
	csrf := csrfFrom(t, page)
	got := e.do(t, "POST", "/admin/articles/new", url.Values{"csrf_token": {csrf}, "title": {"Post"}, "author": {ana}}, cookie)
	if got.Code != http.StatusSeeOther {
		t.Fatalf("create = %d, want 303: %s", got.Code, got.Body.String())
	}
	id := strings.TrimPrefix(got.Header().Get("Location"), "/admin/articles/")
	rec, _ := e.svc.Get(context.Background(), "articles", id, false)
	if rec.Data["author"] != ana {
		t.Errorf("saved author = %v, want the ID %s", rec.Data["author"], ana)
	}
}

func TestRelation_DeletedTargetIsRefused(t *testing.T) {
	e := newRelationsEnv(t)
	ben := makeAuthor(t, e, "Ben")
	if err := e.svc.Delete(context.Background(), "authors", ben); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String())
	got := e.do(t, "POST", "/admin/articles/new", url.Values{"csrf_token": {csrf}, "title": {"Post"}, "author": {ben}}, cookie)
	if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "must name an existing authors record") {
		t.Fatalf("save with deleted author = %d, want 422 naming the target", got.Code)
	}
}

func TestRelation_SearchFiltersButKeepsTheSelection(t *testing.T) {
	e := newRelationsEnv(t)
	ana := makeAuthor(t, e, "Ana")
	makeAuthor(t, e, "Ben")
	rec, err := e.svc.Create(context.Background(), "articles", map[string]any{"title": "T", "author": ana})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/articles/"+rec.ID, nil, cookie).Body.String())
	got := e.do(t, "POST", "/admin/articles/"+rec.ID+"/edit", url.Values{"csrf_token": {csrf}, "op": {"search:author"}, "author_search": {"Ben"}, "author": {ana}}, cookie).Body.String()
	if !strings.Contains(optionOf(got, ana), "selected") {
		t.Errorf("the stored author must stay selected even when search does not match it")
	}
	if !strings.Contains(got, ">Ben<") {
		t.Errorf("search for Ben should offer Ben")
	}
}

func TestRelation_MultipleSavesDistinctIDs(t *testing.T) {
	e := newRelationsEnv(t)
	ana := makeAuthor(t, e, "Ana")
	ben := makeAuthor(t, e, "Ben")
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String())
	form := url.Values{"csrf_token": {csrf}, "title": {"Post"}, "tags": {ana, ben, ana}}
	got := e.do(t, "POST", "/admin/articles/new", form, cookie)
	if got.Code != http.StatusSeeOther {
		t.Fatalf("create = %d, want 303: %s", got.Code, got.Body.String())
	}
	id := strings.TrimPrefix(got.Header().Get("Location"), "/admin/articles/")
	rec, _ := e.svc.Get(context.Background(), "articles", id, false)
	tags, _ := rec.Data["tags"].([]any)
	if len(tags) != 2 || tags[0] != ana || tags[1] != ben {
		t.Errorf("tags = %v, want the two distinct IDs in posted order", rec.Data["tags"])
	}
}

func TestRelation_UnreadableTargetKeepsItsStoredChoice(t *testing.T) {
	e := newRelationsEnv(t)
	ctx := context.Background()
	ana := makeAuthor(t, e, "Ana")
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": "T", "author": ana})
	if err != nil {
		t.Fatal(err)
	}
	// A writer may edit articles but has no grant on authors, so the author choice is not theirs to change.
	if _, err := e.ids.CreateRole(ctx, e.root, "writer", "Writer", ""); err != nil {
		t.Fatal(err)
	}
	for _, act := range []identity.Action{identity.ActionRead, identity.ActionUpdate} {
		if err := e.ids.SetGrant(ctx, e.root, "writer", "articles", act, identity.ScopeAll); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "wendy", password, "writer"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "wendy")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/articles/"+rec.ID, nil, cookie).Body.String())
	got := e.do(t, "POST", "/admin/articles/"+rec.ID+"/edit", url.Values{"csrf_token": {csrf}, "op": {"refresh"}, "title": {"Renamed"}}, cookie)
	if got.Code != http.StatusOK {
		t.Fatalf("refresh = %d, want 200 with nothing saved", got.Code)
	}
	after, _ := e.svc.Get(ctx, "articles", rec.ID, false)
	if after.Data["title"] != "T" {
		t.Errorf("refresh saved the title %v; it must only show the form again", after.Data["title"])
	}
	saved := e.do(t, "POST", "/admin/articles/"+rec.ID, url.Values{"csrf_token": {csrf}, "title": {"Renamed"}}, cookie)
	if saved.Code != http.StatusSeeOther {
		t.Fatalf("save = %d, want 303: %s", saved.Code, saved.Body.String())
	}
	kept, _ := e.svc.Get(ctx, "articles", rec.ID, false)
	if kept.Data["author"] != ana {
		t.Errorf("author = %v after a save by a writer with no grant on authors; it must keep %s", kept.Data["author"], ana)
	}
}

func TestRelation_InlineCreateSelectsTheNewRecord(t *testing.T) {
	e := newRelationsEnv(t)
	ctx := context.Background()
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String())
	before, _ := e.svc.Options(ctx, "authors", content.OptionQuery{})
	form := url.Values{"csrf_token": {csrf}, "title": {"Unsaved draft"}, "author__new.name": {"Cara"}, "op": {"create:author"}}
	got := e.do(t, "POST", "/admin/articles/new/edit", form, cookie)
	if got.Code != http.StatusOK {
		t.Fatalf("inline create = %d, want 200 unsaved: %s", got.Code, got.Body.String())
	}
	after, _ := e.svc.Options(ctx, "authors", content.OptionQuery{})
	if len(after) != len(before)+1 {
		t.Fatalf("authors = %d, want one more than %d", len(after), len(before))
	}
	var cara string
	for _, o := range after {
		if o.Label == "Cara" {
			cara = o.ID
		}
	}
	if opt := optionOf(got.Body.String(), cara); !strings.Contains(opt, "selected") {
		t.Errorf("new author %q not selected: %q", cara, opt)
	}
	if !strings.Contains(got.Body.String(), `value="Unsaved draft"`) {
		t.Errorf("unsaved title lost when the new author was created")
	}
}

func TestRelation_InlineCreateRefusesAnInvalidRecord(t *testing.T) {
	e := newRelationsEnv(t)
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String())
	form := url.Values{"csrf_token": {csrf}, "author__new.name": {""}, "op": {"create:author"}}
	got := e.do(t, "POST", "/admin/articles/new/edit", form, cookie)
	if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "name") {
		t.Fatalf("invalid inline create = %d, want 422 naming the field", got.Code)
	}
}

func TestRelation_InlineCreateNeedsCreateOnTheTarget(t *testing.T) {
	e := newRelationsEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "reader", "Reader", ""); err != nil {
		t.Fatal(err)
	}
	for _, act := range []identity.Action{identity.ActionRead, identity.ActionCreate, identity.ActionUpdate} {
		if err := e.ids.SetGrant(ctx, e.root, "reader", "articles", act, identity.ScopeAll); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.ids.SetGrant(ctx, e.root, "reader", "authors", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "rita", password, "reader"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "rita")
	page := e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String()
	if strings.Contains(page, `name="author__new.name"`) {
		t.Errorf("a role without create on authors is offered inline create")
	}
	csrf := csrfFrom(t, page)
	got := e.do(t, "POST", "/admin/articles/new/edit", url.Values{"csrf_token": {csrf}, "author__new.name": {"Dana"}, "op": {"create:author"}}, cookie)
	if got.Code != http.StatusForbidden {
		t.Errorf("inline create without create on authors = %d, want 403", got.Code)
	}
}

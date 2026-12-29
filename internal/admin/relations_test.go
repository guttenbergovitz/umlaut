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
	ids := identitytest.Service(memory.New())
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

func TestRelation_PickerShowsLabelsAndSavesID(t *testing.T) {
	e := newRelationsEnv(t)
	ana := makeAuthor(t, e, "Ana")
	cookie := signIn(t, e, "root")
	page := e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String()
	// The single field and the list both search for records; neither page load lists them all.
	if strings.Count(page, `data-reference-type="authors"`) < 2 || strings.Contains(page, ana) {
		t.Fatal("want a search picker for the author and one in the tags list, without preloaded records")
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

// A single choice is the reference picker (ADR 0025): the stored record is its hidden value and its
// label is in the labels block, so it stays chosen without a search. Search runs in the picker.
func TestRelation_SingleChoiceKeepsTheStoredRecordWithoutASearch(t *testing.T) {
	e := newRelationsEnv(t)
	ana := makeAuthor(t, e, "Ana")
	rec, err := e.svc.Create(context.Background(), "articles", map[string]any{"title": "T", "author": ana})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	page := e.do(t, "GET", "/admin/articles/"+rec.ID, nil, cookie).Body.String()
	if !strings.Contains(page, `data-reference-picker`) || !strings.Contains(page, `name="author" value="`+ana+`"`) {
		t.Errorf("single choice is not the reference picker holding the stored author")
	}
	if !strings.Contains(page, `data-reference-labels>{"`+ana+`":"Ana"}`) {
		t.Errorf("labels block does not name the stored author: %s", page)
	}
}

// Publishing a page does not publish what it points at, so the form says which choices are not public (ADR 0079).
func TestRelation_MarksAChoiceThatIsNotPublic(t *testing.T) {
	e := newRelationsEnv(t)
	ctx := context.Background()
	ana, ben := makeAuthor(t, e, "Ana"), makeAuthor(t, e, "Ben")
	if _, err := e.svc.Publish(ctx, "authors", ben); err != nil {
		t.Fatal(err)
	}
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": "T", "author": ana, "tags": []any{ben, ana}})
	if err != nil {
		t.Fatal(err)
	}
	const shown, hidden = `data-reference-draft>`, `data-reference-draft hidden>`
	after := func(page, input string) string {
		_, rest, ok := strings.Cut(page, input)
		if !ok {
			t.Fatalf("no %s on the page", input)
		}
		rest, _, _ = strings.Cut(rest, "Not public")
		return rest
	}
	page := e.do(t, "GET", "/admin/articles/"+rec.ID, nil, signIn(t, e, "root")).Body.String()
	for input, want := range map[string]string{
		`name="author" value="` + ana + `"`: shown,
		`name="tags" value="` + ben + `"`:   hidden,
		`name="tags" value="` + ana + `"`:   shown,
		`name="tags" value=""`:              hidden,
	} {
		if got := after(page, input); !strings.Contains(got, want) {
			t.Errorf("after %s: %s, want %s", input, got, want)
		}
	}
	// Someone who may not read authors sees only the ID, with no hint about the record.
	if _, err = e.ids.CreateRole(ctx, e.root, "writer", "Writer", ""); err != nil {
		t.Fatal(err)
	}
	if err = e.ids.SetGrant(ctx, e.root, "writer", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if err = e.ids.SetGrant(ctx, e.root, "writer", "articles", identity.ActionUpdate, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if _, err = e.ids.CreateUser(ctx, e.root, "wri", password, "writer"); err != nil {
		t.Fatal(err)
	}
	limited := e.do(t, "GET", "/admin/articles/"+rec.ID, nil, signIn(t, e, "wri")).Body.String()
	if !strings.Contains(limited, "<li>"+ana) || strings.Contains(limited, "Not public") {
		t.Error("the form should show the bare ID to someone who may not read the record")
	}
	options := e.do(t, "GET", "/admin/authors/options", nil, signIn(t, e, "root")).Body.String()
	if !strings.Contains(options, `"label":"Ana","draft":true`) || strings.Contains(options, `"label":"Ben","draft"`) {
		t.Errorf("options do not tell the draft from the public record: %s", options)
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

// Creating a related record from a single choice is the drawer's New action (ADR 0025), not a block
// inside the form; the drawer's create is tested in drawer_test.go.
func TestRelation_SingleChoiceHasNoInFormCreation(t *testing.T) {
	e := newRelationsEnv(t)
	cookie := signIn(t, e, "root")
	page := e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String()
	if strings.Contains(page, `author__new.`) {
		t.Error("single choice still creates inside the form; it moves to the drawer")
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

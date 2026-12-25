package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// bulkPost sends a bulk action for ids and returns the response.
func bulkPost(t *testing.T, e env, cookie *http.Cookie, csrf, action string, ids ...string) *httptest.ResponseRecorder {
	t.Helper()
	form := url.Values{"csrf_token": {csrf}, "action": {action}, "ids": ids}
	return e.do(t, "POST", "/admin/articles/bulk", form, cookie)
}

func TestBulk_PublishesEachSelectedRecord(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	a, b := draftID(t, e), draftID(t, e)
	csrf := publishPage(t, e, cookie, a)
	got := bulkPost(t, e, cookie, csrf, "publish", a, b)
	if got.Code != http.StatusOK {
		t.Fatalf("bulk publish = %d, want 200 with a report: %s", got.Code, got.Body.String())
	}
	for _, id := range []string{a, b} {
		rec, err := e.svc.Get(context.Background(), "articles", id, false)
		if err != nil || !rec.Published {
			t.Errorf("record %s published = %v, err = %v", id, rec.Published, err)
		}
	}
}

func TestBulk_RefusalIsReportedPerRecordAndDoesNotStopTheRest(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "pub", "Publisher", ""); err != nil {
		t.Fatal(err)
	}
	for _, act := range []identity.Action{identity.ActionRead, identity.ActionUpdate} {
		if err := e.ids.SetGrant(ctx, e.root, "pub", "articles", act, identity.ScopeAll); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.ids.SetGrant(ctx, e.root, "pub", "articles", identity.ActionPublish, identity.ScopeOwn); err != nil {
		t.Fatal(err)
	}
	user, err := e.ids.CreateUser(ctx, e.root, "pb1", password, "pub")
	if err != nil {
		t.Fatal(err)
	}
	mine, err := e.svc.CreateOwned(ctx, "articles", map[string]any{"title": "Mine"}, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	theirs := draftID(t, e)
	cookie := signIn(t, e, "pb1")
	csrf := publishPage(t, e, cookie, mine.ID)
	got := bulkPost(t, e, cookie, csrf, "publish", mine.ID, theirs)
	if got.Code != http.StatusOK {
		t.Fatalf("bulk = %d, want 200 with a report", got.Code)
	}
	body := got.Body.String()
	if !strings.Contains(body, ">Mine<") || !strings.Contains(body, theirs) {
		t.Fatal("report does not list both records")
	}
	if !strings.Contains(body, "Published") || !strings.Contains(body, "Not found") {
		t.Errorf("report does not state each outcome: %s", body)
	}
	if rec, _ := e.svc.Get(ctx, "articles", mine.ID, false); !rec.Published {
		t.Error("own record was not published")
	}
	if rec, _ := e.svc.Get(ctx, "articles", theirs, false); rec.Published {
		t.Error("record outside own scope was published")
	}
}

func TestBulk_DeleteMovesSelectedRecordsToTheTrash(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	a, b := draftID(t, e), draftID(t, e)
	csrf := publishPage(t, e, cookie, a)
	if got := bulkPost(t, e, cookie, csrf, "delete", a, b); got.Code != http.StatusOK {
		t.Fatalf("bulk delete = %d, want 200", got.Code)
	}
	for _, id := range []string{a, b} {
		if rec, err := e.svc.Get(context.Background(), "articles", id, false); err != nil || rec.DeletedAt == nil {
			t.Errorf("record %s is not in the trash: %v", id, err)
		}
	}
}

func TestBulk_WithoutCSRFIsForbidden(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	a := draftID(t, e)
	got := e.do(t, "POST", "/admin/articles/bulk", url.Values{"action": {"publish"}, "ids": {a}}, cookie)
	if got.Code != http.StatusForbidden {
		t.Fatalf("bulk without csrf = %d, want 403", got.Code)
	}
}

func TestBulk_EmptySelectionIsRefused(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	csrf := publishPage(t, e, cookie, id)
	if got := bulkPost(t, e, cookie, csrf, "publish"); got.Code != http.StatusBadRequest {
		t.Fatalf("empty selection = %d, want 400", got.Code)
	}
}

func TestBulk_TooManyRecordsIsRefused(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	csrf := publishPage(t, e, cookie, id)
	ids := make([]string, 101)
	for i := range ids {
		ids[i] = "x" + strconv.Itoa(i)
	}
	if got := bulkPost(t, e, cookie, csrf, "publish", ids...); got.Code != http.StatusBadRequest {
		t.Fatalf("101 records = %d, want 400", got.Code)
	}
}

func TestBulk_NoRightForTheActionIsForbidden(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "reader2", "Reader", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetGrant(ctx, e.root, "reader2", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "rd2", password, "reader2"); err != nil {
		t.Fatal(err)
	}
	id := draftID(t, e)
	cookie := signIn(t, e, "rd2")
	csrf := publishPage(t, e, cookie, id)
	if got := bulkPost(t, e, cookie, csrf, "delete", id); got.Code != http.StatusForbidden {
		t.Fatalf("bulk delete without right = %d, want 403", got.Code)
	}
}

func TestBulk_ListOffersTheActionsTheViewerMayUse(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	draftID(t, e)
	body := e.do(t, "GET", "/admin/articles", nil, cookie).Body.String()
	if !strings.Contains(body, `data-bulk-form`) {
		t.Fatal("list rows have no bulk selection")
	}
	if !strings.Contains(body, `value="publish"`) || !strings.Contains(body, `value="delete"`) {
		t.Error("bulk form does not offer publish and delete to an administrator")
	}
}

func TestBulk_DeleteReportsTheBlockerForAReferencedRecord(t *testing.T) {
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
	got := e.do(t, "POST", "/admin/authors/bulk", url.Values{"csrf_token": {csrf}, "action": {"delete"}, "ids": {author.ID}}, cookie)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "Referenced by articles") {
		t.Fatalf("bulk delete of referenced author = %d, want 200 reporting the reference: %s", got.Code, got.Body.String())
	}
	if _, err = svc.Get(context.Background(), "authors", author.ID, false); err != nil {
		t.Fatal("referenced author was deleted anyway")
	}
}

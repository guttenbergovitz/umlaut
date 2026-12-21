package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// editedArticle publishes an article titled "First", then edits it to "Second". It returns the
// record ID and the sequence number of the published revision.
func editedArticle(t *testing.T, e env) (string, int) {
	t.Helper()
	ctx := context.Background()
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": "First"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = e.svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "Second"}); err != nil {
		t.Fatal(err)
	}
	revs, err := e.svc.Revisions(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, rv := range revs {
		if rv.Publication {
			return rec.ID, rv.Seq
		}
	}
	t.Fatal("no published revision")
	return "", 0
}

func TestRevisions_ListsNewestFirstWithRestoreControls(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id, seq := editedArticle(t, e)
	body := e.do(t, "GET", "/admin/articles/"+id+"/revisions", nil, cookie).Body.String()
	if !strings.Contains(body, "First") || !strings.Contains(body, "Second") {
		t.Fatal("revisions page does not show both versions")
	}
	if strings.Index(body, "Second") > strings.Index(body, "First") {
		t.Error("revisions are not newest first")
	}
	if !strings.Contains(body, `action="/admin/articles/`+id+`/restore"`) {
		t.Error("revisions page offers no restore control")
	}
	if !strings.Contains(body, `value="`+strconv.Itoa(seq)+`"`) {
		t.Error("restore control does not carry the revision number")
	}
}

func TestRestore_ReturnsTheRecordToAnEarlierVersion(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id, seq := editedArticle(t, e)
	csrf := publishPage(t, e, cookie, id)
	got := e.do(t, "POST", "/admin/articles/"+id+"/restore", url.Values{"csrf_token": {csrf}, "seq": {strconv.Itoa(seq)}}, cookie)
	if got.Code != http.StatusSeeOther || got.Header().Get("Location") != "/admin/articles/"+id {
		t.Fatalf("restore = %d to %q, want 303 to the record", got.Code, got.Header().Get("Location"))
	}
	rec, err := e.svc.Get(context.Background(), "articles", id, false)
	if err != nil || rec.Data["title"] != "First" {
		t.Fatalf("after restore title = %v, err = %v, want First", rec.Data["title"], err)
	}
}

func TestRestore_WithoutCSRFIsForbidden(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id, seq := editedArticle(t, e)
	got := e.do(t, "POST", "/admin/articles/"+id+"/restore", url.Values{"seq": {strconv.Itoa(seq)}}, cookie)
	if got.Code != http.StatusForbidden {
		t.Fatalf("restore without csrf = %d, want 403", got.Code)
	}
}

func TestRestore_UnknownRevisionIsNotFound(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id, _ := editedArticle(t, e)
	csrf := publishPage(t, e, cookie, id)
	got := e.do(t, "POST", "/admin/articles/"+id+"/restore", url.Values{"csrf_token": {csrf}, "seq": {"9999"}}, cookie)
	if got.Code != http.StatusNotFound {
		t.Fatalf("unknown revision = %d, want 404", got.Code)
	}
}

func TestRestore_KeepsFieldsTheViewerCannotWrite(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "reviser", "Reviser", ""); err != nil {
		t.Fatal(err)
	}
	for _, act := range []identity.Action{identity.ActionRead, identity.ActionUpdate} {
		if err := e.ids.SetGrant(ctx, e.root, "reviser", "articles", act, identity.ScopeAll); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.ids.SetFieldRule(ctx, e.root, "reviser", "articles", "secret", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "rv1", password, "reviser"); err != nil {
		t.Fatal(err)
	}
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": "First", "secret": "old"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = e.svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "Second", "secret": "new"}); err != nil {
		t.Fatal(err)
	}
	revs, err := e.svc.Revisions(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	seq := revs[0].Seq
	cookie := signIn(t, e, "rv1")
	csrf := publishPage(t, e, cookie, rec.ID)
	if got := e.do(t, "POST", "/admin/articles/"+rec.ID+"/restore", url.Values{"csrf_token": {csrf}, "seq": {strconv.Itoa(seq)}}, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("restore = %d, want 303", got.Code)
	}
	after, err := e.svc.Get(ctx, "articles", rec.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if after.Data["title"] != "First" {
		t.Errorf("title = %v, want First from the revision", after.Data["title"])
	}
	if after.Data["secret"] != "new" {
		t.Errorf("hidden field = %v, want the current value kept", after.Data["secret"])
	}
}

func TestRestore_WithoutUpdateRightIsForbidden(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "looker", "Looker", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetGrant(ctx, e.root, "looker", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "lk1", password, "looker"); err != nil {
		t.Fatal(err)
	}
	id, seq := editedArticle(t, e)
	cookie := signIn(t, e, "lk1")
	csrf := publishPage(t, e, cookie, id)
	if got := e.do(t, "POST", "/admin/articles/"+id+"/restore", url.Values{"csrf_token": {csrf}, "seq": {strconv.Itoa(seq)}}, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("restore without update = %d, want 403", got.Code)
	}
}

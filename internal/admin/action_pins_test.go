package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func openDraftSeq(t *testing.T, e env, id string) string {
	t.Helper()
	seq, err := e.svc.DraftRevision(context.Background(), "articles", id)
	if err != nil {
		t.Fatal(err)
	}
	return strconv.Itoa(seq)
}

func titleOf(t *testing.T, e env, id string) string {
	t.Helper()
	rec, err := e.svc.Get(context.Background(), "articles", id, false)
	if err != nil {
		t.Fatal(err)
	}
	title, _ := rec.Data["title"].(string)
	return title
}

func TestActionPins_PublishFromStalePageDoesNotPublishOthersDraft(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	csrf := publishPage(t, e, cookie, id)
	openedRev := openDraftSeq(t, e, id)
	if _, err := e.svc.Update(context.Background(), "articles", id, map[string]any{"title": "Other editor"}); err != nil {
		t.Fatal(err)
	}

	rec := e.do(t, "POST", "/admin/articles/"+id+"/publish", url.Values{"csrf_token": {csrf}, "revision": {openedRev}}, cookie)
	if rec.Code != http.StatusSeeOther || !strings.Contains(rec.Header().Get("Location"), "held=stale") {
		t.Errorf("stale publish = %d to %q, want 303 redirect with held=stale", rec.Code, rec.Header().Get("Location"))
	}
	got, err := e.svc.Get(context.Background(), "articles", id, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Published {
		t.Errorf("stale publish made someone else's draft public")
	}
}

func TestActionPins_DiscardFromStalePageDoesNotEraseOthersDraft(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id, _ := editedArticle(t, e)
	csrf := publishPage(t, e, cookie, id)
	openedRev := openDraftSeq(t, e, id)
	if _, err := e.svc.Update(context.Background(), "articles", id, map[string]any{"title": "Newer draft kept"}); err != nil {
		t.Fatal(err)
	}

	rec := e.do(t, "POST", "/admin/articles/"+id+"/discard", url.Values{"csrf_token": {csrf}, "revision": {openedRev}}, cookie)
	if rec.Code != http.StatusSeeOther || !strings.Contains(rec.Header().Get("Location"), "held=stale") {
		t.Errorf("stale discard = %d to %q, want 303 redirect with held=stale", rec.Code, rec.Header().Get("Location"))
	}
	if title := titleOf(t, e, id); title != "Newer draft kept" {
		t.Errorf("discard overwrote a newer draft; title = %q, want %q", title, "Newer draft kept")
	}
}

func TestActionPins_RestoreFromStalePageDoesNotReplaceOthersDraft(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id, pubSeq := editedArticle(t, e)
	page := e.do(t, "GET", "/admin/articles/"+id+"/revisions", nil, cookie)
	if page.Code != http.StatusOK {
		t.Fatalf("revisions page = %d", page.Code)
	}
	csrf := csrfFrom(t, page.Body.String())
	openedRev := openDraftSeq(t, e, id)
	if _, err := e.svc.Update(context.Background(), "articles", id, map[string]any{"title": "Draft before restore kept"}); err != nil {
		t.Fatal(err)
	}

	form := url.Values{"csrf_token": {csrf}, "seq": {strconv.Itoa(pubSeq)}, "revision": {openedRev}}
	rec := e.do(t, "POST", "/admin/articles/"+id+"/restore", form, cookie)
	if rec.Code != http.StatusSeeOther || !strings.Contains(rec.Header().Get("Location"), "held=stale") {
		t.Errorf("stale restore = %d to %q, want 303 redirect with held=stale", rec.Code, rec.Header().Get("Location"))
	}
	if title := titleOf(t, e, id); title != "Draft before restore kept" {
		t.Errorf("restore overwrote a newer draft; title = %q, want %q", title, "Draft before restore kept")
	}
}

func TestActionForms_CarryTheDraftRevisionField(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id, _ := editedArticle(t, e)
	for _, path := range []string{"/admin/articles/" + id, "/admin/articles/" + id + "/revisions"} {
		rec := e.do(t, "GET", path, nil, cookie)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `name="revision"`) {
			t.Errorf("%s has no hidden revision field for its action forms", path)
		}
	}
}

package admin_test

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// ADR 0067: the panel asks for review, someone else approves, and only then can it be published.
func TestReview_ThroughThePanel(t *testing.T) {
	e := newEnvModel(t, `collections:
  news:
    label: title
    workflow: approval
    fields:
      title: {type: text}
`)
	ctx := content.WithActor(context.Background(), "someone")
	rec, err := e.svc.Create(ctx, "news", map[string]any{"title": "Launch"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	path := "/admin/news/" + rec.ID
	page := func() string { return e.do(t, "GET", path, nil, cookie).Body.String() }
	post := func(action string, extra url.Values) string {
		t.Helper()
		seq, err := e.svc.DraftRevision(ctx, "news", rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		form := url.Values{"csrf_token": {csrfFrom(t, page())}, "revision": {strconv.Itoa(seq)}}
		for k, v := range extra {
			form[k] = v
		}
		return e.do(t, "POST", path+action, form, cookie).Header().Get("Location")
	}
	published := func() bool {
		t.Helper()
		got, err := e.svc.Get(ctx, "news", rec.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		return got.Published
	}

	if body := page(); strings.Contains(body, "data-publish>") || !strings.Contains(body, "Ask for review") {
		t.Fatal("a draft offers publishing, or no way to ask for review")
	}
	if loc := post("/publish", nil); !strings.Contains(loc, "held=approval") || published() {
		t.Fatalf("publishing a draft = %q", loc)
	}
	if body := e.do(t, "GET", path+"?held=approval", nil, cookie).Body.String(); !strings.Contains(body, "not approved") {
		t.Error("the refusal is not explained")
	}
	post("/review", url.Values{"decision": {"request"}})
	if body := page(); !strings.Contains(body, "Waiting for review") || !strings.Contains(body, `value="approve"`) && !strings.Contains(body, "Someone else") {
		t.Fatal("the request does not show")
	}
	if body := e.do(t, "GET", "/admin/", nil, cookie).Body.String(); !strings.Contains(body, "Waiting for review") || !strings.Contains(body, "Launch") {
		t.Error("the dashboard does not list it")
	}
	// Root asked, so root may not decide.
	if loc := post("/review", url.Values{"decision": {"approve"}}); !strings.Contains(loc, "held=own") {
		t.Fatalf("approving one's own request = %q", loc)
	}
	if _, err := e.svc.Decide(content.WithActor(ctx, "rita"), "news", rec.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	if body := page(); !strings.Contains(body, "Approved by rita") || !strings.Contains(body, "data-publish>") {
		t.Fatal("an approved draft cannot be published")
	}
	if loc := post("/publish", nil); strings.Contains(loc, "held") || !published() {
		t.Fatalf("publishing the approved draft = %q", loc)
	}
}

package admin_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/forms"
)

const contactForm = `forms:
  contact:
    retention_days: 30
    fields:
      name: {type: text, label: Name}
      body: {type: textarea, label: Message}
`

func inbox(t *testing.T) (env, forms.Store) {
	t.Helper()
	set, err := forms.Load([]byte(contactForm))
	if err != nil {
		t.Fatal(err)
	}
	store := forms.NewMemoryStore()
	e := newEnvModel(t, "collections:\n  pages:\n    fields:\n      title: {type: text}\n")
	e.h = admin.New(e.ids, e.svc, nil, admin.WithForms(set, store))
	return e, store
}

func TestInbox_ListsMarksExportsAndDeletes(t *testing.T) {
	ctx := context.Background()
	e, store := inbox(t)
	now := time.Now().UTC()
	_, _ = store.Add(ctx, forms.Submission{Form: "contact", CreatedAt: now.AddDate(0, 0, -31), Data: map[string]any{"name": "Expired"}})
	sub, _ := store.Add(ctx, forms.Submission{Form: "contact", CreatedAt: now, Data: map[string]any{"name": `=HYPERLINK("x")`, "body": "<script>alert(1)</script>"}})
	cookie := signIn(t, e, "root")

	page := e.do(t, "GET", "/admin/inbox/contact/submissions", nil, cookie).Body.String()
	for _, want := range []string{"HYPERLINK", "&lt;script&gt;", "Unread", `href="/admin/inbox/contact/submissions"`} {
		if !strings.Contains(page, want) {
			t.Errorf("inbox lacks %s", want)
		}
	}
	if strings.Contains(page, "<script>alert") || strings.Contains(page, "Expired") {
		t.Error("markup was not escaped, or a submission past its retention is shown")
	}
	csrf := csrfFrom(t, page)
	e.do(t, "POST", "/admin/inbox/contact/"+sub.ID+"/read", url.Values{"csrf_token": {csrf}}, cookie)
	if list, _ := store.List(ctx, "contact"); len(list) != 1 || !list[0].Read {
		t.Fatalf("after mark read: %+v", list)
	}
	out := e.do(t, "GET", "/admin/inbox/contact/export.csv", nil, cookie)
	body := out.Body.String()
	if !strings.Contains(out.Header().Get("Content-Disposition"), "contact.csv") || !strings.Contains(body, "received,read,name,body") || !strings.Contains(body, `"'=HYPERLINK`) {
		t.Errorf("export = %v %s", out.Header(), body)
	}
	if got := e.do(t, "POST", "/admin/inbox/contact/"+sub.ID+"/delete", url.Values{}, cookie); got.Code != 403 {
		t.Errorf("delete without csrf = %d", got.Code)
	}
	e.do(t, "POST", "/admin/inbox/contact/"+sub.ID+"/delete", url.Values{"csrf_token": {csrf}}, cookie)
	if list, _ := store.List(ctx, "contact"); len(list) != 0 {
		t.Fatal("not deleted")
	}
}

func TestInbox_NeedsAGrantOfItsOwn(t *testing.T) {
	e, _ := inbox(t)
	if _, err := e.ids.CreateUser(context.Background(), e.root, "ed", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "ed")
	for _, path := range []string{"/admin/inbox/contact/submissions", "/admin/inbox/contact/export.csv"} {
		if got := e.do(t, "GET", path, nil, cookie); got.Code != 403 {
			t.Errorf("%s as editor = %d, want 403: built-in read rights must not reach submissions", path, got.Code)
		}
	}
	if strings.Contains(e.do(t, "GET", "/admin/", nil, cookie).Body.String(), "/admin/inbox/") {
		t.Error("menu shows a form the editor may not read")
	}
	root := signIn(t, e, "root")
	roles := e.do(t, "GET", "/admin/roles", nil, root).Body.String()
	if !strings.Contains(roles, "/admin/roles/editor/types/contact") {
		t.Fatal("the roles page does not offer the form")
	}
	matrix := e.do(t, "GET", "/admin/roles/editor/types/contact", nil, root).Body.String()
	e.do(t, "POST", "/admin/roles/editor/types/contact", url.Values{"csrf_token": {csrfFrom(t, matrix)}, "action_read": {"all"}}, root)
	if got := e.do(t, "GET", "/admin/inbox/contact/submissions", nil, cookie); got.Code != 200 {
		t.Errorf("after the grant = %d", got.Code)
	}
}

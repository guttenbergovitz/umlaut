package admin_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// seedArticle creates a record, published when publish is true.
func seedArticle(t *testing.T, e env, title string, publish bool) {
	t.Helper()
	ctx := context.Background()
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": title, "secret": "s-" + title})
	if err != nil {
		t.Fatal(err)
	}
	if publish {
		if _, err := e.svc.Publish(ctx, "articles", rec.ID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecords_ListsLabelsAndStatus(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	seedArticle(t, e, "Hello", true)
	seedArticle(t, e, "Draft piece", false)

	rec := e.do(t, "GET", "/admin/articles", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"Hello", "Draft piece", `class="badge badge--success"`, `class="badge"`, `<table class="ui-table list">`, `href="/admin/articles/new"`} {
		if !strings.Contains(body, want) {
			t.Errorf("list lacks %q", want)
		}
	}
	if strings.Contains(body, "s-Hello") {
		t.Error("list shows a field that is not a column")
	}
}

func TestRecords_UnknownTypeIsNotFound(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	if rec := e.do(t, "GET", "/admin/nope", nil, cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown type = %d, want 404", rec.Code)
	}
}

func TestRecords_FilterAndSort(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	seedArticle(t, e, "Bravo", true)
	seedArticle(t, e, "Alpha", true)

	filtered := e.do(t, "GET", "/admin/articles?f.title=Alpha", nil, cookie).Body.String()
	if !strings.Contains(filtered, "Alpha") || strings.Contains(filtered, "Bravo") {
		t.Fatal("filter by title did not keep only Alpha")
	}

	asc := e.do(t, "GET", "/admin/articles?sort=title", nil, cookie).Body.String()
	if strings.Index(asc, "Alpha") > strings.Index(asc, "Bravo") {
		t.Error("sort by title ascending puts Bravo first")
	}
	desc := e.do(t, "GET", "/admin/articles?sort=title&dir=desc", nil, cookie).Body.String()
	if strings.Index(desc, "Bravo") > strings.Index(desc, "Alpha") {
		t.Error("sort by title descending puts Alpha first")
	}
}

func TestRecords_PaginationOffersNextPage(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	for _, title := range []string{"One", "Two", "Three"} {
		seedArticle(t, e, title, true)
	}
	body := e.do(t, "GET", "/admin/articles?limit=2", nil, cookie).Body.String()
	if !strings.Contains(body, "cursor=") || !strings.Contains(body, "Next page") {
		t.Fatal("first page of three with limit 2 offers no next page")
	}
}

func TestRecords_NoReadScopeIsForbidden(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "blank", "Blank", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "blankuser", password, "blank"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "blankuser")
	if rec := e.do(t, "GET", "/admin/articles", nil, cookie); rec.Code != http.StatusForbidden {
		t.Fatalf("no read scope = %d, want 403", rec.Code)
	}
}

func TestRecords_HiddenFieldIsRefusedInFilterAndSort(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "reader", "Reader", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetGrant(ctx, e.root, "reader", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetFieldRule(ctx, e.root, "reader", "articles", "secret", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "reader1", password, "reader"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "reader1")
	seedArticle(t, e, "Visible", true)
	for _, path := range []string{"/admin/articles?sort=secret", "/admin/articles?f.secret=x"} {
		if rec := e.do(t, "GET", path, nil, cookie); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", path, rec.Code)
		}
	}
	body := e.do(t, "GET", "/admin/articles", nil, cookie).Body.String()
	if strings.Contains(body, "s-Visible") {
		t.Error("hidden field leaked into the list")
	}
}

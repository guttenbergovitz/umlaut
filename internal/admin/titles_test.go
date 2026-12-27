package admin_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/identity"
)

type titleList struct {
	Items []struct {
		Type, ID, Label string
	}
	Truncated bool
}

func titles(t *testing.T, e env, path string, cookie *http.Cookie) titleList {
	t.Helper()
	got := e.do(t, "GET", path, nil, cookie)
	if got.Code != http.StatusOK {
		t.Fatalf("%s = %d: %s", path, got.Code, got.Body.String())
	}
	var out titleList
	if err := json.Unmarshal(got.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return out
}

// A picker offers the first fifty; the search box needs every title, up to the limit.
func TestTitles_ListEveryRecordUpToTheLimitWithoutTheTrash(t *testing.T) {
	e := newRelationsEnv(t)
	ctx := context.Background()
	var last string
	for i := range 60 {
		last = makeAuthor(t, e, fmt.Sprintf("Author %02d", i))
	}
	gone := makeAuthor(t, e, "Trashed")
	if _, err := e.svc.Trash(ctx, "authors", gone); err != nil {
		t.Fatal(err)
	}
	if got := e.do(t, "GET", "/admin/authors/titles", nil, nil); got.Code == http.StatusOK {
		t.Fatal("titles without a session")
	}
	cookie := signIn(t, e, "root")
	all := titles(t, e, "/admin/authors/titles", cookie)
	if len(all.Items) != 60 || all.Truncated {
		t.Fatalf("items = %d truncated %v, want 60", len(all.Items), all.Truncated)
	}
	found := false
	for _, it := range all.Items {
		found = found || it.ID == last && it.Label == "Author 59" && it.Type == "authors"
		if it.ID == gone {
			t.Error("a trashed record is offered")
		}
	}
	if !found {
		t.Error("the last record is missing")
	}
	if every := titles(t, e, "/admin/titles", cookie); len(every.Items) != 60 {
		t.Errorf("all types = %d items", len(every.Items))
	}
	defer admin.SetTitleLimit(10)()
	if cut := titles(t, e, "/admin/authors/titles", cookie); len(cut.Items) != 10 || !cut.Truncated {
		t.Errorf("limited = %d truncated %v", len(cut.Items), cut.Truncated)
	}
}

// The titles are a read like any other: no grant, no titles; a hidden field never becomes a label.
func TestTitles_FollowTheViewersAccess(t *testing.T) {
	e := newRelationsEnv(t)
	ctx := context.Background()
	id := makeAuthor(t, e, "Secret Name")
	if _, err := e.ids.CreateRole(ctx, e.root, "reader", "Reader", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetGrant(ctx, e.root, "reader", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "rita", password, "reader"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "rita")
	if got := e.do(t, "GET", "/admin/authors/titles", nil, cookie); got.Code != http.StatusForbidden {
		t.Errorf("titles without a grant = %d, want 403", got.Code)
	}
	if every := titles(t, e, "/admin/titles", cookie); len(every.Items) != 0 {
		t.Errorf("all types without a grant = %+v", every.Items)
	}
	if err := e.ids.SetGrant(ctx, e.root, "reader", "authors", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetFieldRule(ctx, e.root, "reader", "authors", "name", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	for _, it := range titles(t, e, "/admin/authors/titles", cookie).Items {
		if it.ID != id || it.Label == "Secret Name" {
			t.Errorf("a hidden field reached the label: %+v", it)
		}
	}
}

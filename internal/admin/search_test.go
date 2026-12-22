package admin_test

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

func TestRecordsSearch_FindsTheTextAndKeepsTheBox(t *testing.T) {
	e := newEntriesEnv(t)
	ctx := context.Background()
	if _, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Beta news"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Other story"}); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	body := e.do(t, "GET", "/admin/articles?q=beta", nil, cookie).Body.String()
	if !strings.Contains(body, "Beta news") || strings.Contains(body, "Other story") {
		t.Errorf("search beta did not keep only the matching record")
	}
	if !strings.Contains(body, `name="q"`) || !strings.Contains(body, `value="beta"`) {
		t.Errorf("the search box is missing or does not keep its text")
	}
}

func TestRecordsSearch_HiddenTextDoesNotMatch(t *testing.T) {
	e := newEntriesEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "blind", "Blind", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetGrant(ctx, e.root, "blind", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetFieldRule(ctx, e.root, "blind", "articles", "title", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "bea", password, "blind"); err != nil {
		t.Fatal(err)
	}
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Confidential headline"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "bea")
	body := e.do(t, "GET", "/admin/articles?q="+url.QueryEscape("confidential"), nil, cookie).Body.String()
	if strings.Contains(body, rec.ID) {
		t.Errorf("a hidden title matched the search and revealed the record")
	}
}

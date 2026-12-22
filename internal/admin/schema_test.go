package admin_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestSchema_ShowsTheLoadedModel(t *testing.T) {
	e := newRelationsEnv(t)
	cookie := signIn(t, e, "root")
	got := e.do(t, "GET", "/admin/schema", nil, cookie)
	if got.Code != http.StatusOK {
		t.Fatalf("schema = %d, want 200", got.Code)
	}
	body := got.Body.String()
	for _, want := range []string{"articles", "authors", "relation → authors", "relation → authors (many)", "Required"} {
		if !strings.Contains(body, want) {
			t.Errorf("schema page lacks %q", want)
		}
	}
	if !strings.Contains(body, `href="/admin/schema"`) {
		t.Errorf("administration menu lacks the schema link")
	}
}

func TestSchema_NeedsUsersManage(t *testing.T) {
	e := newRelationsEnv(t)
	if _, err := e.ids.CreateUser(context.Background(), e.root, "eve", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "eve")
	if got := e.do(t, "GET", "/admin/schema", nil, cookie); got.Code != http.StatusForbidden {
		t.Errorf("schema for an editor = %d, want 403", got.Code)
	}
}

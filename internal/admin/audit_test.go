package admin_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestAudit_ShowsRecentEventsToAnAdministrator(t *testing.T) {
	e := newEnv(t)
	if _, err := e.ids.CreateUser(context.Background(), e.root, "newcomer", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	got := e.do(t, "GET", "/admin/audit", nil, cookie)
	if got.Code != http.StatusOK {
		t.Fatalf("audit page = %d, want 200", got.Code)
	}
	body := got.Body.String()
	for _, want := range []string{"user.create", "newcomer", "root"} {
		if !strings.Contains(body, want) {
			t.Errorf("audit page does not show %q", want)
		}
	}
}

func TestAudit_FilterByAction(t *testing.T) {
	e := newEnv(t)
	if _, err := e.ids.CreateUser(context.Background(), e.root, "newcomer", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	body := e.do(t, "GET", "/admin/audit?action=session.start", nil, cookie).Body.String()
	if strings.Contains(body, "user.create") {
		t.Error("filter by session.start still shows user.create")
	}
	if !strings.Contains(body, "session.start") {
		t.Error("filter by session.start shows no session.start event")
	}
}

func TestAudit_NeedsUsersManage(t *testing.T) {
	e := newEnv(t)
	if _, err := e.ids.CreateUser(context.Background(), e.root, "plain", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "plain")
	if got := e.do(t, "GET", "/admin/audit", nil, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("audit for editor = %d, want 403", got.Code)
	}
}

func TestAudit_NoSessionGoesToSignIn(t *testing.T) {
	e := newEnv(t)
	got := e.do(t, "GET", "/admin/audit", nil, nil)
	if got.Code != http.StatusSeeOther || got.Header().Get("Location") != "/admin/login" {
		t.Fatalf("audit without session = %d to %q, want 303 to sign-in", got.Code, got.Header().Get("Location"))
	}
}

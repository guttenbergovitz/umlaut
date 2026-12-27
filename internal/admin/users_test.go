package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// userID returns the ID of the account with the login.
func userID(t *testing.T, e env, login string) string {
	t.Helper()
	users, err := e.ids.ListUsers(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range users {
		if u.Login == login {
			return u.ID
		}
	}
	t.Fatalf("no user %q", login)
	return ""
}

// usersCSRF returns a CSRF token from the users page.
func usersCSRF(t *testing.T, e env, cookie *http.Cookie) string {
	t.Helper()
	return csrfFrom(t, e.do(t, "GET", "/admin/users", nil, cookie).Body.String())
}

func TestUsers_ListShowsAccountsAndCreateForm(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	body := e.do(t, "GET", "/admin/users", nil, cookie).Body.String()
	if !strings.Contains(body, "root") || !strings.Contains(body, `action="/admin/users"`) {
		t.Fatal("users page lacks the account list or the create form")
	}
}

func TestUsers_CreateAddsTheAccount(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	csrf := usersCSRF(t, e, cookie)
	got := e.do(t, "POST", "/admin/users", url.Values{"csrf_token": {csrf}, "login": {"ann"}, "password": {"a long passphrase"}, "role": {"editor"}}, cookie)
	if got.Code != http.StatusSeeOther || got.Header().Get("Location") != "/admin/users" {
		t.Fatalf("create = %d to %q, want 303 to the list: %s", got.Code, got.Header().Get("Location"), got.Body.String())
	}
	if _, err := e.ids.SignIn(context.Background(), "ann", "a long passphrase"); err != nil {
		t.Fatalf("created account cannot sign in: %v", err)
	}
}

func TestUsers_CreateReportsEachRefusal(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	csrf := usersCSRF(t, e, cookie)
	cases := []struct {
		name string
		form url.Values
		code int
		text string
	}{
		{"weak password", url.Values{"login": {"ann"}, "password": {"short"}, "role": {"editor"}}, http.StatusUnprocessableEntity, "too short"},
		{"taken login", url.Values{"login": {"root"}, "password": {"a long passphrase"}, "role": {"editor"}}, http.StatusConflict, "already taken"},
		{"unknown role", url.Values{"login": {"ann"}, "password": {"a long passphrase"}, "role": {"nope"}}, http.StatusUnprocessableEntity, "existing role"},
	}
	for _, c := range cases {
		c.form.Set("csrf_token", csrf)
		got := e.do(t, "POST", "/admin/users", c.form, cookie)
		if got.Code != c.code || !strings.Contains(got.Body.String(), c.text) {
			t.Errorf("%s = %d, want %d with %q: %s", c.name, got.Code, c.code, c.text, got.Body.String())
		}
	}
}

func TestUsers_ChangeRole(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateUser(ctx, e.root, "ed", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := usersCSRF(t, e, cookie)
	id := userID(t, e, "ed")
	got := e.do(t, "POST", "/admin/users/"+id+"/role", url.Values{"csrf_token": {csrf}, "role": {"viewer"}}, cookie)
	if got.Code != http.StatusSeeOther {
		t.Fatalf("change role = %d, want 303: %s", got.Code, got.Body.String())
	}
	users, _ := e.ids.ListUsers(ctx, e.root)
	for _, u := range users {
		if u.Login == "ed" && u.Role != "viewer" {
			t.Errorf("role = %q, want viewer", u.Role)
		}
	}
}

func TestUsers_LastAdministratorCannotBeDemotedOrDisabled(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	csrf := usersCSRF(t, e, cookie)
	id := userID(t, e, "root")
	if got := e.do(t, "POST", "/admin/users/"+id+"/role", url.Values{"csrf_token": {csrf}, "role": {"editor"}}, cookie); got.Code != http.StatusConflict {
		t.Errorf("demote last admin = %d, want 409", got.Code)
	}
	if got := e.do(t, "POST", "/admin/users/"+id+"/status", url.Values{"csrf_token": {csrf}, "status": {"disabled"}}, cookie); got.Code != http.StatusConflict {
		t.Errorf("disable last admin = %d, want 409", got.Code)
	}
}

func TestUsers_DisableBlocksSignIn(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateUser(ctx, e.root, "ed", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := usersCSRF(t, e, cookie)
	id := userID(t, e, "ed")
	if got := e.do(t, "POST", "/admin/users/"+id+"/status", url.Values{"csrf_token": {csrf}, "status": {"disabled"}}, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("disable = %d, want 303", got.Code)
	}
	if _, err := e.ids.SignIn(ctx, "ed", password); err == nil {
		t.Error("disabled account still signs in")
	}
}

func TestUsers_SetPasswordFromThePanel(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateUser(ctx, e.root, "ed", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := usersCSRF(t, e, cookie)
	id := userID(t, e, "ed")
	got := e.do(t, "POST", "/admin/users/"+id+"/password", url.Values{"csrf_token": {csrf}, "password": {"another long passphrase"}}, cookie)
	if got.Code != http.StatusSeeOther {
		t.Fatalf("set password = %d, want 303: %s", got.Code, got.Body.String())
	}
	if _, err := e.ids.SignIn(ctx, "ed", "another long passphrase"); err != nil {
		t.Errorf("new password does not sign in: %v", err)
	}
}

func TestUsers_RevokeOneToken(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ed, err := e.ids.CreateUser(ctx, e.root, "ed", password, "editor")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := e.ids.IssueToken(ctx, ed)
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := usersCSRF(t, e, cookie)
	tokens, err := e.ids.ListTokens(ctx, e.root, ed.ID)
	if err != nil || len(tokens) != 1 {
		t.Fatalf("ListTokens = %d, %v; want 1", len(tokens), err)
	}
	page := e.do(t, "GET", "/admin/users/"+ed.ID+"/tokens", nil, cookie).Body.String()
	if !strings.Contains(page, tokens[0].ID) || strings.Contains(page, plain) {
		t.Fatal("token page must list the token ID and never the secret")
	}
	if got := e.do(t, "POST", "/admin/users/"+ed.ID+"/tokens/"+tokens[0].ID+"/revoke", url.Values{"csrf_token": {csrf}}, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("revoke = %d, want 303", got.Code)
	}
	if _, err := e.ids.Authenticate(ctx, plain); err == nil {
		t.Error("revoked token still authenticates")
	}
}

func TestUsers_NeedUsersManage(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateUser(ctx, e.root, "ed", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "ed")
	if got := e.do(t, "GET", "/admin/users", nil, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("users page for editor = %d, want 403", got.Code)
	}
}

func TestUsers_CreateWithoutCSRFIsForbidden(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	got := e.do(t, "POST", "/admin/users", url.Values{"login": {"ann"}, "password": {"a long passphrase"}, "role": {"editor"}}, cookie)
	if got.Code != http.StatusForbidden {
		t.Fatalf("create without csrf = %d, want 403", got.Code)
	}
}

// Without the built-in roles in the list, a fresh install cannot create an editor in the panel.
func TestUsers_OffersTheBuiltInRoles(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	body := e.do(t, "GET", "/admin/users", nil, cookie).Body.String()
	for _, want := range []string{`<option value="admin"`, `<option value="editor" selected`, `<option value="viewer"`} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	// The account's own page offers its current role as the chosen one.
	_, after, found := strings.Cut(body, `href="/admin/users/`)
	if !found {
		t.Fatal("list links to no account")
	}
	id, _, _ := strings.Cut(after, "/")
	own := e.do(t, "GET", "/admin/users/"+id+"/account", nil, cookie).Body.String()
	if !strings.Contains(own, `<option value="admin" selected`) {
		t.Error("account page does not show the current role")
	}
}

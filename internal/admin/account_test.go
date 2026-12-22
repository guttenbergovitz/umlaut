package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// accountCSRF returns a CSRF token from the account page.
func accountCSRF(t *testing.T, e env, cookie *http.Cookie) string {
	t.Helper()
	return csrfFrom(t, e.do(t, "GET", "/admin/account", nil, cookie).Body.String())
}

func TestAccount_AnySignedInUserCanOpenIt(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateUser(ctx, e.root, "ed", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "ed")
	body := e.do(t, "GET", "/admin/account", nil, cookie)
	if body.Code != http.StatusOK || !strings.Contains(body.Body.String(), `action="/admin/account/password"`) {
		t.Fatalf("account for editor = %d, want 200 with the password form", body.Code)
	}
}

func TestAccount_ChangePasswordNeedsTheCurrentOne(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateUser(ctx, e.root, "ed", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "ed")
	csrf := accountCSRF(t, e, cookie)
	got := e.do(t, "POST", "/admin/account/password", url.Values{"csrf_token": {csrf}, "current": {"wrong"}, "new": {"another long passphrase"}}, cookie)
	if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "current password") {
		t.Fatalf("wrong current = %d, want 422 with the reason", got.Code)
	}
}

func TestAccount_ChangePasswordSignsOut(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateUser(ctx, e.root, "ed", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "ed")
	csrf := accountCSRF(t, e, cookie)
	got := e.do(t, "POST", "/admin/account/password", url.Values{"csrf_token": {csrf}, "current": {password}, "new": {"another long passphrase"}}, cookie)
	if got.Code != http.StatusSeeOther || got.Header().Get("Location") != "/admin/login" {
		t.Fatalf("change = %d to %q, want 303 to sign-in", got.Code, got.Header().Get("Location"))
	}
	if _, err := e.ids.SignIn(ctx, "ed", "another long passphrase"); err != nil {
		t.Errorf("new password does not sign in: %v", err)
	}
}

func TestAccount_RevokesOwnTokenAndNotOthers(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ed, err := e.ids.CreateUser(ctx, e.root, "ed", password, "editor")
	if err != nil {
		t.Fatal(err)
	}
	other, err := e.ids.CreateUser(ctx, e.root, "other", password, "editor")
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := e.ids.IssueToken(ctx, ed)
	_, _ = e.ids.IssueToken(ctx, other)
	cookie := signIn(t, e, "ed")
	csrf := accountCSRF(t, e, cookie)
	mine, _ := e.ids.OwnTokens(ctx, ed)
	theirs, _ := e.ids.OwnTokens(ctx, other)
	if got := e.do(t, "POST", "/admin/account/tokens/"+theirs[0].ID+"/revoke", url.Values{"csrf_token": {csrf}}, cookie); got.Code != http.StatusNotFound {
		t.Fatalf("revoke other's token = %d, want 404", got.Code)
	}
	if got := e.do(t, "POST", "/admin/account/tokens/"+mine[0].ID+"/revoke", url.Values{"csrf_token": {csrf}}, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("revoke own = %d, want 303", got.Code)
	}
	if _, err := e.ids.Authenticate(ctx, plain); err == nil {
		t.Error("own revoked token still authenticates")
	}
}

func TestAccount_ShowsTokenIDsNeverSecrets(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ed, _ := e.ids.CreateUser(ctx, e.root, "ed", password, "editor")
	plain, _ := e.ids.IssueToken(ctx, ed)
	cookie := signIn(t, e, "ed")
	page := e.do(t, "GET", "/admin/account", nil, cookie).Body.String()
	mine, _ := e.ids.OwnTokens(ctx, ed)
	if !strings.Contains(page, mine[0].ID) {
		t.Error("account page does not list the token ID")
	}
	if strings.Contains(page, plain) {
		t.Error("account page shows the token secret")
	}
}

func TestAccount_ChangePasswordWithoutCSRFIsForbidden(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	got := e.do(t, "POST", "/admin/account/password", url.Values{"current": {password}, "new": {"another long passphrase"}}, cookie)
	if got.Code != http.StatusForbidden {
		t.Fatalf("without csrf = %d, want 403", got.Code)
	}
}

// issuedSecret reads the one-time token from an issue response.
func issuedSecret(t *testing.T, body string) string {
	t.Helper()
	const open = `data-token="`
	i := strings.Index(body, open)
	if i < 0 {
		t.Fatal("issue response shows no token")
	}
	rest := body[i+len(open):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		t.Fatal("token attribute is not closed")
	}
	return rest[:end]
}

func TestAccount_IssueShowsTheSecretOnceAndNoStore(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ed, err := e.ids.CreateUser(ctx, e.root, "ed", password, "editor")
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "ed")
	csrf := accountCSRF(t, e, cookie)
	got := e.do(t, "POST", "/admin/account/tokens", url.Values{"csrf_token": {csrf}}, cookie)
	if got.Code != http.StatusOK {
		t.Fatalf("issue = %d, want 200 with the token: %s", got.Code, got.Body.String())
	}
	if !strings.Contains(got.Header().Get("Cache-Control"), "no-store") {
		t.Error("issue response may be cached")
	}
	secret := issuedSecret(t, got.Body.String())
	if _, err := e.ids.Authenticate(ctx, secret); err != nil {
		t.Errorf("issued token does not authenticate: %v", err)
	}
	later := e.do(t, "GET", "/admin/account", nil, cookie).Body.String()
	if strings.Contains(later, secret) {
		t.Error("token secret is shown again after the issue response")
	}
	tokens, _ := e.ids.OwnTokens(ctx, ed)
	if len(tokens) != 1 || !strings.Contains(later, tokens[0].ID) {
		t.Error("account page does not list the issued token by ID")
	}
}

func TestAccount_IssueNeedsCSRF(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	if got := e.do(t, "POST", "/admin/account/tokens", url.Values{}, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("issue without csrf = %d, want 403", got.Code)
	}
}

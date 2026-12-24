package admin_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAdmin_UsersSetEmail(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	csrf := usersCSRF(t, e, cookie)
	id := userID(t, e, "root")

	bad := e.do(t, "POST", "/admin/users/"+id+"/email", url.Values{"csrf_token": {csrf}, "email": {"not-an-email"}}, cookie)
	if bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid email POST = %d, want 422", bad.Code)
	}

	ok := e.do(t, "POST", "/admin/users/"+id+"/email", url.Values{"csrf_token": {csrf}, "email": {"Ann@Example.Test"}}, cookie)
	if ok.Code != http.StatusSeeOther || ok.Header().Get("Location") != "/admin/users" {
		t.Fatalf("valid email POST = %d %q, want 303 /admin/users", ok.Code, ok.Header().Get("Location"))
	}

	page := e.do(t, "GET", "/admin/users", nil, cookie)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "ann@example.test") {
		t.Fatalf("users page = %d, want normalised ann@example.test", page.Code)
	}
}

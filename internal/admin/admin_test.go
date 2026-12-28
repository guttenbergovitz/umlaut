package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/webauth"
)

const password = "a long enough admin password"

type env struct {
	h    http.Handler
	repo *memory.Repo
	ids  *identity.Service
	svc  *content.Service
	root identity.User
}

func newEnv(t *testing.T) env {
	t.Helper()
	return newEnvModel(t, `collections:
  articles:
    label: title
    fields:
      title: {type: text}
      secret: {type: text}
      rank: {type: number}
      published_on: {type: date}
    access_patterns:
      - {name: by_title, sort: title}
      - {name: by_secret, equal: [secret]}
`)
}

func newEnvModel(t *testing.T, yaml string) env {
	t.Helper()
	repo := memory.New()
	ids := identitytest.Service(repo)
	root, err := ids.Bootstrap(context.Background(), "root", password)
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	return env{h: admin.New(ids, svc, nil), repo: repo, ids: ids, svc: svc, root: root}
}

func (e env) do(t *testing.T, method, path string, form url.Values, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequestWithContext(context.Background(), method, path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func signIn(t *testing.T, e env, login string) *http.Cookie {
	t.Helper()
	rec := e.do(t, "POST", "/admin/login", url.Values{"login": {login}, "password": {password}}, nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("sign-in = %d, want 303", rec.Code)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == webauth.SessionCookie {
			return c
		}
	}
	t.Fatal("no session cookie")
	return nil
}

var csrfField = regexp.MustCompile(`name="csrf_token" value="([^"]+)"`)

func TestLoginPage_RendersTheForm(t *testing.T) {
	rec := newEnv(t).do(t, "GET", "/admin/login", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	for _, want := range []string{`action="/admin/login"`, `name="login"`, `type="password"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("login page lacks %q", want)
		}
	}
}

func TestSignIn_SetsSecureCookieAndRedirects(t *testing.T) {
	e := newEnv(t)
	rec := e.do(t, "POST", "/admin/login", url.Values{"login": {"root"}, "password": {password}}, nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/" {
		t.Fatalf("sign-in = %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	var got *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == webauth.SessionCookie {
			got = c
		}
	}
	if got == nil || !got.HttpOnly || got.SameSite != http.SameSiteStrictMode || got.Value == "" {
		t.Fatalf("session cookie = %+v", got)
	}
}

func TestSignIn_WrongPasswordIsRefusedAndAudited(t *testing.T) {
	e := newEnv(t)
	rec := e.do(t, "POST", "/admin/login", url.Values{"login": {"root"}, "password": {"wrong password here"}}, nil)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "Login, password or code is wrong") {
		t.Fatalf("wrong password = %d %.200s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == webauth.SessionCookie {
			t.Fatal("a refused sign-in set a session cookie")
		}
	}
	events, _ := e.repo.ListAudit(context.Background(), 10)
	if len(events) == 0 || events[0].Action != "login.failed" {
		t.Fatalf("audit = %+v, want login.failed", events)
	}
}

func TestSignIn_LimitedAfterRepeatedFailures(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < webauth.MaxFailures; i++ {
		if rec := e.do(t, "POST", "/admin/login", url.Values{"login": {"root"}, "password": {"nope nope nope"}}, nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d, want 401", i+1, rec.Code)
		}
	}
	rec := e.do(t, "POST", "/admin/login", url.Values{"login": {"root"}, "password": {password}}, nil)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("limited sign-in = %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
}

func TestHome_RedirectsToLoginWithoutSession(t *testing.T) {
	rec := newEnv(t).do(t, "GET", "/admin/", nil, nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/login" {
		t.Fatalf("home without session = %d to %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestHome_ShowsUserAndCSRFToken(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	rec := e.do(t, "GET", "/admin/", nil, cookie)
	m := csrfField.FindStringSubmatch(rec.Body.String())
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "root") || m == nil {
		t.Fatalf("home = %d, csrf match %v", rec.Code, m)
	}
}

func TestLogout_NeedsTheCSRFToken(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	if rec := e.do(t, "POST", "/admin/logout", url.Values{}, cookie); rec.Code != http.StatusForbidden {
		t.Fatalf("logout without CSRF = %d, want 403", rec.Code)
	}
	if rec := e.do(t, "GET", "/admin/", nil, cookie); rec.Code != http.StatusOK {
		t.Fatalf("session ended by a refused logout: %d", rec.Code)
	}
}

func TestLogout_EndsTheSession(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	page := e.do(t, "GET", "/admin/", nil, cookie).Body.String()
	m := csrfField.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("no CSRF token on the home page")
	}
	rec := e.do(t, "POST", "/admin/logout", url.Values{"csrf_token": {m[1]}}, cookie)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/login" {
		t.Fatalf("logout = %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	if rec := e.do(t, "GET", "/admin/", nil, cookie); rec.Code != http.StatusSeeOther {
		t.Fatalf("old cookie after logout = %d, want redirect to login", rec.Code)
	}
}

func TestAssets_ServeStylesScriptsAndIcon(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"admin.css", "components.css", "admin.js", "components.js", "favicon.svg"} {
		rec := e.do(t, "GET", "/admin/assets/"+path, nil, nil)
		if rec.Code != http.StatusOK {
			t.Errorf("%s = %d, want 200", path, rec.Code)
		}
	}
	rec := e.do(t, "GET", "/admin/assets/admin.css", nil, nil)
	if !strings.Contains(rec.Body.String(), "--bg:") {
		t.Fatal("admin.css lacks the colour tokens")
	}
}

func TestSignIn_CookieSecureFlagHonoursConfiguredProxies(t *testing.T) {
	e := newEnv(t)
	proxy := netip.MustParseAddr("10.0.0.1")
	h := admin.New(e.ids, e.svc, []netip.Addr{proxy})
	for _, tc := range []struct {
		name    string
		remote  string
		wantSec bool
	}{
		{"trusted proxy https", "10.0.0.1:7000", true},
		{"untrusted client spoof", "203.0.113.30:7000", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), "POST", "/admin/login", strings.NewReader(url.Values{"login": {"root"}, "password": {password}}.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.RemoteAddr = tc.remote
			req.Header.Set("X-Forwarded-Proto", "https")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusSeeOther {
				t.Fatalf("sign in = %d, want 303 (%s)", rec.Code, rec.Body.String())
			}
			var c *http.Cookie
			for _, got := range rec.Result().Cookies() {
				if got.Name == webauth.SessionCookie {
					c = got
				}
			}
			if c == nil || c.Secure != tc.wantSec {
				t.Fatalf("session cookie = %+v, want Secure=%v", c, tc.wantSec)
			}
		})
	}
}

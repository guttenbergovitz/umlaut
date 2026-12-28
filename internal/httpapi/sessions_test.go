package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/webauth"
)

// doSession sends a request with the session cookie and an optional CSRF header.
func doSession(t *testing.T, h http.Handler, method, path, body, cookie, csrf string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: webauth.SessionCookie, Value: cookie})
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func signInSession(t *testing.T, h http.Handler, login, pw string) (cookie, csrf string) {
	t.Helper()
	rec := do(t, h, "POST", "/api/v1/admin/session", `{"login":"`+login+`","password":"`+pw+`"}`, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("session start = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == webauth.SessionCookie {
			cookie = c.Value
			if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
				t.Fatalf("cookie flags = HttpOnly %v SameSite %v", c.HttpOnly, c.SameSite)
			}
		}
	}
	csrf, _ = decode(t, rec)["csrf_token"].(string)
	if cookie == "" || csrf == "" {
		t.Fatalf("no cookie or CSRF token in %s", rec.Body.String())
	}
	return cookie, csrf
}

func TestSessions_CookieWritesNeedTheCSRFToken(t *testing.T) {
	h, _, _ := newAccessServer(t)
	cookie, csrf := signInSession(t, h, "root", accessPassword)

	if rec := doSession(t, h, "GET", "/api/v1/admin/session", "", cookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("session read = %d, want 200", rec.Code)
	}
	if rec := doSession(t, h, "GET", "/api/v1/roles", "", cookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("safe read with cookie = %d, want 200 without CSRF", rec.Code)
	}
	body := `{"slug":"reviewer","name":"Reviewer"}`
	if rec := doSession(t, h, "POST", "/api/v1/roles", body, cookie, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("cookie write without CSRF = %d, want 403", rec.Code)
	}
	if rec := doSession(t, h, "POST", "/api/v1/roles", body, cookie, "wrong"); rec.Code != http.StatusForbidden {
		t.Fatalf("cookie write with wrong CSRF = %d, want 403", rec.Code)
	}
	if rec := doSession(t, h, "POST", "/api/v1/roles", body, cookie, csrf); rec.Code != http.StatusCreated {
		t.Fatalf("cookie write with CSRF = %d, want 201", rec.Code)
	}
}

func TestSessions_BearerTokensNeedNoCSRF(t *testing.T) {
	h, _, _ := newAccessServer(t)
	if rec := do(t, h, "POST", "/api/v1/roles", `{"slug":"reviewer","name":"Reviewer"}`, token); rec.Code != http.StatusCreated {
		t.Fatalf("bearer write = %d, want 201", rec.Code)
	}
}

func TestSessions_LogoutEndsTheSession(t *testing.T) {
	h, _, _ := newAccessServer(t)
	cookie, csrf := signInSession(t, h, "root", accessPassword)
	if rec := doSession(t, h, "DELETE", "/api/v1/admin/session", "", cookie, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("logout without CSRF = %d, want 403", rec.Code)
	}
	if rec := doSession(t, h, "DELETE", "/api/v1/admin/session", "", cookie, csrf); rec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d, want 204", rec.Code)
	}
	if rec := doSession(t, h, "GET", "/api/v1/admin/session", "", cookie, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("ended session = %d, want 401", rec.Code)
	}
}

func TestSessions_DisabledAccountIsSignedOutAtOnce(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	_, ed := tokenFor(t, ids, admin, "ed-sess", "editor")
	cookie, _ := signInSession(t, h, "ed-sess", accessPassword)
	if rec := doSession(t, h, "GET", "/api/v1/admin/session", "", cookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("editor session = %d, want 200", rec.Code)
	}
	if rec := do(t, h, "PUT", "/api/v1/users/"+ed.ID+"/status", `{"status":"disabled"}`, token); rec.Code != http.StatusNoContent {
		t.Fatalf("disable = %d, want 204", rec.Code)
	}
	if rec := doSession(t, h, "GET", "/api/v1/admin/session", "", cookie, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("disabled account session = %d, want 401", rec.Code)
	}
}

func TestSessions_SignInFailuresShareTheRateLimit(t *testing.T) {
	h, _, _ := newAccessServer(t)
	for i := 0; i < 10; i++ {
		do(t, h, "POST", "/api/v1/admin/session", `{"login":"root","password":"wrong password here"}`, "")
	}
	if rec := do(t, h, "POST", "/api/v1/admin/session", `{"login":"root","password":"`+accessPassword+`"}`, ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("locked session start = %d, want 429", rec.Code)
	}
}

func TestSessions_CookieSecureFlagHonoursConfiguredProxies(t *testing.T) {
	proxy := netip.MustParseAddr("10.0.0.1")
	cases := []struct {
		name    string
		remote  string
		proto   string
		wantSec bool
	}{
		{"trusted proxy https", "10.0.0.1:9000", "https", true},
		{"untrusted client spoof", "203.0.113.20:9000", "https", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, _, _ := newAccessServerWith(t, TrustedProxies(proxy))
			req := httptest.NewRequestWithContext(context.Background(), "POST", "/api/v1/admin/session", strings.NewReader(`{"login":"root","password":"`+accessPassword+`"}`))
			req.Header.Set("Content-Type", "application/json")
			req.RemoteAddr = tc.remote
			req.Header.Set("X-Forwarded-Proto", tc.proto)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusCreated {
				t.Fatalf("start session = %d, want 201 (%s)", rec.Code, rec.Body.String())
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

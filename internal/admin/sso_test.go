package admin_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/oidc"
)

type fakeSSO struct {
	id          oidc.Identity
	completeErr error
}

func (f *fakeSSO) Begin(context.Context) (string, error) {
	return "https://idp.test/authorize?state=abc", nil
}

func (f *fakeSSO) Complete(context.Context, string, string) (oidc.Identity, error) {
	return f.id, f.completeErr
}

func (f *fakeSSO) Policy() identity.SSOPolicy { return identity.SSOPolicy{} }

func ssoEnv(t *testing.T, sso admin.SSO) env {
	t.Helper()
	e := newEnv(t)
	e.h = admin.New(e.ids, e.svc, nil, admin.WithSSO(sso))
	return e
}

func ssoAudit(t *testing.T, e env, action, detail string) bool {
	t.Helper()
	evs, err := e.ids.Audit(context.Background(), e.root, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range evs {
		if ev.Action == action && ev.Detail == detail {
			return true
		}
	}
	return false
}

func TestSSO_OffByDefault(t *testing.T) {
	e := newEnv(t)
	if rec := e.do(t, http.MethodGet, "/admin/sso/start", nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("start without SSO = %d, want 404", rec.Code)
	}
	if rec := e.do(t, http.MethodGet, "/admin/login", nil, nil); strings.Contains(rec.Body.String(), "/admin/sso/start") {
		t.Fatal("sign-in page shows the SSO button without SSO")
	}
}

func TestSSO_ButtonAndStartRedirect(t *testing.T) {
	e := ssoEnv(t, &fakeSSO{})
	if rec := e.do(t, http.MethodGet, "/admin/login", nil, nil); !strings.Contains(rec.Body.String(), "/admin/sso/start") {
		t.Fatal("sign-in page has no SSO button")
	}
	rec := e.do(t, http.MethodGet, "/admin/sso/start", nil, nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "https://idp.test/authorize?state=abc" {
		t.Fatalf("start = %d to %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestSSO_RefusalsAreAuditedWithoutDetails(t *testing.T) {
	cases := []struct {
		name   string
		sso    *fakeSSO
		path   string
		detail string
	}{
		{"provider error", &fakeSSO{}, "/admin/sso/callback?error=access_denied", "provider-error"},
		{"state unknown or reused", &fakeSSO{completeErr: oidc.ErrInvalidState}, "/admin/sso/callback?state=x&code=c", "invalid-state"},
		{"bad token", &fakeSSO{completeErr: oidc.ErrInvalidNonce}, "/admin/sso/callback?state=x&code=c", "invalid-token"},
		{"unlinked address", &fakeSSO{id: oidc.Identity{Issuer: "https://idp.test", Subject: "s-9", Email: "nobody@example.test", EmailVerified: true}},
			"/admin/sso/callback?state=x&code=c", "not-linked"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := ssoEnv(t, c.sso)
			rec := e.do(t, http.MethodGet, c.path, nil, nil)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
			if strings.Contains(rec.Body.String(), "nobody@example.test") {
				t.Fatal("refusal page shows the address")
			}
			if !ssoAudit(t, e, "sso.refused", c.detail) {
				t.Fatalf("no sso.refused audit with detail %q", c.detail)
			}
		})
	}
}

func TestSSO_LinkedAccountSignsInWithCookie(t *testing.T) {
	ctx := context.Background()
	e := ssoEnv(t, &fakeSSO{id: oidc.Identity{Issuer: "https://idp.test", Subject: "s-1", Email: "ann@example.test", EmailVerified: true}})
	ann, err := e.repo.CreateUser(ctx, identity.User{Login: "ann", Role: "editor", Status: identity.StatusActive, Email: "ann@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if lerr := e.repo.LinkIdentity(ctx, identity.Link{Issuer: "https://idp.test", Subject: "s-1", UserID: ann.ID}); lerr != nil {
		t.Fatal(lerr)
	}
	rec := e.do(t, http.MethodGet, "/admin/sso/callback?state=x&code=c", nil, nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/" {
		t.Fatalf("callback = %d to %q; want 303 to /admin/", rec.Code, rec.Header().Get("Location"))
	}
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Value != "" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("no session cookie")
	}
	if rec := e.do(t, http.MethodGet, "/admin/", nil, cookie); rec.Code != http.StatusOK {
		t.Fatalf("panel with SSO session = %d", rec.Code)
	}
	if !ssoAudit(t, e, "sso.session.start", "role=editor") {
		t.Fatal("no audited role on the SSO session")
	}
}

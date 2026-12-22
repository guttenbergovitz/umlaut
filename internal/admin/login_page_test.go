package admin_test

import (
	"strings"
	"testing"
)

func TestLoginPage_ShowsTheWorkspaceIntroAndUsernameField(t *testing.T) {
	e := newEntriesEnv(t)
	body := e.do(t, "GET", "/admin/login", nil, nil).Body.String()
	for _, want := range []string{
		`<p class="eyebrow">Editorial workspace</p>`,
		`<h1>Welcome back.</h1>`,
		`<p class="login-intro">Sign in to manage your content.</p>`,
		`for="login"`, `>Username</label>`,
		`<p class="login-footer">A little order, kept.</p>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("login page missing %q", want)
		}
	}
}

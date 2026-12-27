package admin_test

import (
	"net/url"
	"strings"
	"testing"
)

func TestHistory_NamesWhoSaved(t *testing.T) {
	e := newRelationsEnv(t)
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/authors/new", nil, cookie).Body.String())
	got := e.do(t, "POST", "/admin/authors/new", url.Values{"csrf_token": {csrf}, "name": {"Ana"}}, cookie)
	page := e.do(t, "GET", got.Header().Get("Location")+"/revisions", nil, cookie)
	if !strings.Contains(page.Body.String(), "by root") {
		t.Errorf("history = %d, lacks the author", page.Code)
	}
}

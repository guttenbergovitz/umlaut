package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

var revisionField = regexp.MustCompile(`name="revision" value="(\d+)"`)

func revisionOf(t *testing.T, body string) string {
	t.Helper()
	m := revisionField.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no revision in the form: %s", body)
	}
	return m[1]
}

// Two people open one record. The second save must not silently replace the first.
func TestSave_RefusesAFormOlderThanTheDraft(t *testing.T) {
	e := newRelationsEnv(t)
	id := makeAuthor(t, e, "Ana")
	cookie := signIn(t, e, "root")
	path := "/admin/authors/" + id
	page := e.do(t, "GET", path, nil, cookie).Body.String()
	form := func(name, revision string) url.Values {
		return url.Values{"csrf_token": {csrfFrom(t, page)}, "name": {name}, "revision": {revision}}
	}
	opened := revisionOf(t, page)
	stored := func() any {
		rec, err := e.svc.Get(context.Background(), "authors", id, false)
		if err != nil {
			t.Fatal(err)
		}
		return rec.Data["name"]
	}

	if got := e.do(t, "POST", path, form("First", opened), cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("first save = %d", got.Code)
	}
	second := e.do(t, "POST", path, form("Second", opened), cookie)
	body := second.Body.String()
	if second.Code != http.StatusConflict || stored() != "First" {
		t.Fatalf("stale save = %d, stored %v", second.Code, stored())
	}
	if !strings.Contains(body, `value="Second"`) || !strings.Contains(body, "Someone else saved") {
		t.Fatal("the refused page lost what was typed or does not say why")
	}
	// A round trip that only redraws the form must not make it look current.
	redrawn := e.do(t, "POST", path+"/edit", url.Values{"csrf_token": {csrfFrom(t, page)}, "name": {"Second"}, "revision": {opened}, "op": {"refresh"}}, cookie)
	if revisionOf(t, redrawn.Body.String()) != opened {
		t.Error("redrawing the form moved its revision")
	}
	// Saving again, having been told, replaces the other version.
	if got := e.do(t, "POST", path, form("Second", revisionOf(t, body)), cookie); got.Code != http.StatusSeeOther || stored() != "Second" {
		t.Fatalf("informed save = %d, stored %v", got.Code, stored())
	}
}

func TestTranslation_RefusesAFormOlderThanTheDraft(t *testing.T) {
	e := newEnvModel(t, translatedModel)
	cookie := signIn(t, e, "root")
	rec, err := e.svc.Create(context.Background(), "articles", map[string]any{"title": "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	page := "/admin/records/" + rec.ID + "/translations/pl"
	body := e.do(t, "GET", page, nil, cookie).Body.String()
	post := func(title, revision string) int {
		got := e.do(t, "POST", page, url.Values{"csrf_token": {csrfFrom(t, body)}, "title": {title}, "revision": {revision}}, cookie)
		return got.Code
	}
	opened := revisionOf(t, body)
	if first, second := post("Pierwszy", opened), post("Drugi", opened); first != http.StatusSeeOther || second != http.StatusConflict {
		t.Fatalf("saves = %d, %d; want 303 then 409", first, second)
	}
}

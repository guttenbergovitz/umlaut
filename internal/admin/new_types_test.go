package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestEditor_InputsForTheNewFieldTypes(t *testing.T) {
	e := newEnvModel(t, `collections:
  articles:
    fields:
      count: {type: integer}
      mail: {type: email}
      link: {type: url}
      tags: {type: select, multiple: true, options: [web, social]}
`)
	cookie := signIn(t, e, "root")
	form := e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String()
	for _, want := range []string{`type="number"`, `step="1"`, `type="email"`, `type="url"`, `type="checkbox" name="tags" value="web"`} {
		if !strings.Contains(form, want) {
			t.Errorf("form lacks %s", want)
		}
	}
	post := url.Values{"csrf_token": {csrfFrom(t, form)}, "count": {"7"}, "mail": {"a@example.org"}, "link": {"javascript:alert(1)"}, "tags": {"web", "social"}}
	refused := e.do(t, "POST", "/admin/articles/new", post, cookie)
	body := refused.Body.String()
	if refused.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "http or https") || !strings.Contains(body, `value="social" checked`) {
		t.Fatalf("a script link was not refused with the choices kept: %d", refused.Code)
	}
	post.Set("link", "https://example.org")
	saved := e.do(t, "POST", "/admin/articles/new", post, cookie)
	if saved.Code != http.StatusSeeOther {
		t.Fatalf("save = %d %s", saved.Code, saved.Body.String())
	}
	id := strings.TrimPrefix(saved.Header().Get("Location"), "/admin/articles/")
	rec, err := e.svc.Get(context.Background(), "articles", id, false)
	if err != nil || rec.Data["count"] != float64(7) || !reflect.DeepEqual(rec.Data["tags"], []any{"web", "social"}) {
		t.Fatalf("stored = %#v %v", rec.Data, err)
	}
	page := e.do(t, "GET", "/admin/articles/"+id, nil, cookie).Body.String()
	if !strings.Contains(page, `value="web" checked`) {
		t.Error("stored choices are not ticked")
	}
}

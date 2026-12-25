package admin_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestPanel_DeleteMovesToTheTrash(t *testing.T) {
	e := newEnvModel(t, `collections:
  articles:
    label: title
    fields:
      title: {type: text}
`)
	ctx := context.Background()
	cookie := signIn(t, e, "root")
	one, _ := e.svc.Create(ctx, "articles", map[string]any{"title": "First one"})
	two, _ := e.svc.Create(ctx, "articles", map[string]any{"title": "Second one"})

	editor := e.do(t, "GET", "/admin/articles/"+one.ID, nil, cookie).Body.String()
	if !strings.Contains(editor, `action="/admin/articles/`+one.ID+`/trash"`) || !strings.Contains(editor, "Move to trash") {
		t.Fatal("the editor does not offer the trash")
	}
	csrf := csrfFrom(t, editor)
	e.do(t, "POST", "/admin/articles/"+one.ID+"/trash", url.Values{"csrf_token": {csrf}}, cookie)
	bulkPost(t, e, cookie, csrf, "delete", two.ID)

	list := e.do(t, "GET", "/admin/articles", nil, cookie).Body.String()
	if strings.Contains(list, "First one") || strings.Contains(list, "Second one") || !strings.Contains(list, `href="/admin/articles/trash"`) {
		t.Error("trashed records are still listed, or the list does not link to the trash")
	}
	trash := e.do(t, "GET", "/admin/articles/trash", nil, cookie).Body.String()
	if !strings.Contains(trash, "First one") || !strings.Contains(trash, "Second one") {
		t.Error("the trash does not hold both records")
	}
	got := e.do(t, "GET", "/admin/articles/"+one.ID, nil, cookie)
	if got.Code != 303 || got.Header().Get("Location") != "/admin/articles/trash" {
		t.Errorf("editor of a trashed record = %d %s, want a redirect to the trash", got.Code, got.Header().Get("Location"))
	}
}

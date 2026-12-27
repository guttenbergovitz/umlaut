package admin_test

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// A new form shows the defaults; what the editor clears stays clear; a hidden field gets its default.
func TestDefaults_InTheNewForm(t *testing.T) {
	model, err := schema.Load([]byte(`collections:
  notes:
    fields:
      title:
        type: text
        default: Untitled
      stars:
        type: integer
        default: 3
      origin:
        type: text
        hidden: true
        default: panel
`))
	if err != nil {
		t.Fatal(err)
	}
	base := newRelationsEnv(t)
	svc := content.NewService(model, content.NewMemoryRepository())
	e := env{h: admin.New(base.ids, svc, nil), ids: base.ids, svc: svc}
	cookie := signIn(t, e, "root")
	page := e.do(t, "GET", "/admin/notes/new", nil, cookie).Body.String()
	for _, want := range []string{`value="Untitled"`, `value="3"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the new form lacks %s", want)
		}
	}
	got := e.do(t, "POST", "/admin/notes/new", url.Values{"csrf_token": {csrfFrom(t, page)}, "title": {""}, "stars": {"5"}}, cookie)
	id := strings.TrimPrefix(got.Header().Get("Location"), "/admin/notes/")
	rec, err := svc.Get(context.Background(), "notes", id, false)
	if err != nil {
		t.Fatalf("create = %d: %v", got.Code, err)
	}
	if rec.Data["title"] != nil || rec.Data["stars"] != float64(5) || rec.Data["origin"] != "panel" {
		t.Errorf("saved = %v", rec.Data)
	}
}

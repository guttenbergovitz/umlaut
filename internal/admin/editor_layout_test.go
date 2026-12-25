package admin_test

import (
	"context"
	"strings"
	"testing"
)

func TestEditorLayout_ModelOrderSidebarAndSearchSection(t *testing.T) {
	e := newEnvModel(t, `collections:
  articles:
    seo: true
    fields:
      title: {type: text}
      body: {type: textarea}
      author: {type: text, placement: sidebar}
`)
	cookie := signIn(t, e, "root")
	rec, err := e.svc.Create(context.Background(), "articles", map[string]any{"title": "T"})
	if err != nil {
		t.Fatal(err)
	}
	page := e.do(t, "GET", "/admin/articles/"+rec.ID, nil, cookie).Body.String()
	last := 0
	for _, mark := range []string{"data-editor-form", `name="title"`, `name="body"`, "Search engines", `name="seo_title"`, "data-publish-panel", "data-save-draft", `form="publish-form"`, "editor-sidebar", `name="author"`} {
		at := strings.Index(page, mark)
		if at < last {
			t.Fatalf("%q missing or out of order", mark)
		}
		last = at
	}
	// The publish forms stand outside the record form, because forms cannot nest.
	if strings.Index(page, `id="publish-form"`) > strings.Index(page, "data-editor-form") {
		t.Error("publish form is nested in the record form")
	}
}

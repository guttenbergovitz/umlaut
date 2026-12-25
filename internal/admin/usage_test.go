package admin_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

func TestUsage_ListsReferringRecordsTheViewerMayRead(t *testing.T) {
	e := newEnvModel(t, `collections:
  authors:
    label: name
    fields:
      name: {type: text}
  articles:
    label: title
    fields:
      title: {type: text}
      author: {type: relation, to: authors, label: Written by}
`)
	ctx := context.Background()
	ada, err := e.svc.Create(ctx, "authors", map[string]any{"name": "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	root := signIn(t, e, "root")
	editor := e.do(t, "GET", "/admin/authors/"+ada.ID, nil, root).Body.String()
	page := "/admin/records/" + ada.ID + "/usage"
	if !strings.Contains(editor, `href="`+page+`"`) {
		t.Fatal("the editor does not link to where the record is used")
	}
	if body := e.do(t, "GET", page, nil, root).Body.String(); !strings.Contains(body, "Nothing uses this record") {
		t.Fatal("an unused record should say so")
	}
	art, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Secret plans", "author": ada.ID})
	if err != nil {
		t.Fatal(err)
	}
	body := e.do(t, "GET", page, nil, root).Body.String()
	for _, want := range []string{"Secret plans", `href="/admin/articles/` + art.ID + `"`, "Written by"} {
		if !strings.Contains(body, want) {
			t.Errorf("usage page lacks %q", want)
		}
	}

	if _, err = e.ids.CreateRole(ctx, e.root, "bio", "Bio", ""); err != nil {
		t.Fatal(err)
	}
	if err = e.ids.SetGrant(ctx, e.root, "bio", "authors", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if _, err = e.ids.CreateUser(ctx, e.root, "bio1", password, "bio"); err != nil {
		t.Fatal(err)
	}
	got := e.do(t, "GET", page, nil, signIn(t, e, "bio1"))
	limited := got.Body.String()
	if got.Code != http.StatusOK || strings.Contains(limited, "Secret plans") || strings.Contains(limited, art.ID) {
		t.Fatalf("= %d, leaks a record the viewer may not read", got.Code)
	}
	if !strings.Contains(limited, "records you cannot open") {
		t.Error("the page should not claim the record is unused")
	}
}

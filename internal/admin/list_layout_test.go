package admin_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestList_ShowsTitleStatusAndPublicationNotIDs(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	ctx := context.Background()
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Readable"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = e.svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "Readable, edited"}); err != nil {
		t.Fatal(err)
	}
	body := e.do(t, "GET", "/admin/articles", url.Values{}, cookie).Body.String()
	for _, want := range []string{"Readable, edited", "Unpublished changes", "<time datetime=", "data-bulk-form", `name="ids"`} {
		if !strings.Contains(body, want) {
			t.Errorf("list lacks %q", want)
		}
	}
	if strings.Contains(body, ">"+rec.ID+"<") {
		t.Error("list shows the raw ID")
	}
}

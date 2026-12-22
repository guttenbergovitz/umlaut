package admin_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// rowFor returns the dashboard row of a type, or "" when the page has none.
func rowFor(body, typ string) string {
	marker := fmt.Sprintf(`data-type=%q`, typ)
	i := strings.Index(body, marker)
	if i < 0 {
		return ""
	}
	end := strings.Index(body[i:], "</li>")
	return body[i : i+end]
}

func TestDashboard_CountsMatchTheList(t *testing.T) {
	e := newEntriesEnv(t)
	ctx := context.Background()
	ana, _ := e.svc.Create(ctx, "articles", map[string]any{"title": "A"})
	if _, err := e.svc.Create(ctx, "articles", map[string]any{"title": "B"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Publish(ctx, "articles", ana.ID); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	row := rowFor(e.do(t, "GET", "/admin/", nil, cookie).Body.String(), "articles")
	for _, want := range []string{`data-total="2"`, `data-published="1"`, `data-draft="1"`} {
		if !strings.Contains(row, want) {
			t.Errorf("articles row = %q, want %s", row, want)
		}
	}
}

func TestDashboard_OwnScopeCountsOnlyTheViewersRecords(t *testing.T) {
	e := newEntriesEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "mine", "Mine", ""); err != nil {
		t.Fatal(err)
	}
	for _, act := range []identity.Action{identity.ActionRead, identity.ActionCreate} {
		if err := e.ids.SetGrant(ctx, e.root, "mine", "articles", act, identity.ScopeOwn); err != nil {
			t.Fatal(err)
		}
	}
	mo, err := e.ids.CreateUser(ctx, e.root, "mo", password, "mine")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Create(ctx, "articles", map[string]any{"title": "root's"}); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "mo")
	if _, err := e.svc.CreateOwned(ctx, "articles", map[string]any{"title": "mo's"}, mo.ID); err != nil {
		t.Fatal(err)
	}
	row := rowFor(e.do(t, "GET", "/admin/", nil, cookie).Body.String(), "articles")
	if !strings.Contains(row, `data-total="1"`) {
		t.Errorf("own-scope row = %q, want the viewer's one record only", row)
	}
}

func TestDashboard_ShowsTotalsAndTheTypesWithDrafts(t *testing.T) {
	e := newEntriesEnv(t)
	ctx := context.Background()
	ana, _ := e.svc.Create(ctx, "articles", map[string]any{"title": "A"})
	if _, err := e.svc.Create(ctx, "articles", map[string]any{"title": "B"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Publish(ctx, "articles", ana.ID); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	body := e.do(t, "GET", "/admin/", nil, cookie).Body.String()
	for _, want := range []string{"Total entries", "Drafts &amp; changes", "Needs attention", `class="dashboard-type-row__counts">1 draft<`} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard missing %q", want)
		}
	}
	if strings.Contains(body, "All collection entries are published") {
		t.Error("the dashboard says everything is published while a draft exists")
	}
}

func TestDashboard_HasOverviewNavAndCollections(t *testing.T) {
	e := newEntriesEnv(t)
	cookie := signIn(t, e, "root")
	body := e.do(t, "GET", "/admin/", nil, cookie).Body.String()
	for _, want := range []string{"Overview", "<h2>Collections</h2>", `class="dashboard-type-row__counts">0 / 0 published`, `class="dashboard-type-row__new"`} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard missing %q", want)
		}
	}
}

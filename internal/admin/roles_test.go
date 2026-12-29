package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// rolesCSRF returns a CSRF token from the roles page.
func rolesCSRF(t *testing.T, e env, cookie *http.Cookie) string {
	t.Helper()
	return csrfFrom(t, e.do(t, "GET", "/admin/roles", nil, cookie).Body.String())
}

func TestRoles_ListShowsBuiltInAndCustomRoles(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	body := e.do(t, "GET", "/admin/roles", nil, cookie).Body.String()
	for _, slug := range []string{"admin", "editor", "viewer"} {
		if !strings.Contains(body, slug) {
			t.Errorf("roles page does not list %s", slug)
		}
	}
	if !strings.Contains(body, `action="/admin/roles"`) {
		t.Error("roles page has no create form")
	}
}

func TestRoles_CreateAddsARole(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	csrf := rolesCSRF(t, e, cookie)
	got := e.do(t, "POST", "/admin/roles", url.Values{"csrf_token": {csrf}, "slug": {"reviewer"}, "name": {"Reviewer"}}, cookie)
	if got.Code != http.StatusSeeOther {
		t.Fatalf("create = %d, want 303: %s", got.Code, got.Body.String())
	}
	roles, _ := e.ids.ListRoles(context.Background(), e.root)
	found := false
	for _, r := range roles {
		found = found || r.Slug == "reviewer"
	}
	if !found {
		t.Error("created role is not listed")
	}
}

func TestRoles_CreateReportsEachRefusal(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	csrf := rolesCSRF(t, e, cookie)
	if got := e.do(t, "POST", "/admin/roles", url.Values{"csrf_token": {csrf}, "slug": {"Bad Slug"}, "name": {"X"}}, cookie); got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "lower-case") {
		t.Errorf("bad slug = %d, want 422 with the rule", got.Code)
	}
	if got := e.do(t, "POST", "/admin/roles", url.Values{"csrf_token": {csrf}, "slug": {"editor"}, "name": {"Editor"}}, cookie); got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "already exists") {
		t.Errorf("taken slug = %d, want 409 with the reason", got.Code)
	}
}

func TestRoles_MatrixShowsTheServiceView(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "reviewer", "Reviewer", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetGrant(ctx, e.root, "reviewer", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	body := e.do(t, "GET", "/admin/roles/reviewer/types/articles", nil, cookie).Body.String()
	if !strings.Contains(body, `name="action_read"`) || !strings.Contains(body, `name="field_secret"`) {
		t.Fatal("matrix lacks the action or field controls")
	}
	if !strings.Contains(body, `name="action_read"`) || !strings.Contains(body, `value="all" selected>all</option>`) {
		t.Error("matrix does not show the stored read scope as selected")
	}
}

func TestRoles_SaveMatrixChangesGrantsAndFieldRules(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "reviewer", "Reviewer", ""); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/roles/reviewer/types/articles", nil, cookie).Body.String())
	form := url.Values{
		"csrf_token":     {csrf},
		"action_read":    {"all"},
		"action_update":  {"own"},
		"action_create":  {"none"},
		"action_delete":  {"none"},
		"action_publish": {"none"},
		"field_secret":   {"hidden"},
	}
	if got := e.do(t, "POST", "/admin/roles/reviewer/types/articles", form, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("save = %d, want 303: %s", got.Code, got.Body.String())
	}
	grants, rules, err := e.ids.RoleType(ctx, e.root, "reviewer", "articles")
	if err != nil {
		t.Fatal(err)
	}
	if grants[identity.ActionRead] != identity.ScopeAll || grants[identity.ActionUpdate] != identity.ScopeOwn {
		t.Errorf("grants = %v, want read all and update own", grants)
	}
	if rules["secret"] != identity.FieldHidden {
		t.Errorf("secret rule = %v, want hidden", rules["secret"])
	}
}

var selectedOption = regexp.MustCompile(`(?s)<select[^>]* name="([^"]+)"[^>]*>[^/]*?(?:<option value="[^"]*">[^<]*</option>\s*)*<option value="([^"]+)" selected`)

// The page posts every row, so it has to show the rights in force: saving it unchanged keeps them.
func TestRoles_SavingABuiltInRoleUnchangedKeepsItsRights(t *testing.T) {
	e, _ := inbox(t)
	ctx := context.Background()
	cookie := signIn(t, e, "root")
	actions := []identity.Action{
		identity.ActionCreate, identity.ActionRead, identity.ActionUpdate, identity.ActionDelete, identity.ActionPublish, identity.ActionApprove,
	}
	typ := e.svc.TypeNames()[0]
	for _, role := range []string{"editor", "viewer"} {
		u, err := e.ids.CreateUser(ctx, e.root, role+"-user", password, role)
		if err != nil {
			t.Fatal(err)
		}
		rights := func() (out []identity.Scope) {
			for _, act := range actions {
				onType, terr := e.ids.Scope(ctx, u, typ, act)
				onForm, ferr := e.ids.GrantedScope(ctx, u, "contact", act)
				if terr != nil || ferr != nil {
					t.Fatal(terr, ferr)
				}
				out = append(out, onType, onForm)
			}
			return out
		}
		before := rights()
		for _, name := range []string{typ, "contact"} {
			path := "/admin/roles/" + role + "/types/" + name
			page := e.do(t, "GET", path, nil, cookie).Body.String()
			form := url.Values{"csrf_token": {csrfFrom(t, page)}}
			for _, m := range selectedOption.FindAllStringSubmatch(page, -1) {
				form.Set(m[1], m[2])
			}
			if form.Get("action_read") == "" {
				t.Fatalf("no read scope on %s", path)
			}
			if got := e.do(t, "POST", path, form, cookie); got.Code != http.StatusSeeOther {
				t.Fatalf("save %s = %d", path, got.Code)
			}
		}
		if after := rights(); !slices.Equal(before, after) {
			t.Errorf("%s: rights %v became %v", role, before, after)
		}
	}
	if page := e.do(t, "GET", "/admin/roles/admin/types/"+typ, nil, cookie).Body.String(); strings.Contains(page, `value="none" selected`) {
		t.Error("the administrator's page should show full access")
	}
}

func TestRoles_SaveRefusesAnUnknownOption(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "reviewer", "Reviewer", ""); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/roles/reviewer/types/articles", nil, cookie).Body.String())
	got := e.do(t, "POST", "/admin/roles/reviewer/types/articles", url.Values{"csrf_token": {csrf}, "action_read": {"everyone"}}, cookie)
	if got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown scope = %d, want 422", got.Code)
	}
}

func TestRoles_BuiltInRoleCannotBeDeleted(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	csrf := rolesCSRF(t, e, cookie)
	got := e.do(t, "POST", "/admin/roles/editor/delete", url.Values{"csrf_token": {csrf}}, cookie)
	if got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "cannot be deleted") {
		t.Fatalf("delete built-in = %d, want 409 with the reason", got.Code)
	}
}

func TestRoles_RoleInUseCannotBeDeleted(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "reviewer", "Reviewer", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "rv", password, "reviewer"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := rolesCSRF(t, e, cookie)
	got := e.do(t, "POST", "/admin/roles/reviewer/delete", url.Values{"csrf_token": {csrf}}, cookie)
	if got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "still has users") {
		t.Fatalf("delete role in use = %d, want 409 with the reason", got.Code)
	}
}

func TestRoles_UnusedCustomRoleIsDeleted(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "reviewer", "Reviewer", ""); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := rolesCSRF(t, e, cookie)
	if got := e.do(t, "POST", "/admin/roles/reviewer/delete", url.Values{"csrf_token": {csrf}}, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d, want 303", got.Code)
	}
	roles, _ := e.ids.ListRoles(ctx, e.root)
	for _, r := range roles {
		if r.Slug == "reviewer" {
			t.Error("deleted role is still listed")
		}
	}
}

func TestRoles_AdministratorAccessIsFixed(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/roles/admin/types/articles", nil, cookie).Body.String())
	got := e.do(t, "POST", "/admin/roles/admin/types/articles", url.Values{"csrf_token": {csrf}, "action_read": {"none"}}, cookie)
	if got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "fixed") {
		t.Fatalf("change admin = %d, want 409 with the reason", got.Code)
	}
}

func TestRoles_NeedUsersManage(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateUser(ctx, e.root, "plain", password, "editor"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "plain")
	if got := e.do(t, "GET", "/admin/roles", nil, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("roles page for editor = %d, want 403", got.Code)
	}
}

func TestRoles_SaveWithoutCSRFIsForbidden(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.ids.CreateRole(ctx, e.root, "reviewer", "Reviewer", ""); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	if got := e.do(t, "POST", "/admin/roles/reviewer/types/articles", url.Values{"action_read": {"all"}}, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("save without csrf = %d, want 403", got.Code)
	}
}

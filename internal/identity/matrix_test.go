package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
)

func matrixSetup(t *testing.T) (*identity.Service, identity.User) {
	t.Helper()
	ctx := context.Background()
	svc := identitytest.Service(memory.New())
	admin, err := svc.Bootstrap(ctx, "root", strong)
	if err != nil {
		t.Fatal(err)
	}
	return svc, admin
}

func TestBuiltInDefaultsMatchTheReference(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	editor, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	viewer, _ := svc.CreateUser(ctx, admin, "vi", strong, "viewer")

	cases := []struct {
		who    identity.User
		action identity.Action
		want   identity.Scope
	}{
		{admin, identity.ActionDelete, identity.ScopeAll},
		{editor, identity.ActionCreate, identity.ScopeAll},
		{editor, identity.ActionPublish, identity.ScopeAll},
		{editor, identity.ActionDelete, identity.ScopeNone},
		{viewer, identity.ActionRead, identity.ScopeAll},
		{viewer, identity.ActionCreate, identity.ScopeNone},
	}
	for _, c := range cases {
		got, err := svc.Scope(ctx, c.who, "articles", c.action)
		if err != nil || got != c.want {
			t.Errorf("%s %s = %v, %v; want %v", c.who.Role, c.action, got, err, c.want)
		}
	}
	if got, _ := svc.Scope(ctx, identity.User{}, "articles", identity.ActionRead); got != identity.ScopeNone {
		t.Errorf("anonymous scope = %v, want none", got)
	}
}

func TestCustomRoleDeniesEverythingUntilGranted(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	if _, err := svc.CreateRole(ctx, admin, "copywriter", "Copywriter", "writes copy"); err != nil {
		t.Fatal(err)
	}
	cw, _ := svc.CreateUser(ctx, admin, "cw", strong, "copywriter")
	if got, _ := svc.Scope(ctx, cw, "articles", identity.ActionRead); got != identity.ScopeNone {
		t.Fatalf("ungranted custom role read = %v, want none", got)
	}
	if err := svc.SetGrant(ctx, admin, "copywriter", "articles", identity.ActionCreate, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Scope(ctx, cw, "articles", identity.ActionCreate); got != identity.ScopeAll {
		t.Fatalf("granted create = %v, want all", got)
	}
	if got, _ := svc.Scope(ctx, cw, "pages", identity.ActionCreate); got != identity.ScopeNone {
		t.Fatalf("grant leaked to another type: %v", got)
	}
}

func TestGrantOverridesABuiltInDefaultForOneType(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	editor, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	if err := svc.SetGrant(ctx, admin, "editor", "articles", identity.ActionPublish, identity.ScopeNone); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Scope(ctx, editor, "articles", identity.ActionPublish); got != identity.ScopeNone {
		t.Fatalf("editor publish on articles = %v, want none", got)
	}
	if got, _ := svc.Scope(ctx, editor, "pages", identity.ActionPublish); got != identity.ScopeAll {
		t.Fatalf("editor publish on pages = %v, want the default all", got)
	}
}

func TestAdminGrantsAreFixed(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	if err := svc.SetGrant(ctx, admin, "admin", "articles", identity.ActionRead, identity.ScopeNone); !errors.Is(err, identity.ErrAdminFixed) {
		t.Fatalf("SetGrant on admin = %v, want ErrAdminFixed", err)
	}
	if got, _ := svc.Scope(ctx, admin, "articles", identity.ActionDelete); got != identity.ScopeAll {
		t.Fatalf("admin lost access: %v", got)
	}
}

func TestBuiltInRolesCannotBeDeletedAndUsedRolesCannotGo(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	if err := svc.DeleteRole(ctx, admin, "editor"); !errors.Is(err, identity.ErrBuiltinRole) {
		t.Fatalf("delete built-in = %v, want ErrBuiltinRole", err)
	}
	_, _ = svc.CreateRole(ctx, admin, "reviewer", "Reviewer", "")
	rv, _ := svc.CreateUser(ctx, admin, "rv", strong, "reviewer")
	if err := svc.DeleteRole(ctx, admin, "reviewer"); !errors.Is(err, identity.ErrRoleInUse) {
		t.Fatalf("delete used role = %v, want ErrRoleInUse", err)
	}
	if err := svc.SetRole(ctx, admin, rv.ID, "viewer"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteRole(ctx, admin, "reviewer"); err != nil {
		t.Fatalf("delete unused role = %v", err)
	}
}

func TestRoleManagementNeedsAdministrator(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	editor, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	if _, err := svc.CreateRole(ctx, editor, "x", "X", ""); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("editor CreateRole = %v, want ErrForbidden", err)
	}
	if err := svc.SetGrant(ctx, editor, "viewer", "articles", identity.ActionRead, identity.ScopeNone); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("editor SetGrant = %v, want ErrForbidden", err)
	}
}

func TestRoleInputsAreValidated(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	if _, err := svc.CreateRole(ctx, admin, "Bad Slug", "X", ""); !errors.Is(err, identity.ErrInvalidRole) {
		t.Fatalf("bad slug = %v, want ErrInvalidRole", err)
	}
	if _, err := svc.CreateRole(ctx, admin, "editor", "Again", ""); !errors.Is(err, identity.ErrRoleExists) {
		t.Fatalf("built-in name = %v, want ErrRoleExists", err)
	}
	if err := svc.SetGrant(ctx, admin, "editor", "articles", identity.Action("publish-all"), identity.ScopeAll); !errors.Is(err, identity.ErrUnknownAction) {
		t.Fatalf("unknown action = %v, want ErrUnknownAction", err)
	}
}

func TestOwnScopeIsAcceptedAndReported(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	if _, err := svc.CreateRole(ctx, admin, "author", "Author", ""); err != nil {
		t.Fatal(err)
	}
	author, _ := svc.CreateUser(ctx, admin, "au", strong, "author")
	if err := svc.SetGrant(ctx, admin, "author", "articles", identity.ActionRead, identity.ScopeOwn); err != nil {
		t.Fatalf("own scope refused: %v", err)
	}
	if got, _ := svc.Scope(ctx, author, "articles", identity.ActionRead); got != identity.ScopeOwn {
		t.Fatalf("scope = %v, want own", got)
	}
}

func TestDisabledUserHasNoScope(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	editor, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	if err := svc.SetStatus(ctx, admin, editor.ID, identity.StatusDisabled); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Scope(ctx, editor, "articles", identity.ActionRead); got != identity.ScopeNone {
		t.Fatalf("disabled editor scope = %v, want none", got)
	}
}

func TestFieldRulesAreSetByAdministratorOnly(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	if _, err := svc.CreateRole(ctx, admin, "reviewer", "Reviewer", ""); err != nil {
		t.Fatal(err)
	}
	editor, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	if err := svc.SetFieldRule(ctx, editor, "reviewer", "articles", "summary", identity.FieldHidden); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("editor SetFieldRule = %v, want ErrForbidden", err)
	}
	if err := svc.SetFieldRule(ctx, admin, "admin", "articles", "summary", identity.FieldHidden); !errors.Is(err, identity.ErrAdminFixed) {
		t.Fatalf("admin field rule = %v, want ErrAdminFixed", err)
	}
	if err := svc.SetFieldRule(ctx, admin, "reviewer", "articles", "summary", identity.FieldRule("secret")); !errors.Is(err, identity.ErrUnknownFieldRule) {
		t.Fatalf("unknown rule = %v, want ErrUnknownFieldRule", err)
	}
	if err := svc.SetFieldRule(ctx, admin, "reviewer", "articles", "summary", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	reviewer, _ := svc.CreateUser(ctx, admin, "rv", strong, "reviewer")
	rules, err := svc.FieldRules(ctx, reviewer, "articles")
	if err != nil || rules["summary"] != identity.FieldHidden {
		t.Fatalf("FieldRules = %v, %v; want summary hidden", rules, err)
	}
	if rules, _ := svc.FieldRules(ctx, admin, "articles"); len(rules) != 0 {
		t.Fatalf("admin has field rules: %v", rules)
	}
	if rules, _ := svc.FieldRules(ctx, identity.User{}, "articles"); len(rules) != 0 {
		t.Fatalf("anonymous has field rules: %v", rules)
	}
}

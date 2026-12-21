package contracttest

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// RunRoles checks the custom-role and grant part of the identity contract (ADR 0078).
func RunRoles(t *testing.T, newRepo func(t *testing.T) identity.Repository) {
	t.Helper()
	ctx := context.Background()

	t.Run("Roles_CreateGetListAndRefuseDuplicates", func(t *testing.T) {
		repo := newRepo(t)
		if err := repo.CreateRole(ctx, identity.Role{Slug: "copywriter", Name: "Copywriter"}); err != nil {
			t.Fatalf("CreateRole error = %v", err)
		}
		got, err := repo.GetRole(ctx, "copywriter")
		if err != nil || got.Name != "Copywriter" {
			t.Fatalf("GetRole = %+v, %v", got, err)
		}
		if err = repo.CreateRole(ctx, identity.Role{Slug: "copywriter", Name: "Again"}); !errors.Is(err, identity.ErrRoleExists) {
			t.Fatalf("duplicate CreateRole = %v, want ErrRoleExists", err)
		}
		if _, err = repo.GetRole(ctx, "missing"); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("unknown GetRole = %v, want ErrNotFound", err)
		}
		roles, err := repo.ListRoles(ctx)
		if err != nil || len(roles) != 1 {
			t.Fatalf("ListRoles = %d, %v; want 1", len(roles), err)
		}
	})

	t.Run("Grants_SetReplacesAndReadsPerTypeAndAction", func(t *testing.T) {
		repo := newRepo(t)
		_ = repo.CreateRole(ctx, identity.Role{Slug: "seo", Name: "SEO"})
		if err := repo.SetGrant(ctx, "seo", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
			t.Fatalf("SetGrant error = %v", err)
		}
		if err := repo.SetGrant(ctx, "seo", "articles", identity.ActionRead, identity.ScopeNone); err != nil {
			t.Fatalf("second SetGrant error = %v", err)
		}
		if err := repo.SetGrant(ctx, "seo", "pages", identity.ActionUpdate, identity.ScopeAll); err != nil {
			t.Fatal(err)
		}
		g, err := repo.Grants(ctx, "seo", "articles")
		if err != nil {
			t.Fatal(err)
		}
		if len(g) != 1 || g[identity.ActionRead] != identity.ScopeNone {
			t.Fatalf("articles grants = %v; want only read=none", g)
		}
		g, _ = repo.Grants(ctx, "seo", "pages")
		if g[identity.ActionUpdate] != identity.ScopeAll {
			t.Fatalf("pages grants = %v", g)
		}
	})

	t.Run("DeleteRole_RemovesItsGrantsAndRefusesUnknown", func(t *testing.T) {
		repo := newRepo(t)
		_ = repo.CreateRole(ctx, identity.Role{Slug: "temp", Name: "Temp"})
		_ = repo.SetGrant(ctx, "temp", "articles", identity.ActionRead, identity.ScopeAll)
		if err := repo.DeleteRole(ctx, "temp"); err != nil {
			t.Fatalf("DeleteRole error = %v", err)
		}
		if g, _ := repo.Grants(ctx, "temp", "articles"); len(g) != 0 {
			t.Fatalf("grants survived the role: %v", g)
		}
		if err := repo.DeleteRole(ctx, "temp"); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("delete unknown role = %v, want ErrNotFound", err)
		}
	})
}

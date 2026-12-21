package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

func TestTokens_AdminListsAndRevokesAToken(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	ed, _ := svc.CreateUser(ctx, admin, "ed-t", strong, "editor")
	plain, err := svc.IssueToken(ctx, ed)
	if err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListTokens(ctx, admin, ed.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListTokens = %d, %v; want 1", len(list), err)
	}
	if err := svc.RevokeToken(ctx, admin, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, plain); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Fatalf("revoked token = %v, want ErrUnauthenticated", err)
	}
}

func TestTokens_OnlyTheAdministratorManagesThem(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	ed, _ := svc.CreateUser(ctx, admin, "ed-u2", strong, "editor")
	if _, err := svc.ListTokens(ctx, ed, ed.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("editor lists tokens = %v, want ErrForbidden", err)
	}
	if err := svc.RevokeToken(ctx, ed, "anything"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("editor revokes = %v, want ErrForbidden", err)
	}
}

package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

func TestChangeOwnPassword_NeedsTheCurrentPassword(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	ed, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	if err := svc.ChangeOwnPassword(ctx, ed, "not the current one", "another long passphrase"); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("wrong current = %v, want ErrInvalidCredentials", err)
	}
	if _, err := svc.SignIn(ctx, "ed", strong); err != nil {
		t.Error("a refused change altered the password")
	}
}

func TestChangeOwnPassword_ChangesAndEndsTokens(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	ed, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	plain, _ := svc.IssueToken(ctx, ed)
	const fresh = "another long passphrase"
	if err := svc.ChangeOwnPassword(ctx, ed, strong, fresh); err != nil {
		t.Fatalf("ChangeOwnPassword = %v", err)
	}
	if _, err := svc.SignIn(ctx, "ed", fresh); err != nil {
		t.Errorf("new password does not sign in: %v", err)
	}
	if _, err := svc.SignIn(ctx, "ed", strong); err == nil {
		t.Error("old password still signs in")
	}
	if _, err := svc.Authenticate(ctx, plain); err == nil {
		t.Error("token survived the password change")
	}
}

func TestChangeOwnPassword_RefusesWeak(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	ed, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	if err := svc.ChangeOwnPassword(ctx, ed, strong, "short"); !errors.Is(err, identity.ErrWeakPassword) {
		t.Errorf("weak = %v, want ErrWeakPassword", err)
	}
}

func TestOwnTokens_ListAndRevokeOnlyOwn(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	ed, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	other, _ := svc.CreateUser(ctx, admin, "other", strong, "editor")
	plain, _ := svc.IssueToken(ctx, ed)
	_, _ = svc.IssueToken(ctx, other)
	mine, err := svc.OwnTokens(ctx, ed)
	if err != nil || len(mine) != 1 {
		t.Fatalf("OwnTokens = %d, %v; want 1", len(mine), err)
	}
	theirs, _ := svc.OwnTokens(ctx, other)
	if err := svc.RevokeOwnTokenByID(ctx, ed, theirs[0].ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("revoke other's token = %v, want ErrNotFound", err)
	}
	if err := svc.RevokeOwnTokenByID(ctx, ed, mine[0].ID); err != nil {
		t.Fatalf("revoke own = %v", err)
	}
	if _, err := svc.Authenticate(ctx, plain); err == nil {
		t.Error("revoked own token still authenticates")
	}
}

func TestIssueOwnToken_IssuesAUsableToken(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	ed, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	plain, err := svc.IssueOwnToken(ctx, ed)
	if err != nil {
		t.Fatalf("IssueOwnToken = %v", err)
	}
	if u, err := svc.Authenticate(ctx, plain); err != nil || u.ID != ed.ID {
		t.Errorf("issued token does not authenticate as the caller: %v", err)
	}
	if _, err := svc.IssueOwnToken(ctx, identity.StaticAdmin()); !errors.Is(err, identity.ErrForbidden) {
		t.Errorf("static token actor = %v, want ErrForbidden", err)
	}
}
